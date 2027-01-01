package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/lmy414/RoamBlocks/apps/desktop/internal/miosvc"
)

type fakeLiveFilesTransport struct {
	mu           sync.Mutex
	calls        []string
	permissions  []string
	projectState string
	roots        []liveFileRoot
	files        map[string]string // path -> text
	versions     map[string]string // path -> version
	forceConf    bool
	eventCh      chan json.RawMessage
}

func newFakeLiveFilesTransport() *fakeLiveFilesTransport {
	vReadme := fakeVersion("readme-v1")
	vApp := fakeVersion("app-v1")
	return &fakeLiveFilesTransport{
		permissions:  []string{"workspace.files.read", "workspace.files.write"},
		projectState: "active",
		roots: []liveFileRoot{
			{RootID: "root-1", Name: "workspace-main"},
		},
		files: map[string]string{
			"README.md":   "# Mio Live Files\n\n第一行内容\n第二行内容\n",
			"src/main.go": "package main\n\nfunc main() {}\n",
		},
		versions: map[string]string{
			"README.md":   vReadme,
			"src/main.go": vApp,
		},
		eventCh: make(chan json.RawMessage, 16),
	}
}

func fakeVersion(seed string) string {
	sum := sha256.Sum256([]byte(seed))
	return hex.EncodeToString(sum[:])
}

func (f *fakeLiveFilesTransport) Contract(context.Context) (json.RawMessage, error) {
	return json.RawMessage(`{"version":"v1"}`), nil
}

func (f *fakeLiveFilesTransport) Call(_ context.Context, method, projectID string, params any, _ string, out any) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, method)

	rawParams, _ := json.Marshal(params)
	var p map[string]any
	_ = json.Unmarshal(rawParams, &p)

	encodeOut := func(v any) error {
		if out == nil {
			return nil
		}
		b, _ := json.Marshal(v)
		if rawPtr, ok := out.(*json.RawMessage); ok {
			*rawPtr = b
			return nil
		}
		return json.Unmarshal(b, out)
	}

	hasPerm := func(capName string) bool {
		if f.projectState != "active" {
			return false
		}
		for _, perm := range f.permissions {
			if perm == capName {
				return true
			}
		}
		return false
	}

	switch method {
	case "service.status":
		return encodeOut(map[string]any{
			"available": true,
			"reason":    "",
			"workspace": true,
			"cursor":    1,
		})
	case "session.list":
		return encodeOut(map[string]any{
			"items": []liveSession{
				{ID: "main", Title: "Mio 主聊", Role: "private", Revision: 1},
			},
			"next": nil,
		})
	case "message.list":
		return encodeOut(map[string]any{"items": []liveMessage{}, "next": nil})
	case "draft.get":
		return encodeOut(nil)
	case "project.list":
		return encodeOut(map[string]any{
			"items": []liveFileProject{
				{
					ID:           "proj-1",
					Name:         "RoamBlocks",
					BotName:      "工程 Bot",
					Permissions:  append([]string(nil), f.permissions...),
					Roots:        []string{"/synth/root"},
					State:        f.projectState,
					GrantVersion: 1,
					Revision:     1,
				},
			},
		})
	case "project.get":
		if projectID == "" {
			projectID = "proj-1"
		}
		return encodeOut(liveFileProject{
			ID:           projectID,
			Name:         "RoamBlocks",
			BotName:      "工程 Bot",
			Permissions:  append([]string(nil), f.permissions...),
			Roots:        []string{"/synth/root"},
			State:        f.projectState,
			GrantVersion: 1,
			Revision:     1,
		})
	case "workspace.roots":
		if !hasPerm("workspace.files.read") {
			return &miosvc.Error{Code: "FORBIDDEN", Message: "工作现场未授权"}
		}
		return encodeOut(f.roots)
	case "workspace.files.list":
		if !hasPerm("workspace.files.read") {
			return &miosvc.Error{Code: "FORBIDDEN", Message: "工作现场未授权"}
		}
		rel, _ := p["path"].(string)
		if rel == "src" {
			return encodeOut([]liveFileEntry{
				{Name: "main.go", Kind: "file", Size: int64(len(f.files["src/main.go"]))},
			})
		}
		return encodeOut([]liveFileEntry{
			{Name: "src", Kind: "directory", Size: 0, Version: fakeVersion("dir-src")},
			{Name: "README.md", Kind: "file", Size: int64(len(f.files["README.md"]))},
		})
	case "workspace.files.read":
		if !hasPerm("workspace.files.read") {
			return &miosvc.Error{Code: "FORBIDDEN", Message: "工作现场未授权"}
		}
		path, _ := p["path"].(string)
		txt, ok := f.files[path]
		if !ok {
			return &miosvc.Error{Code: "NOT_FOUND", Message: "找不到指定资源"}
		}
		return encodeOut(map[string]any{
			"version": f.versions[path],
			"size":    len(txt),
			"text":    txt,
		})
	case "workspace.files.diff":
		if !hasPerm("workspace.files.read") {
			return &miosvc.Error{Code: "FORBIDDEN", Message: "工作现场未授权"}
		}
		path, _ := p["path"].(string)
		cand, _ := p["text"].(string)
		orig := f.files[path]
		patch := "@@ -1,2 +1,2 @@\n-" + strings.TrimSpace(orig) + "\n+" + strings.TrimSpace(cand) + "\n"
		return encodeOut(map[string]any{
			"version": f.versions[path],
			"patch":   patch,
		})
	case "workspace.files.write":
		if !hasPerm("workspace.files.write") {
			return &miosvc.Error{Code: "FORBIDDEN", Message: "工作现场未授权"}
		}
		path, _ := p["path"].(string)
		txt, _ := p["text"].(string)
		exp, _ := p["expected"].(string)
		if f.forceConf || (exp != "" && f.versions[path] != exp) {
			f.forceConf = false
			return &miosvc.Error{Code: "CONFLICT", Message: "资源状态已变化，请重新读取"}
		}
		f.files[path] = txt
		f.versions[path] = fakeVersion(path + ":" + txt)
		return encodeOut(map[string]any{
			"version": f.versions[path],
			"size":    len(txt),
		})
	}
	return errors.New("unexpected method: " + method)
}

func (f *fakeLiveFilesTransport) Events(ctx context.Context, _ int64, onEvent func(json.RawMessage) error) error {
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case raw := <-f.eventCh:
			if err := onEvent(raw); err != nil {
				return err
			}
		}
	}
}

func (f *fakeLiveFilesTransport) Stream(ctx context.Context, _ string, _ string, _ any, _ func(json.RawMessage) error) error {
	<-ctx.Done()
	return ctx.Err()
}

func (f *fakeLiveFilesTransport) Close() error { return nil }

func waitLiveCond(t *testing.T, desc string, cond func() bool) {
	t.Helper()
	dl := time.Now().Add(4 * time.Second)
	for time.Now().Before(dl) {
		if cond() {
			return
		}
		time.Sleep(15 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", desc)
}

func TestLiveFilesPanelReadWriteConflictAndRevoke(t *testing.T) {
	callbacks := make(chan func(), 64)
	drainCallbacks := func() {
		for {
			select {
			case fn := <-callbacks:
				fn()
			default:
				return
			}
		}
	}
	waitUI := func(desc string, cond func() bool) {
		t.Helper()
		dl := time.Now().Add(4 * time.Second)
		for time.Now().Before(dl) {
			drainCallbacks()
			if cond() {
				return
			}
			time.Sleep(15 * time.Millisecond)
		}
		t.Fatalf("timed out waiting for %s", desc)
	}

	a := NewApp()
	ft := newFakeLiveFilesTransport()
	lc := attachLiveClient(a, ft, t.TempDir())
	lc.SetPostMain(func(fn func()) { callbacks <- fn })
	defer lc.Close()
	lc.Refresh()
	lc.SetActivePanelTab(PaneFiles)

	st := liveFilesStateFor(a, lc)
	tt := ui.NewTester(a.View, 1440, 900)
	defer tt.Close()

	waitUI("initial roots and directory loaded", func() bool {
		st.mu.Lock()
		defer st.mu.Unlock()
		return st.permLoaded && len(st.roots) == 1 && len(st.entries) == 2
	})
	tt.Frame()

	if !tt.HasText("README.md") || !tt.HasText("可读写") {
		t.Fatalf("expected README.md and 可读写 in files panel")
	}

	// Click README.md to read it.
	if err := tt.Click("README.md"); err != nil {
		t.Fatalf("click README.md: %v", err)
	}
	waitUI("README.md loaded", func() bool {
		st.mu.Lock()
		defer st.mu.Unlock()
		return st.selectedPath == "README.md" && !st.fileLoading && st.fileVersion != ""
	})
	tt.Frame()

	// Edit candidate text and view diff.
	st.updateCandidateText("# Mio Live Files\n\n已修改的内容\n")
	st.viewTab.Set(2)
	st.computeDiff()
	waitUI("diff computed", func() bool {
		st.mu.Lock()
		defer st.mu.Unlock()
		return !st.diffLoading && len(st.diffLines) > 0
	})
	tt.Frame()

	// Capture screenshot if MIO_CAPTURE_227 is set.
	if shotPath := strings.TrimSpace(os.Getenv("MIO_CAPTURE_227")); shotPath != "" {
		if err := os.MkdirAll(filepath.Dir(shotPath), 0o755); err != nil {
			t.Fatalf("mkdir capture dir: %v", err)
		}
		f, err := os.Create(shotPath)
		if err != nil {
			t.Fatalf("create capture file: %v", err)
		}
		if err := png.Encode(f, tt.Image()); err != nil {
			_ = f.Close()
			t.Fatalf("encode capture png: %v", err)
		}
		_ = f.Close()
	}

	// Save requires explicit confirmation -> simulate server CONFLICT first.
	ft.mu.Lock()
	ft.files["README.md"] = "# Mio Live Files\n\n远端已更新\n"
	ft.versions["README.md"] = fakeVersion("remote-v2")
	ft.mu.Unlock()

	if err := tt.Click("保存"); err != nil {
		t.Fatalf("click 保存: %v", err)
	}
	tt.Frame()
	if !tt.HasText("确认覆盖保存文件：README.md") {
		t.Fatalf("expected explicit save confirmation prompt")
	}
	if err := tt.Click("确认保存"); err != nil {
		t.Fatalf("click 确认保存: %v", err)
	}
	waitUI("conflict surfaced and latest version reloaded", func() bool {
		st.mu.Lock()
		defer st.mu.Unlock()
		return st.conflictMsg != "" && st.fileVersion == fakeVersion("remote-v2")
	})
	tt.Frame()
	if !tt.HasText("使用远端版本") || !tt.HasText("以最新基准确认覆盖") {
		t.Fatalf("expected conflict resolution buttons")
	}

	// Confirm overwrite with latest baseline.
	if err := tt.Click("以最新基准确认覆盖"); err != nil {
		t.Fatalf("click 以最新基准确认覆盖: %v", err)
	}
	tt.Frame()
	if err := tt.Click("确认保存"); err != nil {
		t.Fatalf("click 确认保存 2: %v", err)
	}
	waitUI("overwrite save succeeded", func() bool {
		st.mu.Lock()
		defer st.mu.Unlock()
		return st.conflictMsg == "" && strings.Contains(st.statusMsg, "已保存 README.md")
	})

	// Revoke write permission -> project.changed event switches panel to read-only.
	ft.mu.Lock()
	ft.permissions = []string{"workspace.files.read"}
	ft.mu.Unlock()
	ft.eventCh <- json.RawMessage(`{"seq":2,"projectId":null,"type":"project.changed","at":100,"data":{"id":"proj-1","revision":2}}`)
	waitUI("switched to read-only mode", func() bool {
		st.mu.Lock()
		defer st.mu.Unlock()
		return st.canRead && !st.canWrite
	})
	tt.Frame()
	if !tt.HasText("只读") {
		t.Fatalf("expected 只读 badge after write permission revoked")
	}
	if tt.HasText("+目录") || tt.HasText("编辑") {
		t.Fatalf("write controls must be hidden in read-only mode")
	}

	// Pause project -> project.changed event blocks file access without falling back to Demo.
	ft.mu.Lock()
	ft.projectState = "paused"
	ft.mu.Unlock()
	ft.eventCh <- json.RawMessage(`{"seq":3,"projectId":null,"type":"project.changed","at":200,"data":{"id":"proj-1","revision":3}}`)
	waitUI("project paused blocks file access", func() bool {
		st.mu.Lock()
		defer st.mu.Unlock()
		return !st.canRead && st.permError != ""
	})
	tt.Frame()
	if !tt.HasText("无权限") {
		t.Fatalf("expected 无权限 status when project is paused")
	}
}

func TestLiveFilesWithRealNodeService(t *testing.T) {
	cliPath := filepath.Join("..", "..", "services", "mio", "cli.mjs")
	if _, err := os.Stat(cliPath); err != nil {
		t.Skipf("real node service cli.mjs not present at %s: %v", cliPath, err)
	}
	if !hasNodeWSDependency() {
		t.Skip("ws dependency not found in services/mio/node_modules or NODE_PATH")
	}

	dataDir := t.TempDir()
	clientDir := t.TempDir()
	trustedRoot := t.TempDir()
	downloadDir := t.TempDir()
	uploadSrcDir := t.TempDir()

	// Seed an initial file in the trusted root.
	if err := os.WriteFile(filepath.Join(trustedRoot, "hello.txt"), []byte("初始内容\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	cfgPath := filepath.Join(t.TempDir(), "mio-config.json")
	cfgBytes, _ := json.Marshal(map[string]any{
		"workspace":    true,
		"trustedRoots": []string{trustedRoot},
	})
	if err := os.WriteFile(cfgPath, cfgBytes, 0o600); err != nil {
		t.Fatal(err)
	}

	var tokBytes [32]byte
	if _, err := rand.Read(tokBytes[:]); err != nil {
		t.Fatal(err)
	}
	token := hex.EncodeToString(tokBytes[:])

	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, "node", cliPath, dataDir, cfgPath)
	cmd.Env = append(os.Environ(), "MIO_TOKEN="+token)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatalf("start cli.mjs: %v", err)
	}
	defer func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	}()

	port := 0
	scanner := bufio.NewScanner(stdout)
	portCh := make(chan int, 1)
	go func() {
		for scanner.Scan() {
			line := scanner.Text()
			if strings.HasPrefix(line, "Mio 127.0.0.1:") {
				pStr := strings.TrimPrefix(line, "Mio 127.0.0.1:")
				if p, err := strconv.Atoi(strings.TrimSpace(pStr)); err == nil {
					portCh <- p
					return
				}
			}
		}
	}()

	select {
	case port = <-portCh:
	case <-time.After(8 * time.Second):
		t.Fatal("timed out waiting for cli.mjs port")
	}

	client, err := miosvc.New(port, token)
	if err != nil {
		t.Fatalf("miosvc.New: %v", err)
	}

	// Create a project with workspace.files.read + workspace.files.write on trustedRoot.
	var proj liveFileProject
	if err := client.Call(ctx, "project.create", "", map[string]any{
		"name":        "桌面联测项目",
		"botName":     "文件Bot",
		"roots":       []string{trustedRoot},
		"permissions": []string{"workspace.files.read", "workspace.files.write"},
	}, miosvc.NewKey(), &proj); err != nil {
		t.Fatalf("project.create: %v", err)
	}

	a := NewApp()
	lc := attachLiveClient(a, client, clientDir)
	defer lc.Close()
	lc.OpenSession(proj.ID, "main")
	lc.Refresh()
	lc.SetActivePanelTab(PaneFiles)

	st := liveFilesStateFor(a, lc)
	unsub := lc.SubscribeEvents(st.handleEvent)
	defer unsub()
	st.ensureInitialized()

	waitLiveCond(t, "real node roots and hello.txt loaded", func() bool {
		st.mu.Lock()
		defer st.mu.Unlock()
		return st.permLoaded && st.canWrite && len(st.roots) == 1 && len(st.entries) == 1 && st.entries[0].Name == "hello.txt"
	})

	// 1. Read hello.txt and compute diff.
	st.readFile("hello.txt", false)
	waitLiveCond(t, "hello.txt read", func() bool {
		st.mu.Lock()
		defer st.mu.Unlock()
		return st.selectedPath == "hello.txt" && st.baseText == "初始内容\n" && st.fileVersion != ""
	})
	st.updateCandidateText("初始内容\n新增一行\n")
	st.computeDiff()
	waitLiveCond(t, "real node diff computed", func() bool {
		st.mu.Lock()
		defer st.mu.Unlock()
		return !st.diffLoading && strings.Contains(st.diffPatch, "新增一行")
	})

	// 2. Write with confirmation.
	st.requestSaveConfirm()
	st.confirmWrite()
	waitLiveCond(t, "hello.txt saved", func() bool {
		st.mu.Lock()
		defer st.mu.Unlock()
		return st.baseText == "初始内容\n新增一行\n" && strings.Contains(st.statusMsg, "已保存 hello.txt")
	})

	// 3. Create directory docs & new file docs/note.md.
	st.createDir("docs")
	waitLiveCond(t, "docs dir created", func() bool {
		st.mu.Lock()
		defer st.mu.Unlock()
		for _, e := range st.entries {
			if e.Name == "docs" && e.Kind == "directory" {
				return true
			}
		}
		return false
	})

	st.openDir("docs")
	st.startNewFile("note.md")
	st.updateCandidateText("# 笔记\n")
	st.requestSaveConfirm()
	st.confirmWrite()
	waitLiveCond(t, "docs/note.md created", func() bool {
		st.mu.Lock()
		defer st.mu.Unlock()
		for _, e := range st.entries {
			if e.Name == "note.md" && e.Kind == "file" {
				return true
			}
		}
		return false
	})

	// 4. Chunked upload (>1 MiB) and chunked download verification.
	payload := bytes.Repeat([]byte("MioChunkData0123"), 70*1024) // 1.12 MiB
	localUp := filepath.Join(uploadSrcDir, "big.bin")
	if err := os.WriteFile(localUp, payload, 0o600); err != nil {
		t.Fatal(err)
	}
	st.prepareUpload("big.bin", localUp)
	waitLiveCond(t, "chunked upload finished", func() bool {
		st.mu.Lock()
		defer st.mu.Unlock()
		return !st.actionBusy && strings.Contains(st.statusMsg, "已上传 docs/big.bin")
	})

	localDown := filepath.Join(downloadDir, "big-out.bin")
	st.startDownload("docs/big.bin", localDown)
	waitLiveCond(t, "chunked download finished", func() bool {
		st.mu.Lock()
		defer st.mu.Unlock()
		return !st.actionBusy && st.lastDownloadSize == int64(len(payload))
	})
	gotDown, err := os.ReadFile(localDown)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(gotDown, payload) {
		t.Fatalf("downloaded bytes mismatch: got %d want %d", len(gotDown), len(payload))
	}

	// 5. Rename and remove docs/note.md.
	st.readFile("docs/note.md", false)
	waitLiveCond(t, "docs/note.md version loaded", func() bool {
		st.mu.Lock()
		defer st.mu.Unlock()
		return st.selectedPath == "docs/note.md" && st.fileVersion != ""
	})
	st.mu.Lock()
	st.actionMode = "rename"
	st.actionTarget = "docs/note.md"
	st.actionTargetVer = st.fileVersion
	st.mu.Unlock()
	st.renameSelected("note2.md")
	waitLiveCond(t, "docs/note2.md renamed", func() bool {
		st.mu.Lock()
		defer st.mu.Unlock()
		for _, e := range st.entries {
			if e.Name == "note2.md" {
				return true
			}
		}
		return false
	})

	st.readFile("docs/note2.md", false)
	waitLiveCond(t, "docs/note2.md version loaded", func() bool {
		st.mu.Lock()
		defer st.mu.Unlock()
		return st.selectedPath == "docs/note2.md" && st.fileVersion != ""
	})
	st.mu.Lock()
	st.actionMode = "confirm-remove"
	st.actionTarget = "docs/note2.md"
	st.actionTargetVer = st.fileVersion
	st.mu.Unlock()
	st.confirmRemove()
	waitLiveCond(t, "docs/note2.md removed", func() bool {
		st.mu.Lock()
		defer st.mu.Unlock()
		for _, e := range st.entries {
			if e.Name == "note2.md" {
				return false
			}
		}
		return strings.Contains(st.statusMsg, "已删除 docs/note2.md")
	})

	// 6. Revoke write permission via project.update -> switches to read-only.
	var updated liveFileProject
	if err := client.Call(ctx, "project.update", proj.ID, map[string]any{
		"revision": proj.Revision,
		"changes": map[string]any{
			"permissions": []string{"workspace.files.read"},
		},
	}, miosvc.NewKey(), &updated); err != nil {
		t.Fatalf("project.update: %v", err)
	}
	waitLiveCond(t, "permission downgraded to read-only via event", func() bool {
		st.mu.Lock()
		defer st.mu.Unlock()
		return st.canRead && !st.canWrite
	})
}
