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
	"fmt"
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
		patch := ""
		if orig != cand {
			old, next := strings.Split(strings.TrimSuffix(orig, "\n"), "\n"), strings.Split(strings.TrimSuffix(cand, "\n"), "\n")
			patch = fmt.Sprintf("@@ -1,%d +1,%d @@\n-%s\n+%s\n", len(old), len(next), strings.Join(old, "\n-"), strings.Join(next, "\n+"))
		}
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
		if f.forceConf || f.versions[path] != exp {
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
	lc.OpenSession("proj-1", "main")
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
		return st.conflictMsg != "" && st.fileVersion == fakeVersion("remote-v2") && st.diffVersion == st.fileVersion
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
		return st.permLoaded && st.canRead && !st.canWrite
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
		return !st.canRead && st.blocked == filesPaused
	})
	tt.Frame()
	if !tt.HasText("项目已暂停") {
		t.Fatalf("expected 项目已暂停 status when project is paused")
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
	drain := setupLiveTestPost(lc)
	defer lc.Close()
	lc.OpenSession(proj.ID, "main")
	lc.Refresh()
	lc.SetActivePanelTab(PaneFiles)

	st := liveFilesStateFor(a, lc)
	unsub := lc.SubscribeEvents(st.handleEvent)
	defer unsub()
	st.ensureInitialized()
	waitState := func(desc string, cond func() bool) {
		t.Helper()
		switchWaitCondDrain(t, 4*time.Second, drain, cond, desc)
	}

	waitState("real node roots and hello.txt loaded", func() bool {
		st.mu.Lock()
		defer st.mu.Unlock()
		return st.permLoaded && st.canWrite && len(st.roots) == 1 && len(st.entries) == 1 && st.entries[0].Name == "hello.txt"
	})

	// 1. Read hello.txt and compute diff.
	st.readFile("hello.txt", false)
	waitState("hello.txt read", func() bool {
		st.mu.Lock()
		defer st.mu.Unlock()
		return st.selectedPath == "hello.txt" && st.baseText == "初始内容\n" && st.fileVersion != ""
	})
	st.updateCandidateText("初始内容\n新增一行\n")
	st.computeDiff()
	waitState("real node diff computed", func() bool {
		st.mu.Lock()
		defer st.mu.Unlock()
		return !st.diffLoading && strings.Contains(st.diffPatch, "新增一行")
	})

	// 2. Write with confirmation.
	st.requestSaveConfirm()
	st.confirmWrite()
	waitState("hello.txt saved", func() bool {
		st.mu.Lock()
		defer st.mu.Unlock()
		return st.baseText == "初始内容\n新增一行\n" && strings.Contains(st.statusMsg, "已保存 hello.txt")
	})

	waitState("save event delivered", func() bool { return !st.listLoading && lc.Snapshot().LastSeq > 0 })

	// 3. Create directory docs & new file docs/note.md.
	st.beginAction("mkdir", "", "", "", true)
	st.createDir("docs")
	waitState("docs dir created", func() bool {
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
	st.beginAction("newfile", "", "", "", true)
	st.startNewFile("note.md")
	st.updateCandidateText("# 笔记\n")
	st.requestSaveConfirm()
	st.confirmWrite()
	waitState("docs/note.md created", func() bool {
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
	payload[0] = 0 // force binary; version discovery must not use text read
	if err := os.WriteFile(localUp, payload, 0o600); err != nil {
		t.Fatal(err)
	}
	waitState("directory ready before upload", func() bool { return !st.listLoading })
	st.beginAction("upload", "", "", "", true)
	st.prepareUpload("big.bin", localUp)
	if st.actionMode != "confirm-upload" || st.actionBusy {
		t.Fatal("new upload did not wait for confirmation")
	}
	st.confirmUpload()
	waitState("chunked upload finished", func() bool {
		st.mu.Lock()
		defer st.mu.Unlock()
		return !st.actionBusy && strings.Contains(st.statusMsg, "已上传 docs/big.bin")
	})

	localDown := filepath.Join(downloadDir, "big-out.bin")
	st.beginAction("download", "docs/big.bin", "", "", false)
	st.startDownload("docs/big.bin", localDown)
	waitState("chunked download finished", func() bool {
		st.mu.Lock()
		defer st.mu.Unlock()
		return !st.actionBusy && st.statusMsg == "已下载 docs/big.bin"
	})
	gotDown, err := os.ReadFile(localDown)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(gotDown, payload) {
		t.Fatalf("downloaded bytes mismatch: got %d want %d", len(gotDown), len(payload))
	}

	// Discover the version of a binary target, then explicitly overwrite it.
	waitState("directory ready before overwrite", func() bool { return !st.listLoading })
	st.beginAction("upload", "", "", "", true)
	st.prepareUpload("big.bin", localUp)
	waitState("binary upload overwrite version", func() bool {
		return st.actionMode == "confirm-upload-overwrite" && liveFilesVersion(st.actionTargetVer)
	})
	payload[len(payload)-1] ^= 1
	if err := os.WriteFile(localUp, payload, 0o600); err != nil {
		t.Fatal(err)
	}
	st.statusMsg = ""
	st.confirmUpload()
	waitState("overwrite binary", func() bool { return st.statusMsg == "已上传 docs/big.bin" && !st.listLoading })
	// A binary rename uses the same version-bearing read, not text read.
	st.beginAction("rename", "docs/big.bin", "", "big.bin", true)
	waitState("binary rename version", func() bool { return liveFilesVersion(st.actionTargetVer) })
	st.renameSelected("archive.bin")
	waitState("binary renamed", func() bool { return st.statusMsg == "已重命名为 docs/archive.bin" && !st.listLoading })
	localDown2 := filepath.Join(downloadDir, "archive.bin")
	st.beginAction("download", "docs/archive.bin", "", "", false)
	st.startDownload("docs/archive.bin", localDown2)
	waitState("overwritten byte download", func() bool { return st.statusMsg == "已下载 docs/archive.bin" })
	if data, err := os.ReadFile(localDown2); err != nil || !bytes.Equal(data, payload) {
		t.Fatal("binary overwrite was not verified")
	}

	// 5. Rename and remove docs/note.md.
	st.readFile("docs/note.md", false)
	waitState("docs/note.md version loaded", func() bool {
		st.mu.Lock()
		defer st.mu.Unlock()
		return st.selectedPath == "docs/note.md" && st.fileVersion != ""
	})
	st.beginAction("rename", "docs/note.md", "", "note.md", true)
	waitState("rename version", func() bool { return st.actionTargetVer != "" })
	st.renameSelected("note2.md")
	waitState("docs/note2.md renamed", func() bool {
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
	waitState("docs/note2.md version loaded", func() bool {
		st.mu.Lock()
		defer st.mu.Unlock()
		return st.selectedPath == "docs/note2.md" && st.fileVersion != ""
	})
	st.beginAction("confirm-remove", "docs/note2.md", "", "", true)
	waitState("remove version", func() bool { return st.actionTargetVer != "" })
	st.confirmRemove()
	waitState("docs/note2.md removed", func() bool {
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
	waitState("permission downgraded to read-only via event", func() bool {
		st.mu.Lock()
		defer st.mu.Unlock()
		return st.permLoaded && st.canRead && !st.canWrite
	})
}

// delayFilesReply holds only the response, after the service has processed it.
// This exercises the dangerous order without goroutine sleeps or a real window.
type delayFilesReply struct {
	*fakeLiveFilesTransport
	method         string
	path           string
	ready, release chan struct{}
	once           sync.Once
}

func (f *delayFilesReply) Call(ctx context.Context, method, proj string, params any, key string, out any) error {
	err := f.fakeLiveFilesTransport.Call(ctx, method, proj, params, key, out)
	p, _ := params.(map[string]any)
	if method == f.method && p["path"] == f.path {
		f.once.Do(func() {
			close(f.ready)
			select {
			case <-f.release:
			case <-ctx.Done():
			}
		})
	}
	return err
}

func TestLiveFilesOldConfirmationAndLateWrite(t *testing.T) {
	for _, conflict := range []bool{false, true} {
		t.Run(fmt.Sprintf("conflict=%t", conflict), func(t *testing.T) {
			ft := newFakeLiveFilesTransport()
			rpc := &delayFilesReply{fakeLiveFilesTransport: ft, method: "workspace.files.write", path: "README.md", ready: make(chan struct{}), release: make(chan struct{})}
			a := NewApp()
			lc := attachLiveClient(a, rpc, t.TempDir())
			defer lc.Close()
			posts := make(chan func(), 32)
			lc.SetPostMain(func(fn func()) { posts <- fn })
			lc.OpenSession("proj-1", "main")
			lc.SetActivePanelTab(PaneFiles)
			tt := ui.NewTester(a.View, 1440, 900)
			defer tt.Close()
			st := liveFilesStateFor(a, lc)
			wait := func(desc string, pred func() bool) {
				t.Helper()
				deadline := time.After(3 * time.Second)
				for !pred() {
					select {
					case fn := <-posts:
						fn()
						tt.Frame()
					case <-deadline:
						t.Fatalf("stalled: %s", desc)
					}
				}
			}
			click := func(label string) {
				t.Helper()
				tt.Frame()
				if err := tt.Click(label); err != nil {
					t.Fatal(err)
				}
				tt.Frame()
			}
			wait("root", func() bool { return len(st.entries) == 2 })
			click("README.md")
			wait("readme", func() bool { return st.fileVersion != "" })
			click("编辑")
			click("候选文本")
			tt.Key(ui.Cmd, ui.KeyA)
			tt.Type("first")
			tt.Type(" candidate")
			if st.candidateText != "first candidate" {
				t.Fatalf("editor lost input or focus: %q", st.candidateText)
			}
			click("保存")
			if st.actionTarget != "README.md" || st.actionTargetVer != st.fileVersion || st.actionText != "first candidate" {
				t.Fatal("save did not snapshot the target, base, and candidate")
			}
			staleClick := st.action(st.actGen, st.confirmWrite)

			// Neither new editor contents nor a newer baseline can use this confirmation.
			st.editText.Set("newer candidate")
			staleClick()
			st.editText.Set(st.candidateText)
			before := st.fileVersion
			st.fileVersion = fakeVersion("later base")
			staleClick()
			st.fileVersion = before
			if st.actionBusy {
				t.Fatal("confirmation accepted an altered base or candidate")
			}

			click("src")
			wait("subdirectory", func() bool { return len(st.entries) == 1 })
			click("src/main.go")
			wait("file in another directory", func() bool { return st.fileVersion != "" })
			staleClick()
			st.confirmWrite()
			if st.actionBusy || st.actionMode != "" {
				t.Fatal("old confirm survived changing directory and file")
			}

			click("返回上级")
			wait("parent directory", func() bool { return len(st.entries) == 2 })
			click("README.md")
			wait("readme again", func() bool { return st.fileVersion != "" })
			st.updateCandidateText("committed to first file")
			click("保存")
			ft.mu.Lock()
			ft.forceConf = conflict
			ft.mu.Unlock()
			click("确认保存")
			select {
			case <-rpc.ready:
			case <-time.After(3 * time.Second):
				t.Fatal("write did not reach service")
			}
			click("src")
			wait("subdirectory before reply", func() bool { return len(st.entries) == 1 })
			click("src/main.go")
			wait("second file before reply", func() bool { return st.fileVersion != "" })
			st.updateCandidateText("second candidate")
			st.requestSaveConfirm()
			secondGen, secondVer := st.actGen, st.fileVersion
			close(rpc.release)
			select {
			case fn := <-posts:
				fn()
				tt.Frame()
			case <-time.After(3 * time.Second):
				t.Fatal("no delayed receipt")
			}
			if st.selectedPath != "src/main.go" || st.candidateText != "second candidate" ||
				st.conflictMsg != "" || st.actGen != secondGen || st.actionTargetVer != secondVer {
				t.Fatal("late write receipt touched the second file's editor or confirmation")
			}
			ft.mu.Lock()
			defer ft.mu.Unlock()
			writes := 0
			for _, call := range ft.calls {
				if call == "workspace.files.write" {
					writes++
				}
			}
			if writes != 1 || (ft.files["README.md"] == "committed to first file") == conflict ||
				strings.Contains(ft.files["src/main.go"], "second candidate") {
				t.Fatal("expected precisely one confirmed RPC for the original file")
			}
		})
	}
}

func TestLiveFilesLocatedReadRevokedWhilePending(t *testing.T) {
	ft := newFakeLiveFilesTransport()
	rpc := &delayFilesReply{fakeLiveFilesTransport: ft, method: "workspace.files.read", path: "src/main.go", ready: make(chan struct{}), release: make(chan struct{})}
	a := NewApp()
	lc := attachLiveClient(a, rpc, t.TempDir())
	drain := setupLiveTestPost(lc)
	defer lc.Close()
	lc.OpenSession("proj-1", "session-1")
	lc.SetActivePanelTab(PaneFiles)
	st := liveFilesStateFor(a, lc)
	// Simulate the #231 call before the right pane is mounted.
	st.openLocatedFile("proj-1", "no-grant", "src/main.go")
	tt := ui.NewTester(a.View, 1440, 900)
	defer tt.Close()
	switchWaitCondDrain(t, 3*time.Second, drain, func() bool {
		return st.permLoaded && !st.listLoading && strings.Contains(st.statusMsg, "未获授权")
	}, "missing root handled without reading the file")
	select {
	case <-rpc.ready:
		t.Fatal("read unapproved root")
	default:
	}
	st.openLocatedFile("proj-1", "root-1", "src/main.go")
	switchWaitCondDrain(t, 3*time.Second, drain, func() bool {
		select {
		case <-rpc.ready:
			return true
		default:
			return false
		}
	}, "authorized hit reaches service after root verification")
	ft.mu.Lock()
	ft.permissions = nil
	ft.mu.Unlock()
	st.handleEvent(json.RawMessage(`{"seq":1,"type":"project.changed","data":{"id":"proj-1","revision":2}}`))
	tt.Frame()
	if tt.HasText("main.go") {
		t.Fatal("pending recheck exposed old file list")
	}
	switchWaitCondDrain(t, 3*time.Second, drain, func() bool { return st.permLoaded && !st.canRead }, "revocation settled")
	late := make(chan func(), 1)
	lc.SetPostMain(func(fn func()) { late <- fn })
	close(rpc.release)
	select {
	case fn := <-late:
		fn()
		tt.Frame()
	case <-time.After(3 * time.Second):
		t.Fatal("late file response missing")
	}
	if st.selectedPath != "" || st.editText.Peek() != "" || len(st.entries) != 0 || tt.HasText("package main") || !tt.HasText("当前项目无权访问文件") {
		t.Fatal("delayed read restored revoked content")
	}
}

func TestLiveFilesLocalTransferDoesNotBypassRootsOrOverwrite(t *testing.T) {
	project, external := t.TempDir(), t.TempDir()
	projects := []liveFileProject{{Roots: []string{project}}}
	private := filepath.Join(project, "private.txt")
	if err := os.WriteFile(private, []byte("original"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := liveFilesImport(projects, private); err == nil {
		t.Fatal("local reader bypassed project access")
	}
	newProjectFile := filepath.Join(project, "created.txt")
	if err := liveFilesExport(projects, newProjectFile, []byte("new")); err == nil {
		t.Fatal("local export bypassed project access")
	}
	if _, err := os.Stat(newProjectFile); !os.IsNotExist(err) {
		t.Fatal("export created an unauthorized target")
	}
	alias := filepath.Join(external, "alias.txt")
	if err := os.Link(private, alias); err != nil {
		t.Fatal(err)
	}
	if _, err := liveFilesImport(projects, alias); err == nil {
		t.Fatal("accepted a hard-linked project file")
	}
	target := filepath.Join(external, "output.bin")
	if err := liveFilesExport(projects, target, []byte("original")); err != nil {
		t.Fatal(err)
	}
	if err := liveFilesExport(projects, target, []byte("replace")); err == nil {
		t.Fatal("local export overwrote a file")
	}
	if got, err := os.ReadFile(target); err != nil || string(got) != "original" {
		t.Fatal("existing export changed")
	}
	entries, err := os.ReadDir(external)
	if err != nil || len(entries) != 2 {
		t.Fatal("partial or temporary export remained")
	}
}

// Exercise the real desktop-managed service and its picker contract, with a
// deterministic picker adapter so no native system dialog touches the desktop.
func TestLiveFilesOptionalFolderRecoveryWithNode(t *testing.T) {
	if !hasNodeWSDependency() {
		t.Skip("locked ws dependency unavailable")
	}
	dataDir := t.TempDir()
	parent, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	folder := filepath.Join(parent, "示例项目目录")
	if err := os.Mkdir(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	seed := func(text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(folder, "notes.txt"), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	seed("隔离样例原文")
	var random [32]byte
	if _, err := rand.Read(random[:]); err != nil {
		t.Fatal(err)
	}
	token := hex.EncodeToString(random[:])
	ctx, cancel := context.WithTimeout(context.Background(), 35*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "node", "--input-type=module", "--eval", `
import { join } from "node:path";
import { start } from "../../services/mio/server.mjs";
import * as workspace from "../../services/mio/workspace/index.mjs";
const [data, folder] = process.argv.slice(1);
const server = await start({ file: join(data, "mio.sqlite"), token: process.env.MIO_TOKEN,
  trustedRoots: [], workspace, desktop: { pickRoot: () => folder } });
console.log(server.port);
`, dataDir, folder)
	// Use an isolated application-data location for the service fixture. The
	// test temp parent may itself live under the real profile's LocalAppData.
	cmd.Env = append(os.Environ(), "MIO_TOKEN="+token, "LOCALAPPDATA="+t.TempDir())
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cmd.Process.Kill(); _ = cmd.Wait() }()
	portCh := make(chan int, 1)
	go func() {
		defer close(portCh)
		scanner := bufio.NewScanner(stdout)
		if scanner.Scan() {
			port, _ := strconv.Atoi(strings.TrimSpace(scanner.Text()))
			portCh <- port
		}
	}()
	var port int
	select {
	case port = <-portCh:
	case <-ctx.Done():
		t.Fatal("isolated desktop service did not start")
	}
	rpc, err := miosvc.New(port, token)
	if err != nil {
		t.Fatalf("isolated service unavailable: %v", err)
	}
	a := NewApp()
	lc := attachLiveClient(a, rpc, t.TempDir())
	tr, closeUI := newLiveProjectsTester(a, lc, 1440, 900)
	defer closeUI()
	lc.Refresh()
	waitCond(t, tr, liveProjectsWait, func() bool { return lc.Snapshot().Status.Connected }, "local connection")
	clickToolTab(t, tr, "文件")
	waitUntilText(t, tr, "还没有项目", liveProjectsWait)
	liveProjectsClick(t, tr, "打开 Bot 与项目")
	liveProjectsClick(t, tr, "新建 Bot")
	liveProjectsType(t, tr, "Bot 名称", "文件样例 Bot")
	liveProjectsType(t, tr, "项目名称", "文件样例项目")
	liveProjectsClick(t, tr, "创建 Bot")
	liveProjectsClick(t, tr, "项目主聊")
	waitCond(t, tr, liveProjectsWait, func() bool { return a.Page() == 1 && lc.ProjectID() != "" }, "new project chat")
	projectID := lc.ProjectID()
	clickToolTab(t, tr, "文件")
	waitUntilText(t, tr, "尚未选择项目目录", liveProjectsWait)
	for _, forbidden := range []string{"+文件", "+目录", "上传", "workspace.files", "服务配置", "HTTP"} {
		if tr.HasText(forbidden) {
			t.Fatalf("folder-less project exposed %q", forbidden)
		}
	}
	if shot := os.Getenv("MIO_CAPTURE_227_EMPTY"); shot != "" {
		f, err := os.Create(shot)
		if err != nil {
			t.Fatal(err)
		}
		encodeErr := png.Encode(f, tr.Image())
		closeErr := f.Close()
		if err := errors.Join(encodeErr, closeErr); err != nil {
			t.Fatal(err)
		}
	}

	liveProjectsClick(t, tr, "编辑项目目录")
	liveProjectsClick(t, tr, "选择目录")
	waitUntilText(t, tr, "示例项目目录", liveProjectsWait)
	liveProjectsClick(t, tr, "保存")
	waitUntilText(t, tr, "项目 Bots", liveProjectsWait)
	a.Back()
	waitUntilText(t, tr, "notes.txt", liveProjectsWait)
	liveProjectsClick(t, tr, "notes.txt")
	waitUntilText(t, tr, "隔离样例原文", liveProjectsWait)
	waitUntilText(t, tr, "可读写", liveProjectsWait)

	// Desktop acquires the write grant only after the picker receipt was saved.
	liveProjectsClick(t, tr, "编辑")
	liveProjectsType(t, tr, "候选文本", "隔离样例改文")
	liveProjectsClick(t, tr, "保存")
	liveProjectsClick(t, tr, "确认保存")
	waitUntilText(t, tr, "已保存 notes.txt", liveProjectsWait)

	var proj liveFileProject
	if err := rpc.Call(ctx, "project.get", projectID, struct{}{}, "", &proj); err != nil {
		t.Fatal(err)
	}
	if err := rpc.Call(ctx, "project.state", projectID, map[string]any{"revision": proj.Revision, "state": "paused"}, miosvc.NewKey(), &proj); err != nil {
		t.Fatal(err)
	}
	waitUntilText(t, tr, "项目已暂停", liveProjectsWait)
	if tr.HasText("notes.txt") || tr.HasText("编辑项目目录") {
		t.Fatal("paused scope exposed the previous content or folder setup instead of resume")
	}
	liveProjectsClick(t, tr, "打开 Bot 与项目")
	liveProjectsClick(t, tr, "恢复项目")
	waitUntilText(t, tr, "暂停项目", liveProjectsWait)
	a.Back()
	waitUntilText(t, tr, "notes.txt", liveProjectsWait)

	// Replacing the selected directory invalidates its authorization; the UI
	// reuses the normal picker to renew the actual identity of the folder.
	if err := os.Rename(folder, filepath.Join(parent, "旧样例目录")); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	seed("重新选中目录的样例")
	liveProjectsClick(t, tr, "刷新")
	waitUntilText(t, tr, "项目目录已不可用", liveProjectsWait)
	if tr.HasText("notes.txt") || tr.HasText("上传") {
		t.Fatal("unavailable directory retained file controls")
	}
	liveProjectsClick(t, tr, "编辑项目目录")
	liveProjectsClick(t, tr, "更换目录")
	waitCond(t, tr, liveProjectsWait, func() bool {
		st := liveProjectsStateOf(a, lc)
		st.mu.Lock()
		defer st.mu.Unlock()
		return st.form != nil && st.form.rootEdit
	}, "new picker receipt")
	liveProjectsClick(t, tr, "保存")
	waitUntilText(t, tr, "项目 Bots", liveProjectsWait)
	a.Back()
	liveProjectsClick(t, tr, "notes.txt")
	waitUntilText(t, tr, "重新选中目录的样例", liveProjectsWait)
}

func TestLiveFilesChooseProjectAndNoAccess(t *testing.T) {
	ft := newFakeLiveFilesTransport()
	ft.permissions = nil
	a := NewApp()
	lc := attachLiveClient(a, ft, t.TempDir())
	tr, closeUI := newLiveProjectsTester(a, lc, 1440, 900)
	defer closeUI()
	clickToolTab(t, tr, "文件")
	waitUntilText(t, tr, "请选择项目", liveProjectsWait)
	if tr.HasText("README.md") || tr.HasText("上传") {
		t.Fatal("unselected project exposed file actions")
	}
	liveProjectsClick(t, tr, "项目 · RoamBlocks")
	waitUntilText(t, tr, "当前项目无权访问文件", liveProjectsWait)
	waitUntilText(t, tr, "请切换到有文件访问权限的项目。", liveProjectsWait)
	if tr.HasText("README.md") || tr.HasText("编辑项目目录") {
		t.Fatal("missing read permission offered a misleading folder fix")
	}
	ft.mu.Lock()
	defer ft.mu.Unlock()
	for _, method := range ft.calls {
		if strings.HasPrefix(method, "workspace.") {
			t.Fatalf("unauthorized project issued %s", method)
		}
	}
}
