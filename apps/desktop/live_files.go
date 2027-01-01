package main

// #227 · 接入项目文件浏览、差异与受控编辑（PaneFiles）。
//
// 通过 liveFor(a) 提供的 RPC 与事件订阅接入本机 services/mio：
//   - workspace.roots / workspace.files.list / read / diff / download
//   - workspace.files.write / upload / mkdir / rename / remove
//   - project.get / project.list 权限核对与 project.changed / workspace.changed 实时同步
//
// 严禁绕过服务直接访问项目本地目录；写入、覆盖与删除均需明确确认；
// 正确处理版本冲突（CONFLICT）、只读模式与撤权/项目暂停（FORBIDDEN）。

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/lmy414/RoamBlocks/apps/desktop/internal/miosvc"
)

const (
	liveFilesUploadChunk = 1024 * 1024
)

func init() {
	registerLivePanel(PaneFiles, liveFilesPanelDraw)
}

type liveFileRoot struct {
	RootID string `json:"rootId"`
	Name   string `json:"name"`
}

type liveFileEntry struct {
	Name    string `json:"name"`
	Kind    string `json:"kind"` // "file" | "directory"
	Size    int64  `json:"size"`
	Version string `json:"version,omitempty"`
}

type liveFileProject struct {
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	BotName      string   `json:"botName"`
	Permissions  []string `json:"permissions"`
	Roots        []string `json:"roots"`
	State        string   `json:"state"`
	GrantVersion int64    `json:"grantVersion"`
	Revision     int64    `json:"revision"`
}

func (p liveFileProject) hasPerm(capName string) bool {
	for _, perm := range p.Permissions {
		if perm == capName {
			return true
		}
	}
	return false
}

type liveFilesState struct {
	app *App
	lc  *liveClient

	rev          *ui.Signal[uint64]
	viewTab      *ui.Signal[int] // 0=预览 1=编辑 2=差异
	editText     *ui.Signal[string]
	actionInput  *ui.Signal[string]
	transferPath *ui.Signal[string]

	mu           sync.Mutex
	initialized  bool
	boundProjID  string
	projectID    string
	projectName  string
	projectState string
	canRead      bool
	canWrite     bool
	permLoaded   bool
	permError    string
	projects     []liveFileProject

	grantGen    uint64
	locatePath  string
	roots       []liveFileRoot
	rootID      string
	relPath     string
	entries     []liveFileEntry
	listLoading bool
	listError   string

	selectedPath  string
	selectedKind  string
	fileVersion   string
	fileSize      int64
	baseText      string
	candidateText string
	fileLoading   bool
	fileError     string
	isNewFile     bool

	diffVersion string
	diffPatch   string
	diffLines   []p10DiffLine
	diffLoading bool
	diffError   string

	conflictMsg     string
	conflictVersion string

	actionMode      string // "", "mkdir", "newfile", "rename", "upload", "download", "confirm-write", "confirm-overwrite", "confirm-remove", "confirm-upload-overwrite"
	actionTarget    string
	actionTargetVer string
	actionError     string
	actionBusy      bool
	statusMsg       string

	lastDownloadSize int64
	lastDownloadHash string
}

func liveFilesStateFor(a *App, lc *liveClient) *liveFilesState {
	st, _ := a.Local("live.files.state", func() any {
		return &liveFilesState{
			app:          a,
			lc:           lc,
			rev:          ui.NewSignal(uint64(0)),
			viewTab:      ui.NewSignal(0),
			editText:     ui.NewSignal(""),
			actionInput:  ui.NewSignal(""),
			transferPath: ui.NewSignal(""),
		}
	}).(*liveFilesState)
	if st == nil {
		st = &liveFilesState{
			app:          a,
			lc:           lc,
			rev:          ui.NewSignal(uint64(0)),
			viewTab:      ui.NewSignal(0),
			editText:     ui.NewSignal(""),
			actionInput:  ui.NewSignal(""),
			transferPath: ui.NewSignal(""),
		}
	}
	st.lc = lc
	return st
}

func (st *liveFilesState) bump() {
	if st == nil || st.rev == nil {
		return
	}
	st.rev.Set(st.rev.Peek() + 1)
}

func (st *liveFilesState) clearContentLocked() {
	st.locatePath = ""
	st.entries = nil
	st.selectedPath = ""
	st.selectedKind = ""
	st.fileVersion = ""
	st.fileSize = 0
	st.baseText = ""
	st.candidateText = ""
	st.isNewFile = false
	st.diffVersion = ""
	st.diffPatch = ""
	st.diffLines = nil
	st.conflictMsg = ""
	st.conflictVersion = ""
	st.actionMode = ""
	st.actionTarget = ""
	st.actionTargetVer = ""
	st.actionError = ""
	st.actionBusy = false
}

func (st *liveFilesState) ensureInitialized() {
	st.mu.Lock()
	lc := st.lc
	curProj := ""
	if lc != nil {
		curProj = strings.TrimSpace(lc.ProjectID())
	}
	needInit := !st.initialized || (curProj != "" && st.boundProjID != curProj)
	if !needInit {
		st.mu.Unlock()
		return
	}
	st.initialized = true
	st.boundProjID = curProj
	if curProj != "" {
		st.projectID = curProj
	}
	st.mu.Unlock()
	st.reloadProjectAndRoots()
}

func (st *liveFilesState) openLocatedFile(projID, rootID, fullPath string) {
	if st == nil {
		return
	}
	if projID == "" || rootID == "" || fullPath == "" {
		return
	}
	dir := ""
	if idx := strings.LastIndex(fullPath, "/"); idx >= 0 {
		dir = fullPath[:idx]
	}
	st.mu.Lock()
	st.projectID, st.boundProjID, st.initialized = projID, projID, true
	st.rootID, st.relPath, st.roots = rootID, dir, nil
	st.clearContentLocked()
	st.locatePath = fullPath
	st.permLoaded, st.canRead, st.canWrite = false, false, false
	st.permError, st.statusMsg = "", ""
	st.mu.Unlock()
	st.editText.Set("")
	st.viewTab.Set(0)
	st.loadProjectMetaAndRoots(projID)
}

func (st *liveFilesState) selectProject(projectID string) {
	st.mu.Lock()
	st.projectID = strings.TrimSpace(projectID)
	st.rootID = ""
	st.relPath = ""
	st.roots = nil
	st.clearContentLocked()
	st.permLoaded = false
	st.permError = ""
	st.statusMsg = ""
	st.mu.Unlock()
	st.editText.Set("")
	st.viewTab.Set(0)
	st.bump()
	st.reloadProjectAndRoots()
}

func (st *liveFilesState) reloadProjectAndRoots() {
	lc := st.lc
	if lc == nil {
		return
	}
	st.mu.Lock()
	projID := st.projectID
	if bound := strings.TrimSpace(lc.ProjectID()); bound != "" {
		projID = bound
		st.projectID = bound
	}
	st.mu.Unlock()

	if projID == "" {
		lc.Call("project.list", "", map[string]any{"limit": 50}, "", func(raw json.RawMessage, err error) {
			if err != nil {
				st.mu.Lock()
				st.permLoaded = true
				st.canRead = false
				st.canWrite = false
				st.permError = formatLiveError(err)
				st.clearContentLocked()
				st.mu.Unlock()
				st.bump()
				return
			}
			var res struct {
				Items []liveFileProject `json:"items"`
			}
			if uerr := json.Unmarshal(raw, &res); uerr != nil {
				st.mu.Lock()
				st.permLoaded = true
				st.permError = uerr.Error()
				st.mu.Unlock()
				st.bump()
				return
			}
			chosen := ""
			for _, p := range res.Items {
				if p.State == "active" && p.hasPerm("workspace.files.read") {
					chosen = p.ID
					break
				}
			}
			if chosen == "" && len(res.Items) > 0 {
				chosen = res.Items[0].ID
			}
			st.mu.Lock()
			st.projects = res.Items
			if st.projectID == "" && chosen != "" {
				st.projectID = chosen
			}
			target := st.projectID
			st.mu.Unlock()
			if target == "" {
				st.mu.Lock()
				st.permLoaded = true
				st.canRead = false
				st.canWrite = false
				st.permError = "当前会话未绑定项目，且暂无可用项目。"
				st.clearContentLocked()
				st.mu.Unlock()
				st.bump()
				return
			}
			st.loadProjectMetaAndRoots(target)
		})
		return
	}
	st.loadProjectMetaAndRoots(projID)
}

func (st *liveFilesState) loadProjectMetaAndRoots(projID string) {
	lc := st.lc
	if lc == nil || projID == "" {
		return
	}
	st.mu.Lock()
	st.grantGen++
	gen := st.grantGen
	st.mu.Unlock()
	lc.Call("project.get", projID, struct{}{}, "", func(raw json.RawMessage, err error) {
		st.mu.Lock()
		current := st.projectID == projID && st.grantGen == gen
		st.mu.Unlock()
		if !current {
			return
		}
		if err != nil {
			st.mu.Lock()
			if st.projectID == projID {
				st.permLoaded = true
				st.canRead = false
				st.canWrite = false
				st.permError = formatLiveError(err)
				st.roots = nil
				st.clearContentLocked()
			}
			st.mu.Unlock()
			st.bump()
			return
		}
		var proj liveFileProject
		if uerr := json.Unmarshal(raw, &proj); uerr != nil {
			st.mu.Lock()
			st.permLoaded = true
			st.permError = uerr.Error()
			st.mu.Unlock()
			st.bump()
			return
		}
		canRead := proj.State == "active" && proj.hasPerm("workspace.files.read")
		canWrite := canRead && proj.hasPerm("workspace.files.write")

		st.mu.Lock()
		if st.projectID != projID {
			st.mu.Unlock()
			return
		}
		prevWrite := st.canWrite
		st.permLoaded = true
		st.projectName = proj.Name
		st.projectState = proj.State
		st.canRead = canRead
		st.canWrite = canWrite
		st.permError = ""
		if !canRead {
			if proj.State != "active" {
				st.permError = fmt.Sprintf("项目「%s」当前状态为 %s，文件访问已暂停。", proj.Name, proj.State)
			} else {
				st.permError = fmt.Sprintf("项目「%s」未授予文件读取权限（workspace.files.read）。", proj.Name)
			}
			st.roots = nil
			st.rootID = ""
			st.relPath = ""
			st.clearContentLocked()
			st.mu.Unlock()
			st.editText.Set("")
			st.viewTab.Set(0)
			st.bump()
			return
		}
		if prevWrite && !canWrite {
			st.actionMode = ""
			st.actionError = ""
			st.statusMsg = "写入权限已撤销，已切换为只读模式。"
			if st.viewTab.Peek() == 1 {
				st.viewTab.Set(0)
			}
		}
		st.mu.Unlock()
		st.bump()
		st.loadVerifiedRoots(projID, gen)
	})
}

func (st *liveFilesState) loadVerifiedRoots(projID string, gen uint64) {
	lc := st.lc
	if lc == nil || projID == "" {
		return
	}
	lc.Call("workspace.roots", projID, struct{}{}, "", func(raw json.RawMessage, err error) {
		st.mu.Lock()
		current := st.projectID == projID && st.grantGen == gen
		st.mu.Unlock()
		if !current {
			return
		}
		if err != nil {
			st.mu.Lock()
			st.locatePath = ""
			st.mu.Unlock()
			if isLiveAuthError(err) {
				st.blockFileAccess(err)
				return
			}
			st.handleRPCError(projID, err, true)
			return
		}
		var roots []liveFileRoot
		if uerr := json.Unmarshal(raw, &roots); uerr != nil {
			st.mu.Lock()
			st.listError = uerr.Error()
			st.mu.Unlock()
			st.bump()
			return
		}
		st.mu.Lock()
		if st.projectID != projID {
			st.mu.Unlock()
			return
		}
		st.roots = roots
		validRoot := false
		for _, r := range roots {
			if r.RootID == st.rootID {
				validRoot = true
				break
			}
		}
		locate := st.locatePath
		st.locatePath = ""
		if !validRoot {
			if len(roots) > 0 {
				st.rootID = roots[0].RootID
			} else {
				st.rootID = ""
			}
			st.relPath = ""
			st.clearContentLocked()
			if locate != "" {
				st.statusMsg = "搜索命中的根目录不再授权，文件未打开。"
				locate = ""
			}
		}
		activeRoot := st.rootID
		rel := st.relPath
		st.mu.Unlock()
		st.bump()
		if activeRoot != "" {
			st.loadDir(projID, activeRoot, rel)
			if locate != "" {
				st.readFile(locate, false)
			}
		}
	})
}

func (st *liveFilesState) loadDir(projID, rootID, relPath string) {
	lc := st.lc
	if lc == nil || projID == "" || rootID == "" {
		return
	}
	st.mu.Lock()
	st.listLoading = true
	st.listError = ""
	st.mu.Unlock()
	st.bump()

	lc.Call("workspace.files.list", projID, map[string]any{
		"rootId": rootID,
		"path":   relPath,
	}, "", func(raw json.RawMessage, err error) {
		if err != nil {
			st.mu.Lock()
			st.listLoading = false
			st.mu.Unlock()
			st.handleRPCError(projID, err, true)
			return
		}
		var entries []liveFileEntry
		if uerr := json.Unmarshal(raw, &entries); uerr != nil {
			st.mu.Lock()
			st.listLoading = false
			st.listError = uerr.Error()
			st.mu.Unlock()
			st.bump()
			return
		}
		st.mu.Lock()
		if st.projectID == projID && st.rootID == rootID && st.relPath == relPath {
			st.listLoading = false
			st.listError = ""
			st.entries = entries
		}
		st.mu.Unlock()
		st.bump()
	})
}

func (st *liveFilesState) selectRoot(rootID string) {
	st.mu.Lock()
	if st.rootID == rootID {
		st.mu.Unlock()
		return
	}
	projID := st.projectID
	st.rootID = rootID
	st.relPath = ""
	st.clearContentLocked()
	st.mu.Unlock()
	st.editText.Set("")
	st.viewTab.Set(0)
	st.bump()
	st.loadDir(projID, rootID, "")
}

func (st *liveFilesState) openDir(relPath string) {
	st.mu.Lock()
	projID := st.projectID
	rootID := st.rootID
	st.relPath = relPath
	st.clearContentLocked()
	st.mu.Unlock()
	st.editText.Set("")
	st.viewTab.Set(0)
	st.bump()
	st.loadDir(projID, rootID, relPath)
}

func (st *liveFilesState) joinRel(name string) string {
	st.mu.Lock()
	base := st.relPath
	st.mu.Unlock()
	if base == "" {
		return name
	}
	return base + "/" + name
}

func (st *liveFilesState) readFile(relPath string, preserveCandidate bool) {
	lc := st.lc
	if lc == nil {
		return
	}
	st.mu.Lock()
	projID := st.projectID
	rootID := st.rootID
	gen := st.grantGen
	st.selectedPath = relPath
	st.selectedKind = "file"
	st.isNewFile = false
	st.fileLoading = true
	st.fileError = ""
	if !preserveCandidate {
		st.diffVersion = ""
		st.diffPatch = ""
		st.diffLines = nil
		st.diffError = ""
		st.conflictMsg = ""
		st.conflictVersion = ""
	}
	st.mu.Unlock()
	st.bump()

	lc.Call("workspace.files.read", projID, map[string]any{
		"rootId": rootID,
		"path":   relPath,
	}, "", func(raw json.RawMessage, err error) {
		st.mu.Lock()
		current := st.projectID == projID && st.rootID == rootID && st.selectedPath == relPath && st.grantGen == gen
		st.mu.Unlock()
		if !current {
			return
		}
		if isLiveAuthError(err) {
			st.blockFileAccess(err)
			return
		}
		if err != nil {
			st.mu.Lock()
			st.fileLoading = false
			st.fileError = formatLiveError(err)
			st.mu.Unlock()
			st.handleRPCError(projID, err, false)
			return
		}
		var res struct {
			Version string `json:"version"`
			Size    int64  `json:"size"`
			Text    string `json:"text"`
		}
		if uerr := json.Unmarshal(raw, &res); uerr != nil {
			st.mu.Lock()
			st.fileLoading = false
			st.fileError = uerr.Error()
			st.mu.Unlock()
			st.bump()
			return
		}
		st.mu.Lock()
		if st.projectID != projID || st.rootID != rootID || st.selectedPath != relPath {
			st.mu.Unlock()
			return
		}
		st.fileLoading = false
		st.fileError = ""
		st.fileVersion = res.Version
		st.fileSize = res.Size
		st.baseText = res.Text
		if !preserveCandidate {
			st.candidateText = res.Text
		} else {
			st.conflictVersion = res.Version
		}
		cand := st.candidateText
		st.mu.Unlock()
		if !preserveCandidate {
			st.editText.Set(cand)
		} else {
			st.computeDiff()
		}
		st.bump()
	})
}

func (st *liveFilesState) updateCandidateText(txt string) {
	st.mu.Lock()
	if !st.canWrite {
		st.mu.Unlock()
		return
	}
	st.candidateText = txt
	st.mu.Unlock()
	if st.editText.Peek() != txt {
		st.editText.Set(txt)
	}
	st.bump()
}

func (st *liveFilesState) computeDiff() {
	lc := st.lc
	if lc == nil {
		return
	}
	st.mu.Lock()
	projID := st.projectID
	rootID := st.rootID
	path := st.selectedPath
	cand := st.candidateText
	isNew := st.isNewFile
	st.mu.Unlock()

	if path == "" {
		return
	}
	if isNew {
		st.mu.Lock()
		st.diffLoading = false
		st.diffError = ""
		lines := make([]p10DiffLine, 0, 8)
		lines = append(lines, p10Hunk("@@ -0,0 +1 @@ 新建文件"))
		for _, ln := range strings.Split(cand, "\n") {
			lines = append(lines, p10Add("+ "+ln))
		}
		st.diffLines = lines
		st.mu.Unlock()
		st.bump()
		return
	}

	st.mu.Lock()
	st.diffLoading = true
	st.diffError = ""
	st.mu.Unlock()
	st.bump()

	lc.Call("workspace.files.diff", projID, map[string]any{
		"rootId": rootID,
		"path":   path,
		"text":   cand,
	}, "", func(raw json.RawMessage, err error) {
		if err != nil {
			st.mu.Lock()
			st.diffLoading = false
			st.diffError = formatLiveError(err)
			st.mu.Unlock()
			st.handleRPCError(projID, err, false)
			return
		}
		var res struct {
			Version string `json:"version"`
			Patch   string `json:"patch"`
		}
		if uerr := json.Unmarshal(raw, &res); uerr != nil {
			st.mu.Lock()
			st.diffLoading = false
			st.diffError = uerr.Error()
			st.mu.Unlock()
			st.bump()
			return
		}
		st.mu.Lock()
		if st.projectID == projID && st.rootID == rootID && st.selectedPath == path {
			st.diffLoading = false
			st.diffError = ""
			st.diffVersion = res.Version
			st.diffPatch = res.Patch
			st.diffLines = parseUnifiedDiff(res.Patch)
		}
		st.mu.Unlock()
		st.bump()
	})
}

func (st *liveFilesState) requestSaveConfirm() {
	st.mu.Lock()
	if !st.canWrite || st.selectedPath == "" {
		st.mu.Unlock()
		return
	}
	if st.isNewFile {
		st.actionMode = "confirm-write"
	} else {
		st.actionMode = "confirm-overwrite"
	}
	st.actionTarget = st.selectedPath
	st.actionTargetVer = st.fileVersion
	st.actionError = ""
	st.mu.Unlock()
	st.bump()
}

func (st *liveFilesState) confirmWrite() {
	lc := st.lc
	if lc == nil {
		return
	}
	st.mu.Lock()
	if !st.canWrite || st.selectedPath == "" || st.actionBusy {
		st.mu.Unlock()
		return
	}
	projID := st.projectID
	rootID := st.rootID
	path := st.selectedPath
	text := st.candidateText
	var expected any = st.fileVersion
	if st.isNewFile || st.fileVersion == "" {
		expected = nil
	}
	st.actionBusy = true
	st.actionError = ""
	st.mu.Unlock()
	st.bump()

	lc.Call("workspace.files.write", projID, map[string]any{
		"rootId":   rootID,
		"path":     path,
		"expected": expected,
		"text":     text,
	}, lc.NewKey(), func(raw json.RawMessage, err error) {
		st.mu.Lock()
		st.actionBusy = false
		st.mu.Unlock()
		if err != nil {
			if miosvc.Code(err) == "CONFLICT" {
				st.mu.Lock()
				st.actionMode = ""
				st.conflictMsg = "文件版本已冲突：远端内容已更新，请先对比最新差异或确认覆盖。"
				st.mu.Unlock()
				st.readFile(path, true)
				st.viewTab.Set(2)
				return
			}
			st.mu.Lock()
			st.actionError = formatLiveError(err)
			st.mu.Unlock()
			st.handleRPCError(projID, err, false)
			return
		}
		var res struct {
			Version string `json:"version"`
			Size    int64  `json:"size"`
		}
		_ = json.Unmarshal(raw, &res)
		st.mu.Lock()
		st.actionMode = ""
		st.actionError = ""
		st.conflictMsg = ""
		st.conflictVersion = ""
		st.isNewFile = false
		st.fileVersion = res.Version
		st.fileSize = res.Size
		st.baseText = text
		st.statusMsg = fmt.Sprintf("已保存 %s", path)
		rel := st.relPath
		st.mu.Unlock()
		st.bump()
		st.loadDir(projID, rootID, rel)
	})
}

func (st *liveFilesState) acceptServerVersion() {
	st.mu.Lock()
	path := st.selectedPath
	st.conflictMsg = ""
	st.conflictVersion = ""
	st.mu.Unlock()
	if path != "" {
		st.readFile(path, false)
	}
}

func (st *liveFilesState) createDir(name string) {
	lc := st.lc
	if lc == nil {
		return
	}
	name = strings.TrimSpace(name)
	if name == "" {
		st.mu.Lock()
		st.actionError = "目录名称不能为空"
		st.mu.Unlock()
		st.bump()
		return
	}
	target := st.joinRel(name)
	st.mu.Lock()
	if !st.canWrite || st.actionBusy {
		st.mu.Unlock()
		return
	}
	projID := st.projectID
	rootID := st.rootID
	rel := st.relPath
	st.actionBusy = true
	st.actionError = ""
	st.mu.Unlock()
	st.bump()

	lc.Call("workspace.files.mkdir", projID, map[string]any{
		"rootId": rootID,
		"path":   target,
	}, lc.NewKey(), func(_ json.RawMessage, err error) {
		st.mu.Lock()
		st.actionBusy = false
		if err != nil {
			st.actionError = formatLiveError(err)
			st.mu.Unlock()
			st.handleRPCError(projID, err, false)
			return
		}
		st.actionMode = ""
		st.actionError = ""
		st.statusMsg = fmt.Sprintf("已创建目录 %s", target)
		st.mu.Unlock()
		st.actionInput.Set("")
		st.bump()
		st.loadDir(projID, rootID, rel)
	})
}

func (st *liveFilesState) startNewFile(name string) {
	name = strings.TrimSpace(name)
	if name == "" {
		st.mu.Lock()
		st.actionError = "文件名称不能为空"
		st.mu.Unlock()
		st.bump()
		return
	}
	target := st.joinRel(name)
	st.mu.Lock()
	if !st.canWrite {
		st.mu.Unlock()
		return
	}
	st.actionMode = ""
	st.actionError = ""
	st.selectedPath = target
	st.selectedKind = "file"
	st.isNewFile = true
	st.fileVersion = ""
	st.fileSize = 0
	st.baseText = ""
	st.candidateText = ""
	st.fileError = ""
	st.conflictMsg = ""
	st.diffLines = nil
	st.statusMsg = fmt.Sprintf("新建文件草稿：%s（保存时写入服务）", target)
	st.mu.Unlock()
	st.actionInput.Set("")
	st.editText.Set("")
	st.viewTab.Set(1)
	st.bump()
}

func (st *liveFilesState) renameSelected(newName string) {
	lc := st.lc
	if lc == nil {
		return
	}
	newName = strings.TrimSpace(newName)
	if newName == "" {
		st.mu.Lock()
		st.actionError = "目标名称不能为空"
		st.mu.Unlock()
		st.bump()
		return
	}
	st.mu.Lock()
	if !st.canWrite || st.actionBusy || st.actionTarget == "" {
		st.mu.Unlock()
		return
	}
	projID := st.projectID
	rootID := st.rootID
	rel := st.relPath
	from := st.actionTarget
	ver := st.actionTargetVer
	to := newName
	if !strings.Contains(to, "/") && rel != "" {
		to = rel + "/" + to
	}
	st.actionBusy = true
	st.actionError = ""
	st.mu.Unlock()
	st.bump()

	lc.Call("workspace.files.rename", projID, map[string]any{
		"rootId":   rootID,
		"path":     from,
		"to":       to,
		"expected": ver,
	}, lc.NewKey(), func(_ json.RawMessage, err error) {
		st.mu.Lock()
		st.actionBusy = false
		if err != nil {
			st.actionError = formatLiveError(err)
			if miosvc.Code(err) == "CONFLICT" {
				st.actionError = "重命名冲突：目标已存在或源文件版本已变化，已刷新目录。"
			}
			st.mu.Unlock()
			st.handleRPCError(projID, err, false)
			if miosvc.Code(err) == "CONFLICT" {
				st.loadDir(projID, rootID, rel)
			}
			return
		}
		st.actionMode = ""
		st.actionError = ""
		if st.selectedPath == from {
			st.selectedPath = to
		}
		st.statusMsg = fmt.Sprintf("已重命名为 %s", to)
		st.mu.Unlock()
		st.actionInput.Set("")
		st.bump()
		st.loadDir(projID, rootID, rel)
	})
}

func (st *liveFilesState) confirmRemove() {
	lc := st.lc
	if lc == nil {
		return
	}
	st.mu.Lock()
	if !st.canWrite || st.actionBusy || st.actionTarget == "" {
		st.mu.Unlock()
		return
	}
	projID := st.projectID
	rootID := st.rootID
	rel := st.relPath
	target := st.actionTarget
	ver := st.actionTargetVer
	st.actionBusy = true
	st.actionError = ""
	st.mu.Unlock()
	st.bump()

	lc.Call("workspace.files.remove", projID, map[string]any{
		"rootId":   rootID,
		"path":     target,
		"expected": ver,
	}, lc.NewKey(), func(_ json.RawMessage, err error) {
		st.mu.Lock()
		st.actionBusy = false
		if err != nil {
			st.actionError = formatLiveError(err)
			if miosvc.Code(err) == "CONFLICT" {
				st.actionError = "删除冲突：目标版本已变化或目录非空。"
			}
			st.mu.Unlock()
			st.handleRPCError(projID, err, false)
			return
		}
		st.actionMode = ""
		st.actionError = ""
		if st.selectedPath == target {
			st.selectedPath = ""
			st.selectedKind = ""
			st.fileVersion = ""
			st.baseText = ""
			st.candidateText = ""
			st.editText.Set("")
		}
		st.statusMsg = fmt.Sprintf("已删除 %s", target)
		st.mu.Unlock()
		st.bump()
		st.loadDir(projID, rootID, rel)
	})
}

func (st *liveFilesState) startDownload(relPath, saveTo string) {
	lc := st.lc
	if lc == nil || relPath == "" {
		return
	}
	st.mu.Lock()
	if st.actionBusy {
		st.mu.Unlock()
		return
	}
	projID := st.projectID
	rootID := st.rootID
	st.actionBusy = true
	st.actionError = ""
	st.mu.Unlock()
	st.bump()

	st.downloadChunk(projID, rootID, relPath, 0, "", nil, strings.TrimSpace(saveTo))
}

func (st *liveFilesState) downloadChunk(projID, rootID, relPath string, offset int64, ver string, buf []byte, saveTo string) {
	lc := st.lc
	if lc == nil {
		return
	}
	params := map[string]any{
		"rootId": rootID,
		"path":   relPath,
		"offset": offset,
	}
	if ver != "" {
		params["version"] = ver
	}
	lc.Call("workspace.files.download", projID, params, "", func(raw json.RawMessage, err error) {
		if err != nil {
			st.mu.Lock()
			st.actionBusy = false
			st.actionError = formatLiveError(err)
			if miosvc.Code(err) == "CONFLICT" {
				st.actionError = "下载过程中文件版本发生变化，请重试。"
			}
			st.mu.Unlock()
			st.handleRPCError(projID, err, false)
			return
		}
		var res struct {
			Version string `json:"version"`
			Size    int64  `json:"size"`
			Offset  int64  `json:"offset"`
			Data    string `json:"data"`
			Final   bool   `json:"final"`
		}
		if uerr := json.Unmarshal(raw, &res); uerr != nil {
			st.mu.Lock()
			st.actionBusy = false
			st.actionError = uerr.Error()
			st.mu.Unlock()
			st.bump()
			return
		}
		chunkBytes, derr := base64.StdEncoding.DecodeString(res.Data)
		if derr != nil {
			st.mu.Lock()
			st.actionBusy = false
			st.actionError = derr.Error()
			st.mu.Unlock()
			st.bump()
			return
		}
		nextBuf := append(buf, chunkBytes...)
		if !res.Final {
			st.downloadChunk(projID, rootID, relPath, res.Offset+int64(len(chunkBytes)), res.Version, nextBuf, saveTo)
			return
		}
		if saveTo != "" {
			if werr := os.WriteFile(saveTo, nextBuf, 0o600); werr != nil {
				st.mu.Lock()
				st.actionBusy = false
				st.actionError = werr.Error()
				st.mu.Unlock()
				st.bump()
				return
			}
		}
		sum := sha256.Sum256(nextBuf)
		shortHash := hex.EncodeToString(sum[:])[:12]
		st.mu.Lock()
		st.actionBusy = false
		st.actionMode = ""
		st.actionError = ""
		st.lastDownloadSize = int64(len(nextBuf))
		st.lastDownloadHash = shortHash
		if saveTo != "" {
			st.statusMsg = fmt.Sprintf("已下载 %s（%s，sha256:%s）", filepath.Base(saveTo), formatBytes(int64(len(nextBuf))), shortHash)
		} else {
			st.statusMsg = fmt.Sprintf("已校验下载 %s（%s，sha256:%s）", relPath, formatBytes(int64(len(nextBuf))), shortHash)
		}
		st.mu.Unlock()
		st.bump()
	})
}

func (st *liveFilesState) prepareUpload(remoteName, localPath string) {
	remoteName = strings.TrimSpace(remoteName)
	localPath = strings.TrimSpace(localPath)
	if remoteName == "" || localPath == "" {
		st.mu.Lock()
		st.actionError = "请填写目标文件名与待上传本地路径"
		st.mu.Unlock()
		st.bump()
		return
	}
	target := st.joinRel(remoteName)
	var existingVer string
	exists := false
	st.mu.Lock()
	for _, e := range st.entries {
		if e.Name == remoteName && e.Kind == "file" {
			exists = true
			break
		}
	}
	if exists && st.selectedPath == target {
		existingVer = st.fileVersion
	}
	if exists {
		st.actionMode = "confirm-upload-overwrite"
		st.actionTarget = target
		st.actionTargetVer = existingVer
		st.actionError = ""
		st.mu.Unlock()
		st.bump()
		if existingVer == "" {
			lc := st.lc
			projID := st.projectID
			rootID := st.rootID
			if lc != nil {
				lc.Call("workspace.files.read", projID, map[string]any{"rootId": rootID, "path": target}, "", func(raw json.RawMessage, err error) {
					if err == nil {
						var r struct {
							Version string `json:"version"`
						}
						if json.Unmarshal(raw, &r) == nil {
							st.mu.Lock()
							if st.actionMode == "confirm-upload-overwrite" && st.actionTarget == target {
								st.actionTargetVer = r.Version
							}
							st.mu.Unlock()
							st.bump()
						}
					}
				})
			}
		}
		return
	}
	st.mu.Unlock()
	st.executeUpload(target, nil, localPath)
}

func (st *liveFilesState) executeUpload(target string, expected *string, localPath string) {
	lc := st.lc
	if lc == nil {
		return
	}
	data, err := os.ReadFile(localPath)
	if err != nil {
		st.mu.Lock()
		st.actionError = err.Error()
		st.mu.Unlock()
		st.bump()
		return
	}
	st.executeUploadBytes(target, expected, data)
}

func (st *liveFilesState) executeUploadBytes(target string, expected *string, data []byte) {
	lc := st.lc
	if lc == nil {
		return
	}
	st.mu.Lock()
	if !st.canWrite || st.actionBusy {
		st.mu.Unlock()
		return
	}
	projID := st.projectID
	rootID := st.rootID
	st.actionBusy = true
	st.actionError = ""
	st.mu.Unlock()
	st.bump()

	st.uploadChunk(projID, rootID, target, expected, "", 0, data)
}

func (st *liveFilesState) uploadChunk(projID, rootID, target string, expected *string, uploadID string, offset int, data []byte) {
	lc := st.lc
	if lc == nil {
		return
	}
	end := offset + liveFilesUploadChunk
	if end > len(data) {
		end = len(data)
	}
	final := end == len(data)
	chunk := base64.StdEncoding.EncodeToString(data[offset:end])
	var expVal any
	if expected != nil {
		expVal = *expected
	}
	params := map[string]any{
		"rootId":   rootID,
		"path":     target,
		"expected": expVal,
		"offset":   offset,
		"data":     chunk,
		"final":    final,
	}
	if uploadID != "" {
		params["uploadId"] = uploadID
	}

	lc.Call("workspace.files.upload", projID, params, lc.NewKey(), func(raw json.RawMessage, err error) {
		if err != nil {
			st.mu.Lock()
			st.actionBusy = false
			st.actionError = formatLiveError(err)
			if miosvc.Code(err) == "CONFLICT" {
				st.actionError = "上传冲突：远端文件已存在或版本已变化，请刷新后重试。"
			}
			st.mu.Unlock()
			st.handleRPCError(projID, err, false)
			return
		}
		var res struct {
			UploadID string `json:"uploadId"`
			Offset   int    `json:"offset"`
			Final    bool   `json:"final"`
			Version  string `json:"version"`
			Size     int64  `json:"size"`
		}
		if uerr := json.Unmarshal(raw, &res); uerr != nil {
			st.mu.Lock()
			st.actionBusy = false
			st.actionError = uerr.Error()
			st.mu.Unlock()
			st.bump()
			return
		}
		if !res.Final {
			st.uploadChunk(projID, rootID, target, expected, res.UploadID, res.Offset, data)
			return
		}
		st.mu.Lock()
		st.actionBusy = false
		st.actionMode = ""
		st.actionError = ""
		st.statusMsg = fmt.Sprintf("已上传 %s（%s）", target, formatBytes(res.Size))
		rel := st.relPath
		st.mu.Unlock()
		st.actionInput.Set("")
		st.transferPath.Set("")
		st.bump()
		st.loadDir(projID, rootID, rel)
	})
}

func (st *liveFilesState) blockFileAccess(err error) {
	st.mu.Lock()
	st.grantGen++
	st.clearContentLocked()
	st.permLoaded, st.canRead, st.canWrite = true, false, false
	st.fileLoading = false
	st.permError = formatLiveError(err)
	st.mu.Unlock()
	st.editText.Set("")
	st.viewTab.Set(0)
	st.bump()
}

func (st *liveFilesState) handleRPCError(projID string, err error, setListErr bool) {
	code := miosvc.Code(err)
	if code == "FORBIDDEN" {
		st.mu.Lock()
		if st.projectID == projID {
			st.permError = "权限受限或已撤销：" + formatLiveError(err)
		}
		st.mu.Unlock()
		st.loadProjectMetaAndRoots(projID)
		return
	}
	if setListErr {
		st.mu.Lock()
		if st.projectID == projID {
			st.listError = formatLiveError(err)
		}
		st.mu.Unlock()
	}
	st.bump()
}

func (st *liveFilesState) handleEvent(raw json.RawMessage) {
	var ev liveEventEnvelope
	if json.Unmarshal(raw, &ev) != nil {
		return
	}
	evProj := ""
	if ev.ProjectID != nil {
		evProj = *ev.ProjectID
	}
	st.mu.Lock()
	activeProj := st.projectID
	activeRoot := st.rootID
	activeRel := st.relPath
	activePath := st.selectedPath
	isNew := st.isNewFile
	st.mu.Unlock()

	if ev.Type == "project.changed" {
		var ref struct {
			ID string `json:"id"`
		}
		if json.Unmarshal(ev.Data, &ref) == nil && ref.ID == activeProj && activeProj != "" {
			st.loadProjectMetaAndRoots(activeProj)
		}
		return
	}
	if ev.Type == "workspace.changed" && evProj == activeProj && activeProj != "" {
		var data struct {
			Kind   string `json:"kind"`
			Action string `json:"action"`
			ID     string `json:"id"`
		}
		if json.Unmarshal(ev.Data, &data) == nil && data.Kind == "files" && (data.ID == "" || data.ID == activeRoot) {
			st.loadDir(activeProj, activeRoot, activeRel)
			if activePath != "" && !isNew {
				st.mu.Lock()
				dirty := st.candidateText != st.baseText
				st.mu.Unlock()
				if !dirty {
					st.readFile(activePath, false)
				} else {
					st.mu.Lock()
					st.statusMsg = "远端文件已变更，保存前请先确认或对比差异。"
					st.mu.Unlock()
					st.bump()
				}
			}
		}
	}
}

func parseUnifiedDiff(patch string) []p10DiffLine {
	if strings.TrimSpace(patch) == "" {
		return nil
	}
	rawLines := strings.Split(strings.TrimRight(patch, "\n"), "\n")
	out := make([]p10DiffLine, 0, len(rawLines))
	for _, ln := range rawLines {
		switch {
		case strings.HasPrefix(ln, "Index:") || strings.HasPrefix(ln, "===") || strings.HasPrefix(ln, "---") || strings.HasPrefix(ln, "+++"):
			continue
		case strings.HasPrefix(ln, "@@"):
			out = append(out, p10Hunk(ln))
		case strings.HasPrefix(ln, "+"):
			out = append(out, p10Add(ln))
		case strings.HasPrefix(ln, "-"):
			out = append(out, p10Del(ln))
		default:
			out = append(out, p10Ctx(ln))
		}
	}
	return out
}

func formatBytes(n int64) string {
	switch {
	case n < 1024:
		return fmt.Sprintf("%d B", n)
	case n < 1024*1024:
		return fmt.Sprintf("%.1f KB", float64(n)/1024.0)
	default:
		return fmt.Sprintf("%.2f MB", float64(n)/(1024.0*1024.0))
	}
}

// ---------------------------------------------------------------------------
// 原生右栏面板渲染（沿用 v12 风格与 page10_files 视觉体系）

func liveFilesPanelDraw(a *App) {
	lc := liveFor(a)
	if lc == nil {
		return
	}
	st := liveFilesStateFor(a, lc)
	st.ensureInitialized()

	unsub := lc.SubscribeEvents(func(raw json.RawMessage) {
		st.handleEvent(raw)
	})
	ui.OnCleanup(unsub)

	ui.Watch(lc.Watch, func(_, _ uint64) {
		bound := strings.TrimSpace(lc.ProjectID())
		st.mu.Lock()
		diffProj := bound != "" && bound != st.boundProjID
		if diffProj {
			st.boundProjID = bound
			st.projectID = bound
			st.rootID = ""
			st.relPath = ""
			st.roots = nil
			st.clearContentLocked()
		}
		st.mu.Unlock()
		if diffProj {
			st.editText.Set("")
			st.viewTab.Set(0)
			st.reloadProjectAndRoots()
		}
	})

	light := a.Page() == 1
	c := palette(light)

	ui.Dynamic(func() {
		_ = st.rev.Get()
		_ = st.viewTab.Get()
		liveFilesPanelBody(a, st, c, light)
	})
}

func liveFilesPanelBody(a *App, st *liveFilesState, c Colors, light bool) {
	st.mu.Lock()
	projName := st.projectName
	projID := st.projectID
	projects := append([]liveFileProject(nil), st.projects...)
	permLoaded := st.permLoaded
	permError := st.permError
	canRead := st.canRead
	canWrite := st.canWrite
	roots := append([]liveFileRoot(nil), st.roots...)
	rootID := st.rootID
	relPath := st.relPath
	entries := append([]liveFileEntry(nil), st.entries...)
	listLoading := st.listLoading
	listError := st.listError
	selectedPath := st.selectedPath
	fileVersion := st.fileVersion
	fileSize := st.fileSize
	baseText := st.baseText
	candidateText := st.candidateText
	fileLoading := st.fileLoading
	fileError := st.fileError
	isNewFile := st.isNewFile
	diffLines := append([]p10DiffLine(nil), st.diffLines...)
	diffLoading := st.diffLoading
	diffError := st.diffError
	conflictMsg := st.conflictMsg
	actionMode := st.actionMode
	actionTarget := st.actionTarget
	actionError := st.actionError
	actionBusy := st.actionBusy
	statusMsg := st.statusMsg
	st.mu.Unlock()

	ui.Column().Style(
		s.Width(s.Fill), s.Height(s.Fill), s.Direction(s.Vertical),
		s.Background(c.Card), s.Font(kitFontSans), s.MinHeight(0),
	).Children(func() {
		liveFilesTopBar(st, c, light, projID, projName, projects, roots, rootID, relPath, canRead, canWrite)

		if !permLoaded {
			liveFilesNoticeBox(c, "正在核对项目文件权限…", "")
			liveFilesStatusBar(c, light, "权限校验中", statusMsg)
			return
		}
		if !canRead || permError != "" {
			msg := permError
			if msg == "" {
				msg = "当前项目未授予文件访问权限。"
			}
			liveFilesNoticeBox(c, msg, "请在项目设置中授予 workspace.files.read 权限或激活项目。")
			liveFilesStatusBar(c, light, "无权限", statusMsg)
			return
		}
		if len(roots) == 0 {
			liveFilesNoticeBox(c, "当前项目暂无已授权的根目录。", "请在服务配置中为项目添加可信根目录。")
			liveFilesStatusBar(c, light, "无根目录", statusMsg)
			return
		}

		if actionMode != "" {
			liveFilesActionBar(st, c, light, actionMode, actionTarget, actionError, actionBusy, selectedPath)
		}

		liveFilesListSection(st, c, light, relPath, entries, listLoading, listError, selectedPath, canWrite)

		liveFilesDetailSection(st, c, light, selectedPath, fileVersion, fileSize, baseText, candidateText, fileLoading, fileError, isNewFile, diffLines, diffLoading, diffError, conflictMsg, canWrite, actionBusy)

		permLabel := "只读"
		if canWrite {
			permLabel = "可读写"
		}
		liveFilesStatusBar(c, light, permLabel, statusMsg)
	})
}

func liveFilesTopBar(st *liveFilesState, c Colors, light bool, projID, projName string, projects []liveFileProject, roots []liveFileRoot, rootID, relPath string, canRead, canWrite bool) {
	ui.Column().Style(
		s.Width(s.Fill), s.NoShrink(true), s.Direction(s.Vertical),
		s.BorderWidth(0, 0, 1, 0), s.BorderColor(c.Line),
	).Children(func() {
		ui.Row().Style(
			s.Width(s.Fill), s.Height(p10WtBarH), s.NoShrink(true),
			s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(6),
			s.PaddingLeft(p10WtBarPadH), s.PaddingRight(p10WtBarPadH),
		).Children(func() {
			ui.Row().Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.Grow(1), s.MinWidth(0)).Children(func() {
				icon("folder", 13, c.Ink)
				if len(roots) > 1 {
					for _, r := range roots {
						r := r
						active := r.RootID == rootID
						kind := kitBtnGhost
						if active {
							kind = kitBtnSecondary
						}
						kitButton(light, kind, r.Name, func() { st.selectRoot(r.RootID) }).Style(s.Height(24), s.Padding(0, 8))
					}
				} else {
					title := projName
					if len(roots) == 1 {
						title = roots[0].Name
						if projName != "" {
							title = projName + " / " + roots[0].Name
						}
					} else if title == "" {
						title = "项目文件"
					}
					ui.Text(title).Style(
						s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Medium),
						s.TextColor(c.Ink), s.Grow(1), s.Shrink(1), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…"),
					)
				}
			})

			ui.Row().Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4), s.NoShrink(true)).Children(func() {
				if st.lc != nil && st.lc.ProjectID() == "" && len(projects) > 1 {
					for _, p := range projects {
						p := p
						if p.ID != projID {
							kitButton(light, kitBtnGhost, "切换:"+p.Name, func() { st.selectProject(p.ID) }).Style(s.Height(24), s.Padding(0, 6))
							break
						}
					}
				}
				kitButtonWith(light, kitBtnGhost, "刷新", func() {
					st.reloadProjectAndRoots()
				}, func() {
					icon("rotate-ccw", 12, c.Muted)
				}).Style(s.Height(24), s.Padding(0, 6))

				if canRead && canWrite && rootID != "" {
					kitButton(light, kitBtnGhost, "+目录", func() {
						st.mu.Lock()
						st.actionMode = "mkdir"
						st.actionError = ""
						st.mu.Unlock()
						st.actionInput.Set("")
						st.bump()
					}).Style(s.Height(24), s.Padding(0, 6))
					kitButton(light, kitBtnGhost, "+文件", func() {
						st.mu.Lock()
						st.actionMode = "newfile"
						st.actionError = ""
						st.mu.Unlock()
						st.actionInput.Set("")
						st.bump()
					}).Style(s.Height(24), s.Padding(0, 6))
					kitButton(light, kitBtnGhost, "上传", func() {
						st.mu.Lock()
						st.actionMode = "upload"
						st.actionError = ""
						st.mu.Unlock()
						st.actionInput.Set("")
						st.transferPath.Set("")
						st.bump()
					}).Style(s.Height(24), s.Padding(0, 6))
				}
			})
		})

		if relPath != "" {
			ui.Row().Style(
				s.Width(s.Fill), s.Height(28), s.NoShrink(true),
				s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4),
				s.PaddingLeft(p10WtBarPadH), s.PaddingRight(p10WtBarPadH),
				s.BorderWidth(1, 0, 0, 0), s.BorderColor(c.Line),
			).Children(func() {
				kitButton(light, kitBtnGhost, "根目录", func() { st.openDir("") }).Style(s.Height(22), s.Padding(0, 4))
				parts := strings.Split(relPath, "/")
				acc := ""
				for _, seg := range parts {
					if acc == "" {
						acc = seg
					} else {
						acc += "/" + seg
					}
					target := acc
					ui.Text("/").Style(s.FontSize(kitFont(kitSizeCaption)), s.TextColor(c.Subtle))
					kitButton(light, kitBtnGhost, seg, func() { st.openDir(target) }).Style(s.Height(22), s.Padding(0, 4))
				}
			})
		}
	})
}

func liveFilesActionBar(st *liveFilesState, c Colors, light bool, mode, target, errMsg string, busy bool, selectedPath string) {
	ui.Column().Style(
		s.Width(s.Fill), s.NoShrink(true), s.Direction(s.Vertical), s.Gap(6),
		s.Padding(8, p10PanelPadH), s.Background(c.Well),
		s.BorderWidth(0, 0, 1, 0), s.BorderColor(c.Line),
	).Children(func() {
		cancelBtn := func() {
			kitButton(light, kitBtnGhost, "取消", func() {
				st.mu.Lock()
				st.actionMode = ""
				st.actionError = ""
				st.mu.Unlock()
				st.bump()
			}).Style(s.Height(26))
		}
		switch mode {
		case "mkdir":
			ui.Text("新建目录（相对当前目录）").Style(s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Medium), s.TextColor(c.Ink))
			ui.Row().Style(s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6)).Children(func() {
				kitInput(light, st.actionInput, "目录名称，例如 docs").Style(s.Grow(1), s.MinWidth(0))
				kitButton(light, kitBtnPrimary, "创建", func() { st.createDir(st.actionInput.Peek()) }).Disabled(busy).Style(s.Height(28))
				cancelBtn()
			})
		case "newfile":
			ui.Text("新建文本文件").Style(s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Medium), s.TextColor(c.Ink))
			ui.Row().Style(s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6)).Children(func() {
				kitInput(light, st.actionInput, "文件名称，例如 notes.md").Style(s.Grow(1), s.MinWidth(0))
				kitButton(light, kitBtnPrimary, "打开草稿", func() { st.startNewFile(st.actionInput.Peek()) }).Style(s.Height(28))
				cancelBtn()
			})
		case "rename":
			ui.Text("重命名："+target).Style(s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Medium), s.TextColor(c.Ink))
			ui.Row().Style(s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6)).Children(func() {
				kitInput(light, st.actionInput, "新名称或相对路径").Style(s.Grow(1), s.MinWidth(0))
				kitButton(light, kitBtnPrimary, "确认重命名", func() { st.renameSelected(st.actionInput.Peek()) }).Disabled(busy).Style(s.Height(28))
				cancelBtn()
			})
		case "upload":
			ui.Text("上传本地文件到当前目录").Style(s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Medium), s.TextColor(c.Ink))
			ui.Column().Style(s.Width(s.Fill), s.Direction(s.Vertical), s.Gap(6)).Children(func() {
				kitInput(light, st.actionInput, "目标文件名，例如 asset.bin").Style(s.Width(s.Fill))
				kitInput(light, st.transferPath, "待上传的本机文件路径").Style(s.Width(s.Fill))
				ui.Row().Style(s.Direction(s.Horizontal), s.Gap(6)).Children(func() {
					kitButton(light, kitBtnPrimary, "上传", func() {
						st.prepareUpload(st.actionInput.Peek(), st.transferPath.Peek())
					}).Disabled(busy).Style(s.Height(28))
					cancelBtn()
				})
			})
		case "download":
			ui.Text("下载文件："+target).Style(s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Medium), s.TextColor(c.Ink))
			ui.Row().Style(s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6)).Children(func() {
				kitInput(light, st.transferPath, "导出路径（留空则仅拉取校验）").Style(s.Grow(1), s.MinWidth(0))
				kitButton(light, kitBtnPrimary, "开始下载", func() {
					st.startDownload(target, st.transferPath.Peek())
				}).Disabled(busy).Style(s.Height(28))
				cancelBtn()
			})
		case "confirm-write", "confirm-overwrite":
			label := "确认创建并写入文件：" + target
			if mode == "confirm-overwrite" {
				label = "确认覆盖保存文件：" + target
			}
			ui.Text(label).Style(s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Medium), s.TextColor(kitToneText(light, kitToneWarn)))
			ui.Row().Style(s.Direction(s.Horizontal), s.Gap(6)).Children(func() {
				kitButton(light, kitBtnPrimary, "确认保存", func() { st.confirmWrite() }).Disabled(busy).Style(s.Height(28))
				cancelBtn()
			})
		case "confirm-upload-overwrite":
			ui.Text("目标已存在，确认覆盖上传："+target).Style(s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Medium), s.TextColor(kitToneText(light, kitToneWarn)))
			ui.Row().Style(s.Direction(s.Horizontal), s.Gap(6)).Children(func() {
				kitButton(light, kitBtnPrimary, "确认覆盖上传", func() {
					st.mu.Lock()
					ver := st.actionTargetVer
					st.mu.Unlock()
					var exp *string
					if ver != "" {
						exp = &ver
					}
					st.executeUpload(target, exp, st.transferPath.Peek())
				}).Disabled(busy).Style(s.Height(28))
				cancelBtn()
			})
		case "confirm-remove":
			ui.Text("确认永久删除："+target).Style(s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Medium), s.TextColor(kitToneText(light, kitToneErr)))
			ui.Row().Style(s.Direction(s.Horizontal), s.Gap(6)).Children(func() {
				kitButton(light, kitBtnDanger, "确认删除", func() { st.confirmRemove() }).Disabled(busy).Style(s.Height(28), s.TextColor(kitToneText(light, kitToneErr)))
				cancelBtn()
			})
		}
		if errMsg != "" {
			ui.Text(errMsg).Style(s.FontSize(kitFont(kitSizeCaption)), s.TextColor(kitToneText(light, kitToneErr)))
		}
		_ = selectedPath
	})
}

func liveFilesListSection(st *liveFilesState, c Colors, light bool, relPath string, entries []liveFileEntry, loading bool, listErr, selectedPath string, canWrite bool) {
	ui.ScrollView().Style(
		s.Width(s.Fill), s.MaxHeight(196), s.NoShrink(true),
		s.BorderWidth(0, 0, 1, 0), s.BorderColor(c.Line),
	).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Direction(s.Vertical)).Role(ui.RoleList).Label("项目文件列表").Children(func() {
			if loading && len(entries) == 0 {
				ui.Row().Style(s.Width(s.Fill), s.Height(p10FileRowH), s.Align(s.Center), s.Padding(0, p10PanelPadH)).Children(func() {
					ui.Text("正在加载目录…").Style(s.FontSize(kitFont(kitSizeCaption)), s.TextColor(c.Muted))
				})
				return
			}
			if listErr != "" {
				ui.Row().Style(s.Width(s.Fill), s.Height(p10FileRowH), s.Align(s.Center), s.Padding(0, p10PanelPadH)).Children(func() {
					ui.Text(listErr).Style(s.FontSize(kitFont(kitSizeCaption)), s.TextColor(kitToneText(light, kitToneErr)))
				})
				return
			}
			if relPath != "" {
				parent := ""
				if idx := strings.LastIndex(relPath, "/"); idx > 0 {
					parent = relPath[:idx]
				}
				ui.Row().Style(
					s.Width(s.Fill), s.Height(p10FileRowH), s.NoShrink(true),
					s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8),
					s.Padding(0, p10PanelPadH), s.Cursor(s.CursorPointer),
					s.Hover(s.Background(c.Hover())),
				).Role(ui.RoleButton).Focusable().Label("返回上级").OnClick(func() {
					st.openDir(parent)
				}).Children(func() {
					icon("arrow-left", 13, c.Muted)
					ui.Text("..（返回上级）").Style(s.FontSize(kitFont(kitSizeCaption)), s.TextColor(c.Muted))
				})
			}
			if len(entries) == 0 {
				ui.Row().Style(s.Width(s.Fill), s.Height(p10FileRowH), s.Align(s.Center), s.Padding(0, p10PanelPadH)).Children(func() {
					ui.Text("目录为空").Style(s.FontSize(kitFont(kitSizeCaption)), s.TextColor(c.Subtle))
				})
				return
			}
			for i, e := range entries {
				e := e
				fullRel := st.joinRel(e.Name)
				active := e.Kind == "file" && fullRel == selectedPath
				last := i == len(entries)-1
				attrs := []s.Attr{
					s.Width(s.Fill), s.Height(p10FileRowH), s.NoShrink(true),
					s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8),
					s.Padding(0, p10PanelPadH),
					s.BorderColor(c.Line), s.Cursor(s.CursorPointer),
					s.Hover(s.Background(c.Hover())),
				}
				if !last {
					attrs = append(attrs, s.BorderWidth(0, 0, 1, 0))
				}
				if active {
					attrs = append(attrs, s.Background(c.Active()), s.Hover(s.Background(c.Active())))
				}
				row := ui.Row().Style(attrs...).Role(ui.RoleButton).Focusable().Label(fullRel).Checked(active).OnClick(func() {
					if e.Kind == "directory" {
						st.openDir(fullRel)
						return
					}
					st.readFile(fullRel, false)
				})
				row.Children(func() {
					ico := p10FileIcon(e.Name)
					col := c.Muted
					if e.Kind == "directory" {
						ico = "folder"
					}
					if active {
						col = c.Ink
					}
					icon(ico, 14, col)
					ui.Text(e.Name).Style(
						s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)),
						s.TextColor(col), s.Grow(1), s.Shrink(1), s.MinWidth(0),
						s.SingleLine(true), s.Ellipsis("…"),
					)
					if e.Kind == "file" {
						ui.Text(formatBytes(e.Size)).Style(
							s.Font(kitFontMono), s.FontSize(kitFont(kitSizeCaption)),
							s.TextColor(c.Subtle), s.NoShrink(true),
						)
						kitButtonWith(light, kitBtnGhost, "下载 "+e.Name, func() {
							st.mu.Lock()
							st.actionMode = "download"
							st.actionTarget = fullRel
							st.actionError = ""
							st.mu.Unlock()
							st.transferPath.Set("")
							st.bump()
						}, func() {
							icon("download", 12, c.Muted)
						}).Style(s.Height(22), s.Padding(0, 4))
					}
					if canWrite {
						ver := e.Version
						if e.Kind == "file" && active {
							st.mu.Lock()
							ver = st.fileVersion
							st.mu.Unlock()
						}
						fetchVerIfNeeded := func(mode string) {
							if e.Kind == "file" && ver == "" && st.lc != nil {
								projID := ""
								rootID := ""
								st.mu.Lock()
								projID = st.projectID
								rootID = st.rootID
								st.mu.Unlock()
								st.lc.Call("workspace.files.read", projID, map[string]any{"rootId": rootID, "path": fullRel}, "", func(raw json.RawMessage, err error) {
									if err == nil {
										var r struct {
											Version string `json:"version"`
										}
										if json.Unmarshal(raw, &r) == nil {
											st.mu.Lock()
											if st.actionMode == mode && st.actionTarget == fullRel {
												st.actionTargetVer = r.Version
											}
											st.mu.Unlock()
											st.bump()
										}
									}
								})
							}
						}
						kitButton(light, kitBtnGhost, "改名", func() {
							st.mu.Lock()
							st.actionMode = "rename"
							st.actionTarget = fullRel
							st.actionTargetVer = ver
							st.actionError = ""
							st.mu.Unlock()
							st.actionInput.Set(e.Name)
							st.bump()
							fetchVerIfNeeded("rename")
						}).Style(s.Height(22), s.Padding(0, 4))
						kitButton(light, kitBtnGhost, "删", func() {
							st.mu.Lock()
							st.actionMode = "confirm-remove"
							st.actionTarget = fullRel
							st.actionTargetVer = ver
							st.actionError = ""
							st.mu.Unlock()
							st.bump()
							fetchVerIfNeeded("confirm-remove")
						}).Style(s.Height(22), s.Padding(0, 4), s.TextColor(kitToneText(light, kitToneErr)))
					}
				})
			}
		})
	})
}

func liveFilesDetailSection(
	st *liveFilesState, c Colors, light bool,
	selectedPath, fileVersion string, fileSize int64,
	baseText, candidateText string, fileLoading bool, fileError string, isNewFile bool,
	diffLines []p10DiffLine, diffLoading bool, diffError, conflictMsg string,
	canWrite, busy bool,
) {
	ui.Column().Style(
		s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Direction(s.Vertical),
		s.Background(c.Well),
	).Children(func() {
		if selectedPath == "" {
			liveFilesNoticeBox(c, "从上方选择文件以读取内容、对比差异或编辑。", "")
			return
		}
		dirty := isNewFile || candidateText != baseText
		ui.Row().Style(
			s.Width(s.Fill), s.Height(p10DiffHeadH), s.NoShrink(true),
			s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(6),
			s.Padding(0, p10PanelPadH), s.BorderWidth(0, 0, 1, 0), s.BorderColor(c.Line),
		).Children(func() {
			ui.Text(selectedPath).Style(
				s.Font(kitFontMono), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(c.Ink),
				s.Grow(1), s.Shrink(1), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…"),
			)
			ui.Row().Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4), s.NoShrink(true)).Children(func() {
				tabs := []string{"预览", "编辑", "差异"}
				if !canWrite {
					tabs = []string{"预览", "差异"}
				}
				for idx, lbl := range tabs {
					tabIdx := idx
					if !canWrite && idx == 1 {
						tabIdx = 2
					}
					active := st.viewTab.Peek() == tabIdx
					kind := kitBtnGhost
					if active {
						kind = kitBtnSecondary
					}
					kitButton(light, kind, lbl, func() {
						st.viewTab.Set(tabIdx)
						if tabIdx == 2 {
							st.computeDiff()
						}
					}).Style(s.Height(22), s.Padding(0, 6))
				}
				if canWrite && dirty {
					kitButton(light, kitBtnPrimary, "保存", func() {
						st.requestSaveConfirm()
					}).Disabled(busy).Style(s.Height(22), s.Padding(0, 8))
				}
			})
		})

		if conflictMsg != "" {
			ui.Column().Style(
				s.Width(s.Fill), s.NoShrink(true), s.Direction(s.Vertical), s.Gap(6),
				s.Padding(8, p10PanelPadH), s.Background(p10DelBg),
				s.BorderWidth(0, 0, 1, 0), s.BorderColor(c.Line),
			).Children(func() {
				ui.Text(conflictMsg).Style(s.FontSize(kitFont(kitSizeCaption)), s.TextColor(kitToneText(light, kitToneErr)))
				ui.Row().Style(s.Direction(s.Horizontal), s.Gap(6)).Children(func() {
					kitButton(light, kitBtnSecondary, "使用远端版本", func() { st.acceptServerVersion() }).Style(s.Height(24))
					if canWrite {
						kitButton(light, kitBtnPrimary, "以最新基准确认覆盖", func() { st.requestSaveConfirm() }).Style(s.Height(24))
					}
				})
			})
		}

		if fileLoading {
			liveFilesNoticeBox(c, "正在读取文件内容…", "")
			return
		}
		if fileError != "" {
			liveFilesNoticeBox(c, "读取失败", fileError)
			return
		}

		switch st.viewTab.Peek() {
		case 1:
			ui.Column().Style(
				s.Width(s.Fill), s.Grow(1), s.MinHeight(0),
				s.Padding(8, p10PanelPadH), s.Gap(6),
			).Children(func() {
				ta := kitTextArea(light, st.editText, "输入文件内容…", 120)
				ta.Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Font(kitFontMono), s.FontSize(kitFont(kitSizeCaption)))
				ta.OnChange(func() {
					st.updateCandidateText(st.editText.Peek())
				})
			})
		case 2:
			ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Direction(s.Vertical), s.Padding(6, 0)).Children(func() {
					if diffLoading {
						liveFilesNoticeBox(c, "正在计算差异…", "")
						return
					}
					if diffError != "" {
						liveFilesNoticeBox(c, "差异计算失败", diffError)
						return
					}
					if len(diffLines) == 0 {
						liveFilesNoticeBox(c, "与服务当前版本一致，无差异。", "")
						return
					}
					for _, dl := range diffLines {
						p10DiffRow(c, dl)
					}
				})
			})
		default:
			ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Direction(s.Vertical), s.Padding(8, p10PanelPadH), s.Gap(2)).Children(func() {
					meta := fmt.Sprintf("UTF-8 · %s", formatBytes(fileSize))
					if len(fileVersion) >= 8 {
						meta += " · v" + fileVersion[:8]
					}
					ui.Text(meta).Style(s.FontSize(kitFont(kitSizeCaption)), s.TextColor(c.Subtle), s.PaddingBottom(4))
					if candidateText == "" {
						ui.Text("（空文件）").Style(s.FontSize(kitFont(kitSizeCaption)), s.TextColor(c.Subtle))
						return
					}
					for _, line := range strings.Split(candidateText, "\n") {
						ui.Text(line).Selectable().Style(
							s.Font(kitFontMono), s.FontSize(kitFont(kitSizeCaption)),
							s.LineHeight(1.6), s.TextColor(c.Ink), s.NoWrap(true),
						)
					}
				})
			})
		}
	})
}

func liveFilesNoticeBox(c Colors, title, sub string) {
	ui.Column().Style(
		s.Width(s.Fill), s.Grow(1), s.MinHeight(0),
		s.Direction(s.Vertical), s.Align(s.Center), s.Justify(s.Center),
		s.Padding(20), s.Gap(6),
	).Children(func() {
		ui.Text(title).Style(
			s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Medium), s.TextColor(c.Ink),
		)
		if sub != "" {
			ui.Text(sub).Style(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(c.Muted),
			)
		}
	})
}

func liveFilesStatusBar(c Colors, light bool, permLabel, statusMsg string) {
	ui.Row().Style(
		s.Width(s.Fill), s.Height(p10StatusH), s.NoShrink(true),
		s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8),
		s.PaddingLeft(p10PanelPadH), s.PaddingRight(p10PanelPadH),
		s.BorderWidth(1, 0, 0, 0), s.BorderColor(c.Line),
	).Children(func() {
		msg := statusMsg
		if msg == "" {
			msg = "由本机 Mio 服务受控访问"
		}
		ui.Text(msg).Style(
			s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(c.Subtle),
			s.Grow(1), s.Shrink(1), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…"),
		)
		tone := kitToneNeutral
		if permLabel == "可读写" {
			tone = kitToneOK
		} else if permLabel == "无权限" {
			tone = kitToneErr
		}
		ui.Text(permLabel).Style(
			s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Medium),
			s.TextColor(kitToneText(light, tone)), s.NoShrink(true),
		)
	})
}
