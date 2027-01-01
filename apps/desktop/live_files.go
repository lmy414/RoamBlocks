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
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/lmy414/RoamBlocks/apps/desktop/internal/miosvc"
)

const (
	liveFilesUploadChunk  = 1024 * 1024
	liveFilesMaxTransfer  = 8 * liveFilesUploadChunk
	liveFilesDisplayLines = 2000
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

type liveFilesBlock uint8

const (
	filesNotBlocked liveFilesBlock = iota
	filesNoProject
	filesNoFolder
	filesPaused
	filesArchived
	filesNoAccess
	filesFolderUnavailable
	filesCheckFailed
	filesDisconnected
)

type liveFilesState struct {
	lc *liveClient

	rev          *ui.Signal[uint64]
	viewTab      *ui.Signal[int] // 0=预览 1=编辑 2=差异
	editText     *ui.Signal[string]
	actionInput  *ui.Signal[string]
	transferPath *ui.Signal[string]

	mu sync.Mutex
	// The UI thread owns publication. Generations also reject responses after
	// returning to the same path, including the error and transfer callbacks.
	authGen, dirGen, fileGen, actGen uint64
	grantVersion                     int64
	locatedPath                      string
	initialized                      bool
	boundProjID                      string
	projectID                        string
	projectName                      string
	canRead                          bool
	canWrite                         bool
	permLoaded                       bool
	blocked                          liveFilesBlock
	projects                         []liveFileProject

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

	diffGen     uint64
	diffVersion string
	diffPatch   string
	diffLines   []p10DiffLine
	diffLoading bool
	diffError   string

	conflictMsg string

	actionMode      string // "", "mkdir", "newfile", "rename", "upload", "download", "confirm-write", "confirm-overwrite", "confirm-remove", "confirm-upload-overwrite"
	actionTarget    string
	actionTargetVer string
	actionText      string
	actionLocal     string
	actionError     string
	actionBusy      bool
	actionSent      bool
	statusMsg       string
}

func liveFilesStateFor(a *App, lc *liveClient) *liveFilesState {
	st := a.Local("live.files.state", func() any { return newLiveFilesState(lc) }).(*liveFilesState)
	if st.lc != lc {
		st = newLiveFilesState(lc)
		a.locals["live.files.state"] = st
	}
	return st
}

func newLiveFilesState(lc *liveClient) *liveFilesState {
	return &liveFilesState{
		lc:           lc,
		rev:          ui.NewSignal(uint64(0)),
		viewTab:      ui.NewSignal(0),
		editText:     ui.NewSignal(""),
		actionInput:  ui.NewSignal(""),
		transferPath: ui.NewSignal(""),
	}
}

func (st *liveFilesState) bump() {
	if st == nil || st.rev == nil {
		return
	}
	st.rev.Set(st.rev.Peek() + 1)
}

func (st *liveFilesState) clearActionLocked() {
	st.actGen++
	st.actionMode, st.actionTarget, st.actionTargetVer = "", "", ""
	st.actionText, st.actionLocal, st.actionError = "", "", ""
	st.actionBusy, st.actionSent = false, false
}

func (st *liveFilesState) clearFileLocked() {
	st.fileGen++
	st.selectedPath, st.selectedKind, st.fileVersion = "", "", ""
	st.fileSize = 0
	st.baseText, st.candidateText, st.fileError = "", "", ""
	st.isNewFile, st.fileLoading = false, false
	st.diffVersion, st.diffPatch, st.diffError = "", "", ""
	st.diffLines, st.diffLoading = nil, false
	st.conflictMsg = ""
	st.clearActionLocked()
}

func (st *liveFilesState) clearContentLocked() {
	st.dirGen++
	st.entries, st.listLoading, st.listError = nil, false, ""
	st.clearFileLocked()
}

func (st *liveFilesState) sameScopeLocked() bool {
	return st.lc.ProjectID() == st.boundProjID
}

func (st *liveFilesState) canActLocked(write bool) bool {
	return st.sameScopeLocked() && st.permLoaded && st.canRead &&
		st.rootID != "" && !st.actionBusy && (!write || st.canWrite)
}

func (st *liveFilesState) resetProjectLocked(projectID string) {
	st.authGen++
	st.projectID, st.projectName = projectID, ""
	st.grantVersion = 0
	st.roots, st.rootID, st.relPath, st.locatedPath = nil, "", "", ""
	st.permLoaded, st.canRead, st.canWrite = false, false, false
	st.blocked, st.statusMsg = filesNotBlocked, ""
	st.clearContentLocked()
}

func (st *liveFilesState) resetEditor() {
	st.editText.Set("")
	st.actionInput.Set("")
	st.transferPath.Set("")
	st.viewTab.Set(0)
}

func (st *liveFilesState) ensureInitialized() {
	bound := st.lc.ProjectID()
	st.mu.Lock()
	if st.initialized && st.boundProjID == bound {
		st.mu.Unlock()
		return
	}
	st.initialized, st.boundProjID = true, bound
	st.projects = nil
	st.resetProjectLocked(bound)
	st.mu.Unlock()
	st.resetEditor()
	st.reloadProjectAndRoots()
}

// openLocatedFile is also called by #231. A search hit is only a hint:
// do not read it before workspace.roots has confirmed its exact root ID.
func (st *liveFilesState) openLocatedFile(projID, rootID, fullPath string) {
	if projID == "" || st.lc.ProjectID() != projID || rootID == "" || !liveFilesRelative(fullPath) {
		return
	}
	dir := ""
	if i := strings.LastIndex(fullPath, "/"); i >= 0 {
		dir = fullPath[:i]
	} else {
		dir = ""
	}
	st.mu.Lock()
	if st.sameScopeLocked() && (st.isNewFile || st.candidateText != st.baseText || st.editText.Peek() != st.baseText || st.actionSent) {
		st.statusMsg = "请先保存或放弃当前文件的修改，再打开搜索结果。"
		st.mu.Unlock()
		st.bump()
		return
	}
	st.initialized, st.boundProjID = true, projID
	st.resetProjectLocked(projID)
	st.rootID, st.relPath, st.locatedPath = rootID, dir, fullPath
	st.mu.Unlock()
	st.resetEditor()
	st.loadProjectMetaAndRoots(projID)
}

func (st *liveFilesState) selectProject(projectID string) {
	st.mu.Lock()
	if st.boundProjID != "" || !st.sameScopeLocked() || st.projectID == projectID {
		st.mu.Unlock()
		return
	}
	st.resetProjectLocked(projectID)
	st.mu.Unlock()
	st.resetEditor()
	st.reloadProjectAndRoots()
}

// listProjects paginates the authoritative list. The caller's validity check
// runs before even requesting another page.
func (st *liveFilesState) listProjects(valid func() bool, done func([]liveFileProject, error)) {
	var projects []liveFileProject
	var page func(*int64)
	page = func(after *int64) {
		params := map[string]any{"limit": 100}
		if after != nil {
			params["after"] = *after
		}
		st.lc.Call("project.list", "", params, "", func(raw json.RawMessage, err error) {
			if !valid() {
				return
			}
			var res struct {
				Items []liveFileProject `json:"items"`
				Next  *int64            `json:"next"`
			}
			if err == nil {
				err = json.Unmarshal(raw, &res)
			}
			if err != nil || (res.Next != nil && after != nil && *res.Next <= *after) {
				done(nil, fmt.Errorf("无法核对服务项目列表"))
				return
			}
			projects = append(projects, res.Items...)
			if res.Next == nil {
				done(projects, nil)
			} else {
				page(res.Next)
			}
		})
	}
	page(nil)
}

func (st *liveFilesState) reloadProjectAndRoots() {
	st.mu.Lock()
	projID := st.projectID
	st.mu.Unlock()
	if projID != "" {
		st.loadProjectMetaAndRoots(projID)
		return
	}
	st.mu.Lock()
	st.authGen++
	gen := st.authGen
	st.permLoaded, st.blocked = false, filesNotBlocked
	st.mu.Unlock()
	st.bump()
	st.listProjects(func() bool {
		st.mu.Lock()
		defer st.mu.Unlock()
		return st.authGen == gen && st.sameScopeLocked()
	}, func(projects []liveFileProject, err error) {
		st.mu.Lock()
		st.projects = projects
		st.permLoaded = true
		st.blocked = filesNoProject
		if err != nil {
			st.blocked = filesCheckFailed
		}
		st.mu.Unlock()
		st.bump()
	})
}

func (st *liveFilesState) denyLocked(issue liveFilesBlock) {
	st.authGen++
	st.permLoaded, st.canRead, st.canWrite = true, false, false
	st.blocked = issue
	st.statusMsg = ""
	st.roots, st.rootID, st.relPath, st.locatedPath = nil, "", "", ""
	st.clearContentLocked()
}

func (st *liveFilesState) deny(issue liveFilesBlock) {
	st.mu.Lock()
	st.denyLocked(issue)
	st.mu.Unlock()
	st.resetEditor()
	st.bump()
}

func (st *liveFilesState) loadProjectMetaAndRoots(projID string) {
	st.mu.Lock()
	if projID == "" || st.projectID != projID || !st.sameScopeLocked() {
		st.mu.Unlock()
		return
	}
	st.authGen++
	gen := st.authGen
	st.permLoaded, st.blocked = false, filesNotBlocked
	st.dirGen++
	st.fileGen++
	st.listLoading, st.fileLoading, st.diffLoading = false, false, false
	st.clearActionLocked()
	st.mu.Unlock()
	st.transferPath.Set("")
	st.actionInput.Set("")
	st.bump()

	st.lc.Call("project.get", projID, struct{}{}, "", func(raw json.RawMessage, err error) {
		st.mu.Lock()
		valid := st.authGen == gen && st.sameScopeLocked()
		st.mu.Unlock()
		if !valid {
			return
		}
		var proj liveFileProject
		if err != nil || json.Unmarshal(raw, &proj) != nil || proj.ID != projID {
			st.deny(filesCheckFailed)
			return
		}
		st.mu.Lock()
		st.projectName = proj.Name
		st.mu.Unlock()
		switch proj.State {
		case "paused":
			st.deny(filesPaused)
			return
		case "archived":
			st.deny(filesArchived)
			return
		case "active":
		default:
			st.deny(filesCheckFailed)
			return
		}
		if !proj.hasPerm("workspace.files.read") {
			st.deny(filesNoAccess)
			return
		}
		st.loadRoots(proj, gen)
	})
}

func (st *liveFilesState) loadRoots(proj liveFileProject, gen uint64) {
	st.lc.Call("workspace.roots", proj.ID, struct{}{}, "", func(raw json.RawMessage, err error) {
		st.mu.Lock()
		valid := st.authGen == gen && st.sameScopeLocked()
		st.mu.Unlock()
		if !valid {
			return
		}
		var roots []liveFileRoot
		if miosvc.Code(err) == "FORBIDDEN" {
			st.deny(filesFolderUnavailable)
			return
		}
		if err != nil || json.Unmarshal(raw, &roots) != nil {
			st.deny(filesCheckFailed)
			return
		}
		if len(roots) == 0 {
			if len(proj.Roots) == 0 {
				st.deny(filesNoFolder)
			} else {
				st.deny(filesFolderUnavailable)
			}
			return
		}
		st.mu.Lock()
		st.permLoaded, st.canRead = true, true
		st.canWrite = proj.hasPerm("workspace.files.write")
		st.roots = roots
		keepRoot := false
		for _, r := range roots {
			if r.RootID == st.rootID {
				keepRoot = true
				break
			}
		}
		located := st.locatedPath
		st.locatedPath = ""
		clearEditor := !keepRoot || (st.grantVersion != 0 && st.grantVersion != proj.GrantVersion)
		st.grantVersion = proj.GrantVersion
		if clearEditor {
			st.clearContentLocked()
		}
		if !keepRoot {
			st.rootID, st.relPath = "", ""
			if len(roots) > 0 {
				st.rootID = roots[0].RootID
			}
			if located != "" {
				st.statusMsg = "搜索结果所在目录未获授权。"
				located = ""
			}
		}
		root, dir := st.rootID, st.relPath
		// A recheck interrupted a read; retry the pending selection only
		// after the project's current roots and capabilities are confirmed.
		if located == "" && st.selectedPath != "" && !st.isNewFile && st.conflictMsg == "" &&
			st.candidateText == st.baseText && st.viewTab.Peek() == 0 {
			located = st.selectedPath
		}
		st.mu.Unlock()
		if clearEditor {
			st.resetEditor()
		}
		st.bump()
		if root != "" {
			st.loadDir(proj.ID, root, dir)
		}
		if located != "" {
			st.readFile(located, false)
		}
	})
}

func (st *liveFilesState) loadDir(projID, rootID, relPath string) {
	st.mu.Lock()
	if !st.sameScopeLocked() || !st.permLoaded || !st.canRead || rootID == "" ||
		st.projectID != projID || st.rootID != rootID || st.relPath != relPath {
		st.mu.Unlock()
		return
	}
	st.dirGen++
	gen := st.dirGen
	st.listLoading, st.listError = true, ""
	st.mu.Unlock()
	st.bump()
	st.lc.Call("workspace.files.list", projID, map[string]any{"rootId": rootID, "path": relPath}, "", func(raw json.RawMessage, err error) {
		var entries []liveFileEntry
		if err == nil {
			err = json.Unmarshal(raw, &entries)
		}
		st.mu.Lock()
		if st.dirGen != gen || !st.sameScopeLocked() {
			st.mu.Unlock()
			return
		}
		st.listLoading, st.entries = false, entries
		if err != nil {
			st.listError = liveFilesError(err)
		}
		st.mu.Unlock()
		st.handleRPCError(err)
	})
}

func (st *liveFilesState) selectRoot(rootID string) {
	st.mu.Lock()
	valid := false
	for _, r := range st.roots {
		valid = valid || r.RootID == rootID
	}
	if !valid || !st.sameScopeLocked() || !st.permLoaded || rootID == st.rootID {
		st.mu.Unlock()
		return
	}
	projID := st.projectID
	st.rootID, st.relPath, st.statusMsg = rootID, "", ""
	st.clearContentLocked()
	st.mu.Unlock()
	st.resetEditor()
	st.loadDir(projID, rootID, "")
}

func (st *liveFilesState) openDir(relPath string) {
	st.mu.Lock()
	if !st.sameScopeLocked() || !st.permLoaded || !st.canRead || (relPath != "" && !liveFilesRelative(relPath)) {
		st.mu.Unlock()
		return
	}
	projID, rootID := st.projectID, st.rootID
	st.relPath, st.statusMsg = relPath, ""
	st.clearContentLocked()
	st.mu.Unlock()
	st.resetEditor()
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
	st.mu.Lock()
	if !st.sameScopeLocked() || !st.permLoaded || !st.canRead || st.rootID == "" || !liveFilesRelative(relPath) {
		st.mu.Unlock()
		return
	}
	candidate, conflict := st.candidateText, st.conflictMsg
	st.clearFileLocked()
	if preserveCandidate {
		st.candidateText, st.conflictMsg = candidate, conflict
	}
	projID, rootID, gen := st.projectID, st.rootID, st.fileGen
	st.selectedPath, st.selectedKind, st.fileLoading = relPath, "file", true
	st.mu.Unlock()
	if !preserveCandidate {
		st.resetEditor()
	}
	st.bump()

	st.lc.Call("workspace.files.read", projID, map[string]any{"rootId": rootID, "path": relPath}, "", func(raw json.RawMessage, err error) {
		var res struct {
			Version string `json:"version"`
			Size    int64  `json:"size"`
			Text    string `json:"text"`
		}
		if err == nil {
			err = json.Unmarshal(raw, &res)
			if err == nil && !liveFilesVersion(res.Version) {
				err = fmt.Errorf("missing file version")
			}
		}
		st.mu.Lock()
		if st.fileGen != gen || !st.sameScopeLocked() {
			st.mu.Unlock()
			return
		}
		st.fileLoading = false
		if err != nil {
			st.fileError = liveFilesError(err)
			switch miosvc.Code(err) {
			case "INVALID_ARGUMENT", "LIMIT":
				st.fileError = "不是可预览的 UTF-8 文本，或文件超过 1 MiB。可下载原始文件。"
			}
			st.mu.Unlock()
			st.handleRPCError(err)
			return
		}
		st.fileVersion, st.fileSize, st.baseText = res.Version, res.Size, res.Text
		if !preserveCandidate {
			st.candidateText = res.Text
		}
		st.mu.Unlock()
		if !preserveCandidate {
			st.editText.Set(res.Text)
		}
		st.bump()
		if preserveCandidate {
			st.viewTab.Set(2)
			st.computeDiff()
		}
	})
}

func (st *liveFilesState) updateCandidateText(txt string) {
	st.mu.Lock()
	if !st.canActLocked(false) || st.actionMode != "" || st.selectedPath == "" ||
		st.fileLoading || (!st.isNewFile && st.fileVersion == "") {
		st.mu.Unlock()
		return
	}
	st.candidateText = txt
	st.diffGen++
	st.diffVersion, st.diffPatch, st.diffError = "", "", ""
	st.diffLoading, st.diffLines = false, nil
	st.mu.Unlock()
	if st.editText.Peek() != txt {
		st.editText.Set(txt)
	}
	// Do not recreate the TextArea on keystrokes: save visibility observes
	// editText separately and the existing editor retains focus and undo.
}

func (st *liveFilesState) computeDiff() {
	st.mu.Lock()
	if !st.canActLocked(false) || st.fileLoading || st.selectedPath == "" || (!st.isNewFile && st.fileVersion == "") {
		st.mu.Unlock()
		return
	}
	projID, rootID, file := st.projectID, st.rootID, st.selectedPath
	cand, isNew, gen := st.candidateText, st.isNewFile, st.fileGen
	st.diffGen++
	diffGen := st.diffGen
	st.diffVersion, st.diffPatch, st.diffError = "", "", ""
	st.diffLoading, st.diffLines = !isNew, nil
	if len(cand) > liveFilesUploadChunk || !utf8.ValidString(cand) || strings.ContainsRune(cand, 0) {
		st.diffLoading, st.diffError = false, "候选必须是 1 MiB 以内的 UTF-8 文本。"
		st.mu.Unlock()
		st.bump()
		return
	}
	if isNew {
		if cand != "" {
			st.diffLines = append(st.diffLines, p10Hunk("新建文件"))
			for line := range strings.SplitSeq(strings.TrimSuffix(cand, "\n"), "\n") {
				if len(st.diffLines) == liveFilesDisplayLines {
					st.diffLines = append(st.diffLines, p10Ctx("… 其余行未显示"))
					break
				}
				st.diffLines = append(st.diffLines, p10Add("+"+line))
			}
		}
		st.mu.Unlock()
		st.bump()
		return
	}
	st.mu.Unlock()
	st.bump()

	st.lc.Call("workspace.files.diff", projID, map[string]any{"rootId": rootID, "path": file, "text": cand}, "", func(raw json.RawMessage, err error) {
		var res struct {
			Version string `json:"version"`
			Patch   string `json:"patch"`
		}
		if err == nil {
			err = json.Unmarshal(raw, &res)
			if err == nil && !liveFilesVersion(res.Version) {
				err = fmt.Errorf("missing diff version")
			}
		}
		st.mu.Lock()
		if st.fileGen != gen || st.diffGen != diffGen || st.candidateText != cand || !st.sameScopeLocked() {
			st.mu.Unlock()
			return
		}
		st.diffLoading = false
		if err != nil {
			st.diffError = liveFilesError(err)
			st.mu.Unlock()
			st.handleRPCError(err)
			return
		}
		st.diffVersion, st.diffPatch, st.diffLines = res.Version, res.Patch, parseUnifiedDiff(res.Patch)
		if res.Version != st.fileVersion {
			if !st.actionBusy {
				st.clearActionLocked()
			}
			st.conflictMsg = "对比期间文件又变更，请重新读取后再确认。"
		}
		st.mu.Unlock()
		st.bump()
	})
}

func (st *liveFilesState) requestSaveConfirm() {
	st.mu.Lock()
	if !st.canActLocked(true) || st.selectedPath == "" || st.fileLoading ||
		(!st.isNewFile && (!liveFilesVersion(st.fileVersion) || st.baseText == st.candidateText)) ||
		(st.conflictMsg != "" && (st.diffLoading || st.diffVersion == "" || st.diffVersion != st.fileVersion)) {
		st.mu.Unlock()
		return
	}
	if len(st.candidateText) > liveFilesUploadChunk || !utf8.ValidString(st.candidateText) || strings.ContainsRune(st.candidateText, 0) {
		st.statusMsg = "候选必须是 1 MiB 以内的 UTF-8 文本。"
		st.mu.Unlock()
		st.bump()
		return
	}
	st.clearActionLocked()
	st.actionMode = "confirm-overwrite"
	if st.isNewFile {
		st.actionMode = "confirm-write"
	}
	st.actionTarget, st.actionTargetVer, st.actionText = st.selectedPath, st.fileVersion, st.candidateText
	st.mu.Unlock()
	st.bump()
}

func (st *liveFilesState) validActionLocked(gen uint64) bool {
	return st.actGen == gen && st.sameScopeLocked() && st.permLoaded && st.canRead
}

func (st *liveFilesState) action(gen uint64, fn func()) func() {
	return func() {
		st.mu.Lock()
		valid := st.validActionLocked(gen) && !st.actionBusy
		st.mu.Unlock()
		if valid {
			fn()
		}
	}
}

func (st *liveFilesState) confirmWrite() {
	st.mu.Lock()
	mode, path, ver, text := st.actionMode, st.actionTarget, st.actionTargetVer, st.actionText
	if !st.canActLocked(true) || path == "" || path != st.selectedPath || ver != st.fileVersion ||
		text != st.candidateText || text != st.editText.Peek() || st.fileLoading ||
		!((mode == "confirm-write" && st.isNewFile && ver == "") ||
			(mode == "confirm-overwrite" && !st.isNewFile && liveFilesVersion(ver))) {
		st.mu.Unlock()
		return
	}
	proj, root, dir, gen := st.projectID, st.rootID, st.relPath, st.actGen
	st.actionBusy, st.actionSent, st.actionError = true, true, ""
	st.mu.Unlock()
	st.bump()
	st.lc.Call("workspace.files.write", proj, map[string]any{
		"rootId": root, "path": path, "text": text, "expected": liveFilesExpected(ver),
	}, st.lc.NewKey(), func(raw json.RawMessage, err error) {
		var res struct {
			Version string `json:"version"`
			Size    int64  `json:"size"`
		}
		if err == nil {
			err = json.Unmarshal(raw, &res)
			if err == nil && (!liveFilesVersion(res.Version) || res.Size != int64(len(text))) {
				err = fmt.Errorf("invalid write receipt")
			}
		}
		st.mu.Lock()
		if !st.validActionLocked(gen) {
			st.mu.Unlock()
			return
		}
		st.clearActionLocked()
		if miosvc.Code(err) == "CONFLICT" {
			st.conflictMsg = "服务上的文件已变更，尚未保存。请核对差异后再确认。"
			st.mu.Unlock()
			st.readFile(path, true)
			return
		}
		if err != nil {
			st.statusMsg = liveFilesWriteError(err)
			st.mu.Unlock()
			st.handleRPCError(err)
			return
		}
		st.isNewFile = false
		st.fileVersion, st.fileSize, st.baseText = res.Version, res.Size, text
		st.diffGen++
		st.diffVersion, st.diffPatch, st.diffLines, st.diffLoading = "", "", nil, false
		st.diffError, st.conflictMsg = "", ""
		st.statusMsg = "已保存 " + path
		st.mu.Unlock()
		st.viewTab.Set(0)
		st.loadDir(proj, root, dir)
	})
}

func (st *liveFilesState) acceptServerVersion() {
	st.mu.Lock()
	path := st.selectedPath
	st.mu.Unlock()
	if path != "" {
		st.readFile(path, false)
	}
}

func liveFilesName(s string) bool {
	return s != "" && !strings.HasPrefix(s, ".") && !strings.HasSuffix(s, " ") &&
		!strings.HasSuffix(s, ".") && !strings.ContainsAny(s, "/\\:\x00\r\n")
}

func liveFilesRelative(s string) bool {
	for name := range strings.SplitSeq(s, "/") {
		if !liveFilesName(name) {
			return false
		}
	}
	return true
}

func liveFilesVersion(v string) bool {
	_, err := hex.DecodeString(v)
	return len(v) == 64 && err == nil && strings.ToLower(v) == v
}

func liveFilesExpected(version string) any {
	if version == "" {
		return nil
	}
	return version
}

func liveFilesError(err error) string {
	switch code := miosvc.Code(err); code {
	case "CANCELLED":
		return "操作已取消，未确认是否完成。请重新核对权限与当前文件。"
	case "FORBIDDEN", "UNAUTHENTICATED":
		return "权限已失效，请刷新核对。"
	case "CONFLICT":
		return "版本已变更、目标已存在或目录非空，请重新读取。"
	case "NOT_FOUND":
		return "找不到目标，请刷新目录。"
	case "LIMIT":
		return "超出服务限制。"
	case "INVALID_ARGUMENT":
		return "名称、路径或内容不符合服务要求。"
	default:
		return "未能核对操作结果，请刷新核对。"
	}
}

func liveFilesWriteError(err error) string {
	if miosvc.Code(err) == "" || miosvc.Code(err) == "INTERNAL" {
		return "未确认操作是否完成。请先刷新核对，不会自动重试。"
	}
	return liveFilesError(err)
}

func (st *liveFilesState) handleRPCError(err error) {
	switch miosvc.Code(err) {
	case "FORBIDDEN", "CANCELLED":
		// Fail closed. Do not retry the rejected operation or start an RPC loop.
		st.deny(filesNoAccess)
	case "UNAUTHENTICATED":
		st.deny(filesDisconnected)
	default:
		st.bump()
	}
}

func (st *liveFilesState) beginAction(mode, path, version, initial string, write bool) {
	st.mu.Lock()
	if !st.canActLocked(write) {
		st.mu.Unlock()
		return
	}
	st.clearActionLocked()
	st.actionMode, st.actionTarget, st.actionTargetVer = mode, path, version
	gen := st.actGen
	proj, root := st.projectID, st.rootID
	needVersion := version == "" && (mode == "rename" || mode == "confirm-remove")
	st.actionBusy = needVersion
	st.mu.Unlock()
	st.actionInput.Set(initial)
	st.transferPath.Set("")
	st.bump()
	if needVersion {
		st.fetchActionVersion(proj, root, path, gen, func(version string) {
			st.mu.Lock()
			st.actionTargetVer, st.actionBusy = version, false
			st.mu.Unlock()
			st.bump()
		})
	}
}

func (st *liveFilesState) cancelAction() {
	st.mu.Lock()
	st.clearActionLocked()
	st.mu.Unlock()
	st.transferPath.Set("")
	st.actionInput.Set("")
	st.bump()
}

func (st *liveFilesState) actionMessage(msg string) {
	st.mu.Lock()
	st.actionError = msg
	st.mu.Unlock()
	st.bump()
}

func (st *liveFilesState) createDir(name string) {
	if !liveFilesName(name) {
		st.actionMessage("请输入单个目录名。")
		return
	}
	st.mutate("mkdir", "mkdir", st.joinRel(name), "", "")
}

func (st *liveFilesState) startNewFile(name string) {
	if !liveFilesName(name) {
		st.actionMessage("请输入单个文件名。")
		return
	}
	target := st.joinRel(name)
	st.mu.Lock()
	if !st.canActLocked(true) || st.actionMode != "newfile" {
		st.mu.Unlock()
		return
	}
	st.clearFileLocked()
	st.selectedPath, st.selectedKind, st.isNewFile = target, "file", true
	st.statusMsg = "草稿尚未写入服务。"
	st.mu.Unlock()
	st.resetEditor()
	st.viewTab.Set(1)
	st.bump()
}

func (st *liveFilesState) renameSelected(newName string) {
	if !liveFilesRelative(newName) {
		st.actionMessage("请输入新名称或根内相对路径。")
		return
	}
	st.mu.Lock()
	from, ver := st.actionTarget, st.actionTargetVer
	st.mu.Unlock()
	to := newName
	if !strings.Contains(newName, "/") {
		to = st.joinRel(newName)
	}
	st.mutate("rename", "rename", from, to, ver)
}

func (st *liveFilesState) confirmRemove() {
	st.mu.Lock()
	path, ver := st.actionTarget, st.actionTargetVer
	st.mu.Unlock()
	st.mutate("confirm-remove", "remove", path, "", ver)
}

func (st *liveFilesState) mutate(mode, method, path, to, ver string) {
	st.mu.Lock()
	if !st.canActLocked(true) || st.actionMode != mode || !liveFilesRelative(path) ||
		(method != "mkdir" && !liveFilesVersion(ver)) {
		st.mu.Unlock()
		return
	}
	st.actionBusy, st.actionSent, st.actionError = true, true, ""
	proj, root, dir, gen := st.projectID, st.rootID, st.relPath, st.actGen
	st.mu.Unlock()
	st.bump()
	params := map[string]any{"rootId": root, "path": path}
	if method != "mkdir" {
		params["expected"] = ver
	}
	if method == "rename" {
		params["to"] = to
	}
	st.lc.Call("workspace.files."+method, proj, params, st.lc.NewKey(), func(raw json.RawMessage, err error) {
		var res struct {
			OK bool `json:"ok"`
		}
		if err == nil && (json.Unmarshal(raw, &res) != nil || !res.OK) {
			err = fmt.Errorf("invalid mutation receipt")
		}
		st.mu.Lock()
		if !st.validActionLocked(gen) {
			st.mu.Unlock()
			return
		}
		st.clearActionLocked()
		if err != nil {
			st.statusMsg = liveFilesWriteError(err)
			st.mu.Unlock()
			st.handleRPCError(err)
			if miosvc.Code(err) == "CONFLICT" {
				st.loadDir(proj, root, dir)
			}
			return
		}
		clear := method == "remove" && st.selectedPath == path
		switch method {
		case "mkdir":
			st.statusMsg = "已创建目录 " + path
		case "rename":
			st.statusMsg = "已重命名为 " + to
			if st.selectedPath == path {
				st.selectedPath = to
			}
		case "remove":
			st.statusMsg = "已删除 " + path
			if clear {
				st.clearFileLocked()
			}
		}
		st.mu.Unlock()
		if clear {
			st.resetEditor()
		}
		st.loadDir(proj, root, dir)
	})
}

// Directory versions are in list; binary file versions are only available
// through download. Use the first block for version discovery, never a direct open.
func (st *liveFilesState) fetchActionVersion(proj, root, path string, gen uint64, done func(string)) {
	st.callDownload(proj, root, path, 0, "", func(res liveFilesDownload, err error) {
		if !st.validAction(gen) {
			return
		}
		if err != nil {
			st.finishTransfer(gen, "", err)
			return
		}
		done(res.Version)
	})
}

func (st *liveFilesState) validAction(gen uint64) bool {
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.validActionLocked(gen)
}

func (st *liveFilesState) finishTransfer(gen uint64, msg string, err error) {
	st.mu.Lock()
	if !st.validActionLocked(gen) {
		st.mu.Unlock()
		return
	}
	st.clearActionLocked()
	st.statusMsg = msg
	if err != nil && msg == "" {
		st.statusMsg = liveFilesWriteError(err)
	}
	st.mu.Unlock()
	st.transferPath.Set("")
	st.actionInput.Set("")
	st.handleRPCError(err)
}

type liveFilesDownload struct {
	Version string `json:"version"`
	Size    int    `json:"size"`
	Offset  int    `json:"offset"`
	Data    []byte `json:"data"`
	Final   bool   `json:"final"`
}

func (st *liveFilesState) callDownload(proj, root, path string, offset int, version string, done func(liveFilesDownload, error)) {
	params := map[string]any{"rootId": root, "path": path, "offset": offset}
	if version != "" {
		params["version"] = version
	}
	st.lc.Call("workspace.files.download", proj, params, "", func(raw json.RawMessage, err error) {
		var res liveFilesDownload
		if err == nil {
			err = json.Unmarshal(raw, &res)
			end := offset + len(res.Data)
			if err == nil && (!liveFilesVersion(res.Version) || (version != "" && res.Version != version) ||
				res.Offset != offset || res.Size > liveFilesMaxTransfer || end > res.Size || len(res.Data) > liveFilesUploadChunk ||
				res.Final != (end == res.Size) || (!res.Final && len(res.Data) == 0)) {
				err = fmt.Errorf("invalid download block")
			}
		}
		done(res, err)
	})
}

func (st *liveFilesState) startDownload(path, saveTo string) {
	st.mu.Lock()
	if !st.canActLocked(false) || st.actionMode != "download" || st.actionTarget != path || !liveFilesRelative(path) {
		st.mu.Unlock()
		return
	}
	st.actionBusy, st.actionSent, st.actionError = true, true, ""
	proj, root, ver, gen := st.projectID, st.rootID, st.actionTargetVer, st.actGen
	st.mu.Unlock()
	st.bump()
	var data []byte
	var next func(string, int)
	next = func(version string, size int) {
		st.callDownload(proj, root, path, len(data), version, func(res liveFilesDownload, err error) {
			if !st.validAction(gen) {
				return
			}
			if err != nil || (size >= 0 && size != res.Size) {
				st.finishTransfer(gen, "下载未完成，未写入本机。请刷新后核对文件。", err)
				return
			}
			data = append(data, res.Data...)
			if !res.Final {
				next(res.Version, res.Size)
				return
			}
			if fmt.Sprintf("%x", sha256.Sum256(data)) != res.Version {
				st.finishTransfer(gen, "下载内容与服务版本不符，未写入本机。", nil)
				return
			}
			if saveTo == "" {
				st.finishTransfer(gen, "已校验下载 "+path, nil)
				return
			}
			// Recheck all project roots just before touching the export path.
			st.listProjects(func() bool { return st.validAction(gen) }, func(projects []liveFileProject, err error) {
				if err != nil || liveFilesExport(projects, saveTo, data) != nil {
					st.finishTransfer(gen, "未能导出。请选择项目目录外尚不存在的本机文件。", nil)
					return
				}
				st.finishTransfer(gen, "已下载 "+path, nil)
			})
		})
	}
	next(ver, -1)
}

func (st *liveFilesState) prepareUpload(remoteName, localPath string) {
	if !liveFilesName(remoteName) || strings.TrimSpace(localPath) == "" {
		st.actionMessage("请输入目标文件名和项目目录外的本机来源。")
		return
	}
	target := st.joinRel(remoteName)
	st.mu.Lock()
	if !st.canActLocked(true) || st.actionMode != "upload" || st.listLoading || st.listError != "" {
		st.mu.Unlock()
		return
	}
	st.clearActionLocked()
	st.actionMode, st.actionTarget, st.actionLocal = "confirm-upload", target, localPath
	proj, root, gen := st.projectID, st.rootID, st.actGen
	var exists bool
	for _, e := range st.entries {
		if e.Name == remoteName {
			if e.Kind != "file" {
				st.actionMode = "upload"
				st.mu.Unlock()
				st.actionMessage("同名目录已存在。")
				return
			}
			exists = true
			break
		}
	}
	if exists {
		st.actionMode, st.actionBusy = "confirm-upload-overwrite", true
	}
	st.mu.Unlock()
	st.bump()
	if exists {
		st.fetchActionVersion(proj, root, target, gen, func(version string) {
			st.mu.Lock()
			st.actionTargetVer, st.actionBusy = version, false
			st.mu.Unlock()
			st.bump()
		})
	}
}

func (st *liveFilesState) confirmUpload() {
	st.mu.Lock()
	mode, path, ver, localPath := st.actionMode, st.actionTarget, st.actionTargetVer, st.actionLocal
	if !st.canActLocked(true) || !liveFilesRelative(path) || localPath == "" ||
		!((mode == "confirm-upload" && ver == "") || (mode == "confirm-upload-overwrite" && liveFilesVersion(ver))) {
		st.mu.Unlock()
		return
	}
	proj, root, dir, gen := st.projectID, st.rootID, st.relPath, st.actGen
	st.actionBusy, st.actionSent, st.actionError = true, true, ""
	st.mu.Unlock()
	st.bump()
	st.listProjects(func() bool { return st.validAction(gen) }, func(projects []liveFileProject, err error) {
		if err != nil {
			st.finishTransfer(gen, "无法核对本机文件与项目目录的隔离。", nil)
			return
		}
		go func() {
			data, err := liveFilesImport(projects, localPath)
			st.lc.dispatchUI(func() {
				if !st.validAction(gen) {
					return
				}
				if err != nil {
					st.finishTransfer(gen, "请选择项目目录外、8 MiB 以内的本机普通文件。", nil)
					return
				}
				st.uploadChunk(proj, root, dir, path, ver, "", gen, 0, data)
			})
		}()
	})
}

func (st *liveFilesState) uploadChunk(proj, root, dir, target, ver, uploadID string, gen uint64, offset int, data []byte) {
	end := min(offset+liveFilesUploadChunk, len(data))
	final := end == len(data)
	params := map[string]any{
		"rootId": root, "path": target, "expected": liveFilesExpected(ver),
		"offset": offset, "data": base64.StdEncoding.EncodeToString(data[offset:end]), "final": final,
	}
	if uploadID != "" {
		params["uploadId"] = uploadID
	}
	st.lc.Call("workspace.files.upload", proj, params, st.lc.NewKey(), func(raw json.RawMessage, err error) {
		if !st.validAction(gen) {
			return
		}
		var res struct {
			UploadID string `json:"uploadId"`
			Offset   int    `json:"offset"`
			Final    bool   `json:"final"`
			Version  string `json:"version"`
			Size     int    `json:"size"`
		}
		if err == nil {
			err = json.Unmarshal(raw, &res)
			if err == nil && (res.Final != final || (!final && (res.Offset != end || res.UploadID == "" ||
				(uploadID != "" && res.UploadID != uploadID))) ||
				(final && (res.Size != len(data) || res.Version != fmt.Sprintf("%x", sha256.Sum256(data))))) {
				err = fmt.Errorf("invalid upload receipt")
			}
		}
		if err != nil {
			st.finishTransfer(gen, "", err)
			if miosvc.Code(err) == "CONFLICT" {
				st.loadDir(proj, root, dir)
			}
			return
		}
		if !final {
			st.uploadChunk(proj, root, dir, target, ver, res.UploadID, gen, end, data)
			return
		}
		st.finishTransfer(gen, "已上传 "+target, nil)
		st.loadDir(proj, root, dir)
	})
}

// Transfer paths are supplied explicitly by the user and are never derived
// from a workspace root or file path. Resolve the parent and compare against
// every configured project before opening; os.Root confines the final lookup.
func liveFilesLocalParent(projects []liveFileProject, localPath string, importing bool) (*os.Root, string, error) {
	bad := fmt.Errorf("not a separate local transfer path")
	if !filepath.IsAbs(localPath) || strings.HasPrefix(filepath.ToSlash(localPath), "//") {
		return nil, "", bad
	}
	path := filepath.Clean(localPath)
	if importing {
		// Include the target in canonicalization so a symlink into any project is denied.
		var err error
		path, err = filepath.EvalSymlinks(path)
		if err != nil {
			return nil, "", bad
		}
	}
	parent, err := filepath.EvalSymlinks(filepath.Dir(path))
	name := filepath.Base(path)
	if err != nil || !filepath.IsAbs(parent) || strings.HasPrefix(filepath.ToSlash(parent), "//") || !filepath.IsLocal(name) || strings.Contains(name, ":") {
		return nil, "", bad
	}
	for _, proj := range projects {
		for _, root := range proj.Roots {
			if liveFilesWithin(root, parent) {
				return nil, "", bad
			}
			canonical, err := filepath.EvalSymlinks(root)
			if err == nil && liveFilesWithin(canonical, parent) {
				return nil, "", bad
			}
		}
	}
	dir, err := os.OpenRoot(parent)
	return dir, name, err
}

func liveFilesWithin(root, candidate string) bool {
	// Conservative folding also covers case aliases on Windows.
	rel, err := filepath.Rel(strings.ToLower(filepath.Clean(root)), strings.ToLower(candidate))
	return err == nil && (rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))))
}

func liveFilesImport(projects []liveFileProject, localPath string) ([]byte, error) {
	dir, name, err := liveFilesLocalParent(projects, localPath, true)
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	info, err := dir.Lstat(name)
	if err != nil || !info.Mode().IsRegular() || info.Size() > liveFilesMaxTransfer {
		return nil, fmt.Errorf("not a transferable file")
	}
	f, err := dir.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if opened, err := f.Stat(); err != nil || !os.SameFile(info, opened) || !liveFilesSingleLink(f) {
		return nil, fmt.Errorf("transfer source changed")
	}
	data, err := io.ReadAll(io.LimitReader(f, liveFilesMaxTransfer+1))
	if len(data) > liveFilesMaxTransfer {
		return nil, fmt.Errorf("transfer source too large")
	}
	return data, err
}

func liveFilesExport(projects []liveFileProject, localPath string, data []byte) error {
	dir, name, err := liveFilesLocalParent(projects, localPath, false)
	if err != nil {
		return err
	}
	defer dir.Close()
	// Publish complete bytes only, without replacing a local file or
	// following a target link. Like workspace create, Link is exclusive.
	tmp := ".mio-transfer-" + miosvc.NewKey()
	f, err := dir.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	defer dir.Remove(tmp)
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return dir.Link(tmp, name)
}

func (st *liveFilesState) handleEvent(raw json.RawMessage) {
	var ev liveEventEnvelope
	if json.Unmarshal(raw, &ev) != nil {
		return
	}
	st.mu.Lock()
	proj, root, dir := st.projectID, st.rootID, st.relPath
	st.mu.Unlock()
	if ev.Type == "project.changed" || ev.Type == "project.created" {
		if proj == "" && st.lc.ProjectID() == "" {
			st.reloadProjectAndRoots()
			return
		}
		var ref struct {
			ID string `json:"id"`
		}
		if json.Unmarshal(ev.Data, &ref) == nil && ref.ID == proj && proj != "" {
			st.loadProjectMetaAndRoots(proj)
		}
		return
	}
	if ev.Type != "workspace.changed" || ev.ProjectID == nil || *ev.ProjectID != proj {
		return
	}
	var data struct {
		Kind string `json:"kind"`
		ID   string `json:"id"`
	}
	if json.Unmarshal(ev.Data, &data) != nil || data.Kind != "files" || data.ID != root || root == "" {
		return
	}
	st.mu.Lock()
	// The event identifies the root, not the file. Do not replace a candidate
	// or interfere with our own in-flight mutation. Invalidate confirmations
	// that have not yet been submitted; an in-flight RPC is version guarded.
	busy := st.actionBusy && st.actionSent
	if st.actionMode != "" && !busy && st.actionMode != "download" {
		st.clearActionLocked()
		st.statusMsg = "目录内容有变更，请重新核对并确认。"
	}
	refresh := !busy && st.actionMode == "" && st.viewTab.Peek() != 1 &&
		st.selectedPath != "" && !st.fileLoading && !st.isNewFile && st.selectedKind == "file" &&
		st.candidateText == st.baseText && st.conflictMsg == ""
	path := st.selectedPath
	st.mu.Unlock()
	st.loadDir(proj, root, dir)
	if refresh {
		st.readFile(path, false)
	}
}

func parseUnifiedDiff(patch string) []p10DiffLine {
	var out []p10DiffLine
	inHunk := false
	for ln := range strings.SplitSeq(strings.TrimSuffix(patch, "\n"), "\n") {
		if strings.HasPrefix(ln, "@@") {
			inHunk = true
		}
		if !inHunk {
			continue
		}
		if len(out) == liveFilesDisplayLines {
			return append(out, p10Ctx("… 其余差异未显示"))
		}
		switch {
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
	unsub := lc.SubscribeEvents(st.handleEvent)
	ui.OnCleanup(func() {
		unsub()
		st.mu.Lock()
		// Preserve the same-scope draft, but never reuse an authorization
		// or a pending confirmation after subscriptions were released.
		st.authGen++
		st.dirGen++
		st.fileGen++
		st.permLoaded = false
		st.clearActionLocked()
		st.mu.Unlock()
	})
	st.mu.Lock()
	recheck := st.initialized && !st.permLoaded && st.boundProjID == lc.ProjectID()
	st.mu.Unlock()
	st.ensureInitialized()
	if recheck {
		st.reloadProjectAndRoots()
	}
	ui.Watch(lc.WatchScope, func(_, _ string) { st.ensureInitialized() })
	lc.mu.Lock()
	wasConnected := lc.status.Connected
	lc.mu.Unlock()
	ui.Watch(func() bool {
		_ = lc.Watch()
		lc.mu.Lock()
		defer lc.mu.Unlock()
		return lc.status.Connected
	}, func(connected, _ bool) {
		if connected == wasConnected {
			return
		}
		wasConnected = connected
		if connected {
			st.reloadProjectAndRoots()
		} else {
			st.deny(filesDisconnected)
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
	blocked := st.blocked
	canRead := st.canRead
	canWrite := st.permLoaded && st.canWrite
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
	actionGen, actionVersion := st.actGen, st.actionTargetVer
	actionLocal := st.actionLocal
	actionMode := st.actionMode
	actionTarget := st.actionTarget
	actionError := st.actionError
	actionBusy := st.actionBusy
	statusMsg := st.statusMsg
	if !permLoaded {
		roots, rootID, relPath, statusMsg = nil, "", "", ""
	}
	st.mu.Unlock()

	ui.Column().Style(
		s.Width(s.Fill), s.Height(s.Fill), s.Direction(s.Vertical),
		s.Background(c.Card), s.Font(kitFontSans), s.MinHeight(0),
	).Children(func() {
		liveFilesTopBar(st, c, light, projID, projName, projects, roots, rootID, relPath, canRead, canWrite)

		if !permLoaded {
			liveFilesNoticeBox(c, "正在加载项目文件…", "")
			return
		}
		if blocked != filesNotBlocked {
			liveFilesBlocked(a, c, light, blocked, projID, len(projects) > 0)
			return
		}

		if actionMode != "" {
			liveFilesActionBar(st, c, light, actionGen, actionMode, actionTarget, actionVersion, actionLocal, actionError, actionBusy)
		}

		liveFilesListSection(st, c, light, relPath, entries, listLoading, listError, selectedPath, canWrite)

		liveFilesDetailSection(st, c, light, selectedPath, fileVersion, fileSize, baseText, candidateText, fileLoading, fileError, isNewFile, diffLines, diffLoading, diffError, conflictMsg, canWrite, actionBusy || actionMode != "")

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
				title := projName
				if title == "" {
					title = "项目文件"
				}
				for _, root := range roots {
					if root.RootID == rootID {
						title += " / " + root.Name
						break
					}
				}
				ui.Text(title).Style(s.FontSize(kitFont(kitSizeCaption)), s.TextColor(c.Ink),
					s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…"))
			})

			ui.Row().Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4), s.NoShrink(true)).Children(func() {

				kitButtonWith(light, kitBtnGhost, "刷新", func() {
					st.reloadProjectAndRoots()
				}, func() {
					icon("rotate-ccw", 12, c.Muted)
				}).Style(s.Height(24), s.Padding(0, 6))

				if canRead && canWrite && rootID != "" {
					for _, item := range []struct{ mode, label string }{{"mkdir", "+目录"}, {"newfile", "+文件"}, {"upload", "上传"}} {
						kitButton(light, kitBtnGhost, item.label, func() {
							st.beginAction(item.mode, "", "", "", true)
						}).Style(s.Height(24), s.Padding(0, 6))
					}
				}
			})
		})

		if len(roots) > 1 || (st.lc.ProjectID() == "" && len(projects) > 0) {
			ui.ScrollView().Style(s.Width(s.Fill), s.MaxHeight(74), s.MinHeight(0)).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(4), s.Padding(2, p10PanelPadH)).Children(func() {
					if st.lc.ProjectID() == "" {
						for _, proj := range projects {
							liveFilesChoice(light, "项目 · "+proj.Name, proj.ID == projID, func() { st.selectProject(proj.ID) })
						}
					}
					if len(roots) > 1 {
						for _, root := range roots {
							liveFilesChoice(light, "根 · "+root.Name, root.RootID == rootID, func() { st.selectRoot(root.RootID) })
						}
					}
				})
			})
		}
		if relPath != "" {
			ui.Row().Style(s.Width(s.Fill), s.Height(28), s.Align(s.Center), s.Gap(4), s.Padding(0, p10PanelPadH)).Children(func() {
				kitButton(light, kitBtnGhost, "根目录", func() { st.openDir("") })
				ui.Text(relPath).Style(s.Font(kitFontMono), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(c.Muted),
					s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…"))
			})
		}
	})
}

func liveFilesChoice(light bool, label string, active bool, click func()) {
	kind := kitBtnGhost
	if active {
		kind = kitBtnSecondary
	}
	kitButtonWith(light, kind, label, click, func() {
		ui.Text(label).Style(s.SingleLine(true), s.Ellipsis("…"))
	}).Style(s.MaxWidth(230))
}

func liveFilesActionBar(st *liveFilesState, c Colors, light bool, gen uint64, mode, target, version, local, errMsg string, busy bool) {
	ui.Column().Style(s.Width(s.Fill), s.NoShrink(true), s.Gap(6), s.Padding(8, p10PanelPadH), s.Background(c.Well)).Children(func() {
		title, label := "", ""
		var confirm func()
		input := func(placeholder string) {
			kitInput(light, st.actionInput, placeholder).Label(placeholder).Style(s.Width(s.Fill))
		}
		transfer := func(placeholder string) {
			kitInput(light, st.transferPath, placeholder).Label(placeholder).Style(s.Width(s.Fill))
		}
		switch mode {
		case "mkdir":
			title, label = "新建目录", "确认创建"
			input("目录名称")
			confirm = func() { st.createDir(st.actionInput.Peek()) }
		case "newfile":
			title, label = "新建文本文件", "打开草稿"
			input("文件名称")
			confirm = func() { st.startNewFile(st.actionInput.Peek()) }
		case "rename":
			title, label = "重命名："+target, "确认重命名"
			input("新名称或根内相对路径")
			confirm = func() { st.renameSelected(st.actionInput.Peek()) }
		case "upload":
			title, label = "上传至当前目录", "核对上传"
			input("目标文件名")
			transfer("项目外本机文件绝对路径")
			confirm = func() { st.prepareUpload(st.actionInput.Peek(), st.transferPath.Peek()) }
		case "download":
			title, label = "下载："+target, "开始下载"
			transfer("项目外新文件绝对路径；留空仅校验")
			confirm = func() { st.startDownload(target, st.transferPath.Peek()) }
		case "confirm-write":
			title, label, confirm = "确认创建并写入文件："+target, "确认保存", st.confirmWrite
		case "confirm-overwrite":
			title, label, confirm = "确认覆盖保存文件："+target, "确认保存", st.confirmWrite
		case "confirm-upload", "confirm-upload-overwrite":
			title, label, confirm = "确认上传："+target, "确认上传", st.confirmUpload
			if mode == "confirm-upload-overwrite" {
				title, label = "确认覆盖上传："+target, "确认覆盖上传"
			}
			title += " ← " + filepath.Base(local)
		case "confirm-remove":
			title, label, confirm = "确认永久删除："+target, "确认删除", st.confirmRemove
		}
		if version != "" && liveFilesVersion(version) {
			ui.Text("版本 "+version[:8]).Style(s.Font(kitFontMono), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(c.Muted))
		}
		if title != "" {
			ui.Text(title).Style(s.FontSize(kitFont(kitSizeCaption)), s.TextColor(c.Ink))
		}
		if errMsg != "" {
			ui.Text(errMsg).Style(s.FontSize(kitFont(kitSizeCaption)), s.TextColor(kitToneText(light, kitToneErr)))
		}
		ui.Row().Style(s.Gap(6), s.Wrap(true)).Children(func() {
			if confirm != nil {
				needsVersion := mode == "rename" || mode == "confirm-remove" || mode == "confirm-upload-overwrite"
				kitButton(light, kitBtnPrimary, label, st.action(gen, confirm)).Disabled(busy || (needsVersion && !liveFilesVersion(version)))
			}
			kitButton(light, kitBtnGhost, "取消", st.action(gen, st.cancelAction)).Disabled(busy)
		})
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
							st.beginAction("download", fullRel, "", "", false)
						}, func() { icon("download", 12, c.Muted) }).Style(s.Height(22), s.Padding(0, 4))
					}
					if canWrite {
						kitButton(light, kitBtnGhost, "改名", func() {
							st.beginAction("rename", fullRel, e.Version, e.Name, true)
						}).Style(s.Height(22), s.Padding(0, 4))
						kitButton(light, kitBtnGhost, "删", func() {
							st.beginAction("confirm-remove", fullRel, e.Version, "", true)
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
		previewText := baseText
		if isNewFile {
			previewText = candidateText
		}
		validText := !fileLoading && fileError == "" && (isNewFile || fileVersion != "")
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
					tabs[1] = "候选"
				}
				for idx, lbl := range tabs {
					tabIdx := idx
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
					}).Disabled(busy || !validText).Style(s.Height(22), s.Padding(0, 6))
				}
				if canWrite && validText && conflictMsg == "" {
					ui.DynamicOn(func() bool { return isNewFile || st.editText.Get() != baseText }, func(dirty bool) {
						if dirty {
							kitButton(light, kitBtnPrimary, "保存", st.requestSaveConfirm).Disabled(busy).Style(s.Height(22), s.Padding(0, 8))
						}
					})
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
				ui.Row().Style(s.Wrap(true), s.Gap(6)).Children(func() {
					kitButton(light, kitBtnSecondary, "使用远端版本", st.acceptServerVersion).Disabled(busy || fileLoading).Style(s.Height(24))
					if canWrite {
						if !diffLoading && st.diffVersion == fileVersion && validText {
							kitButton(light, kitBtnPrimary, "以最新基准确认覆盖", st.requestSaveConfirm).Disabled(busy).Style(s.Height(24))
						} else if !diffLoading && !fileLoading {
							kitButton(light, kitBtnSecondary, "重新读取并保留候选", func() { st.readFile(selectedPath, true) }).Disabled(busy).Style(s.Height(24))
						}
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
				ta := kitTextArea(light, st.editText, "输入用于比较的候选文本…", 120).ReadOnly(busy)
				ta.Label("候选文本")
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
					if previewText == "" {
						ui.Text("（空文件）").Style(s.FontSize(kitFont(kitSizeCaption)), s.TextColor(c.Subtle))
						return
					}
					for i, line := range strings.SplitN(previewText, "\n", liveFilesDisplayLines+1) {
						if i == liveFilesDisplayLines {
							ui.Text("… 其余内容未显示，可下载原始文件。").Style(s.FontSize(kitFont(kitSizeCaption)), s.TextColor(c.Muted))
							break
						}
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

// Use the same project entry as the sidebar, without making authorization changes here.
func liveFilesBlocked(a *App, c Colors, light bool, issue liveFilesBlock, projectID string, hasProjects bool) {
	title, hint := "无法加载项目文件", "请刷新后再试。"
	label, open := "", func() { a.GoTo(12) }
	switch issue {
	case filesNoProject:
		title, hint = "请选择项目", "选择上方的项目，或打开有文件访问权限的项目会话。"
		if !hasProjects {
			title, hint = "还没有项目", "可在设置的「Bot 与项目」中新建 Bot。需要使用文件时再选择目录。"
			label = "打开 Bot 与项目"
		}
	case filesNoFolder, filesFolderUnavailable:
		title, hint = "尚未选择项目目录", "在设置的「Bot 与项目」中选择目录并保存，即可在这里打开文件。"
		if issue == filesFolderUnavailable {
			title, hint = "项目目录已不可用", "请重新选择目录并保存，或切换到有文件访问权限的项目。"
		}
		label = "编辑项目目录"
		open = func() { shellOpenLiveProject(a, projectID) }
	case filesPaused, filesArchived:
		title, hint = "项目已暂停", "请先恢复项目，或切换到有文件访问权限的项目。"
		if issue == filesArchived {
			title = "项目已归档"
		}
		label = "打开 Bot 与项目"
		open = func() {
			if projectID != "" {
				liveProjectsStateOf(a, liveFor(a)).selectProject(projectID)
			}
			a.GoTo(12)
		}
	case filesNoAccess:
		title, hint = "当前项目无权访问文件", "请切换到有文件访问权限的项目。"
		label = "打开 Bot 与项目"
	case filesDisconnected:
		title, hint = "连接已断开", "重新连接后可继续浏览文件。"
	}
	liveFilesNoticeBox(c, title, hint, func() {
		if label != "" {
			kitButton(light, kitBtnSecondary, label, open).Style(s.MinHeight(36))
		}
	})
}

func liveFilesNoticeBox(c Colors, title, sub string, actions ...func()) {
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
				s.Width(s.Fill), s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(c.Muted),
			)
		}
		for _, action := range actions {
			action()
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
			msg = "项目文件"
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
