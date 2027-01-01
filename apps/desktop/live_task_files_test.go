package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/lmy414/RoamBlocks/apps/desktop/internal/miosvc"
)

func waitTask255(t *testing.T, label string, pump func(), done func() bool) {
	t.Helper()
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(8 * time.Millisecond) {
		pump()
		if done() {
			return
		}
	}
	t.Fatalf("没有完成：%s", label)
}

func TestTaskFilePathRules255(t *testing.T) {
	for _, p := range []string{"README.md", "稿件/第一版.txt", "src/two words.ts"} {
		if !liveTaskValidPath(p, true) {
			t.Errorf("未接受 %q", p)
		}
	}
	for _, p := range []string{"", "../note.md", "/note.md", "./note.md", `src\note.md`, "letter:/note.md", "src//note.md", "src/.note.md", "src/note.md ", "src/secrets.json", "build/readme.md", "src/NUL.md", "src/image.png", strings.Repeat("稿", 1024) + ".md"} {
		if liveTaskValidPath(p, true) {
			t.Errorf("不应接受 %q", p)
		}
	}
}

type task255Delayed struct {
	*fakeTaskTransport
	started chan string
	release chan struct{}
}

func (f *task255Delayed) Call(ctx context.Context, method, project string, params any, key string, out any) error {
	if method == "task.assign" {
		f.started <- key
		select {
		case <-f.release:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return f.fakeTaskTransport.Call(ctx, method, project, params, key, out)
}

func TestTask255DelayedDuplicateAndRestartProtection(t *testing.T) {
	a := NewApp()
	fake := &task255Delayed{fakeTaskTransport: newFakeTaskTransport(), started: make(chan string, 4), release: make(chan struct{}, 4)}
	lc := attachLiveClient(a, fake, t.TempDir())
	defer lc.Close()
	uiQueue := make(chan func(), 256)
	lc.SetPostMain(func(fn func()) { uiQueue <- fn })
	pump := func() {
		for {
			select {
			case fn := <-uiQueue:
				fn()
			default:
				return
			}
		}
	}
	st := liveTasksFor(a)
	wait := func(label string, done func() bool) { t.Helper(); waitTask255(t, label, pump, done) }
	wait("读取项目", func() bool { return len(st.Snapshot().Projects) > 0 })
	f := liveTaskAssignFormFor(a, "proj-alpha")
	f.title.Set("待提交标题")
	f.text.Set("委托内容")
	f.criteria.Set("验收条件")
	if got := st.desktopRestartBlock(); got == "" {
		t.Fatal("交办草稿未拦截重启")
	}
	fake.failNext = errors.New("模拟响应丢失")
	st.AssignTask("proj-alpha", f.title.Peek(), f.text.Peek(), f.criteria.Peek(), false)
	var key string
	wait("首次提交", func() bool {
		select {
		case key = <-fake.started:
			return true
		default:
			return false
		}
	})
	st.AssignTask("proj-alpha", "另一次提交", "内容", "条件", false)
	st.RetryPendingOp()
	if got := st.desktopRestartBlock(); got == "" {
		t.Fatal("在途操作未拦截重启")
	}
	fake.release <- struct{}{}
	wait("结果待确认", func() bool { s := st.Snapshot(); return !s.OpInFlight && s.PendingOp != nil })
	st.AssignTask("proj-alpha", "尝试创建新任务", "内容", "条件", false)
	st.RetryPendingOp()
	var second string
	wait("按原请求重试", func() bool {
		select {
		case second = <-fake.started:
			return true
		default:
			return false
		}
	})
	if second != key || key == "" {
		t.Fatal("重试没有沿用原请求")
	}
	st.SetAssignProjectID("proj-beta")
	other := liveTaskAssignFormFor(a, "proj-beta")
	other.title.Set("另一项目草稿")
	fake.release <- struct{}{}
	wait("收到原任务确认", func() bool { return !st.Snapshot().OpInFlight && st.Snapshot().PendingOp == nil })
	if s := st.Snapshot(); s.DetailMode != "assign" || s.AssignProjectID != "proj-beta" || s.ActiveTask != nil {
		t.Fatal("迟到的确认抢占了新表单")
	}
	if f.dirty() || other.title.Peek() != "另一项目草稿" || st.desktopRestartBlock() == "" {
		t.Fatal("确认清理了错误的草稿")
	}
	other.reset()
	if st.desktopRestartBlock() != "" {
		t.Fatal("已清理表单还在阻止重启")
	}
	select {
	case <-fake.started:
		t.Fatal("重复提交了任务")
	default:
	}
}

func startTask255Service(t *testing.T) (*miosvc.Client, string) {
	t.Helper()
	base := t.TempDir()
	repo, data := filepath.Join(base, "repo"), filepath.Join(base, "data")
	if err := os.MkdirAll(filepath.Join(repo, "docs"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(data, 0o700); err != nil {
		t.Fatal(err)
	}
	for name, content := range map[string]string{"docs/稿件.md": "原稿", "docs/保持.md": "不改动", "docs/无效.md": "\x00", "封面.png": "不是文本后缀", "credentials.md": "合成保护项"} {
		if err := os.WriteFile(filepath.Join(repo, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	token := strings.ReplaceAll(miosvc.NewKey()+miosvc.NewKey(), "-", "")
	// stdin keeps this isolated service alive until the test closes the pipe.
	cmd := exec.CommandContext(ctx, "node", "--input-type=module", "--eval", `
import assert from "node:assert/strict";
import { realpathSync, mkdirSync, copyFileSync } from "node:fs";
import { join } from "node:path";
import { start } from "../../services/mio/server.mjs";
import * as workspace from "../../services/mio/workspace/index.mjs";
import { projectFile } from "../../plugins/roamblocks-bridge/files.ts";
const root = realpathSync.native(process.env.MIO_TEST_REPO);
const data = process.env.MIO_TEST_DATA;
const draft = "docs/稿件.md";
let execution, firstReviewer;
const runtime = {
  status: () => ({available:true}), models: () => [], close() {},
  async run(job, ctx) {
    assert.deepEqual(job.grant.paths, [draft]);
    const nativeSessionId = "native-" + job.sessionId;
    const changed = new Set();
    if (job.kind === "execute") {
      execution ??= job.sessionId;
      assert.equal(job.sessionId, execution);
      assert.equal(job.grant.write, true);
      const folder = join(data, "round-" + job.round);
      mkdirSync(join(folder, "docs"), {recursive:true});
      copyFileSync(join(root, draft), join(folder, draft));
      copyFileSync(join(root, "docs/保持.md"), join(folder, "docs/保持.md"));
      const checkout = realpathSync.native(folder);
      const change = path => ({op:"replace", path, before:"原稿", after:"已改"});
      assert.throws(() => projectFile(checkout, job.grant.paths, job.grant.write, change("docs/保持.md"), changed));
      projectFile(checkout, job.grant.paths, job.grant.write, change(draft), changed);
      assert.deepEqual([...changed], [draft]);
      ctx.emit({type:"bound", nativeSessionId, tree:"isolated", branch:"draft"});
      return {text:"已修订稿件", evidence:"核对了修改范围", head: String(job.round).repeat(40)};
    }
    assert.equal(job.kind, "review");
    assert.equal(job.grant.write, false);
    assert.notEqual(job.sessionId, execution);
    if (job.round === 1) firstReviewer = job.sessionId;
    else assert.notEqual(job.sessionId, firstReviewer);
    ctx.emit({type:"bound", nativeSessionId});
    return {text:job.round === 1 ? "请补例子" : "复审通过", verdict:job.round === 1 ? "revise":"pass", head:job.head};
  },
};
const svc = await start({file:join(data,"ledger.sqlite"), token:process.env.MIO_TOKEN, desktop:{pickRoot:() => root}, workspace, runtime});
console.log(svc.port);
process.stdin.resume();
process.stdin.once("end", () => svc.close());
`)
	cmd.Env = append(os.Environ(), "MIO_TOKEN="+token, "MIO_TEST_REPO="+repo, "MIO_TEST_DATA="+data, "LOCALAPPDATA="+data, "APPDATA="+data)
	hideTask255Process(cmd)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = stdin.Close(); cancel(); _ = cmd.Wait() })
	portCh := make(chan string, 1)
	go func() {
		sc := bufio.NewScanner(stdout)
		if sc.Scan() {
			portCh <- sc.Text()
		} else {
			portCh <- ""
		}
	}()
	var port int
	select {
	case line := <-portCh:
		port, err = strconv.Atoi(line)
		if err != nil {
			t.Fatal("隔离服务未返回端口")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("隔离服务启动超时")
	}
	client, err := miosvc.New(port, token)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })
	return client, repo
}

func TestTask255RealServiceFileSelectionAndReview(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("需要 Node")
	}
	// Repository gates provide Node and the service's local runtime dependencies.
	cmd := exec.Command("node", "-e", "require.resolve('ws', { paths: ['../../services/mio'] })")
	hideTask255Process(cmd)
	if cmd.Run() != nil {
		t.Skip("需要本机 Mio 的 ws 依赖")
	}
	client, repo := startTask255Service(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	var root struct {
		Path string `json:"path"`
	}
	if err := client.Call(ctx, "project.pickRoot", "", nil, "", &root); err != nil {
		t.Fatal(err)
	}
	var project liveTaskProject
	if err := client.Call(ctx, "project.create", "", map[string]any{"name": "稿件项目", "botName": "稿件 Bot", "roots": []string{root.Path}}, miosvc.NewKey(), &project); err != nil {
		t.Fatal(err)
	}
	a := NewApp()
	lc := attachLiveClient(a, client, t.TempDir())
	defer lc.Close()
	queue := make(chan func(), 512)
	lc.SetPostMain(func(fn func()) { queue <- fn })
	lc.Refresh()
	st := liveTasksFor(a)
	a.GoTo(11)
	tt := ui.NewTester(a.View, 390, 480)
	defer tt.Close()
	pump := func() {
		for {
			select {
			case fn := <-queue:
				fn()
			default:
				tt.Frame()
				return
			}
		}
	}
	wait := func(label string, done func() bool) { t.Helper(); waitTask255(t, label, pump, done) }
	click := func(label string) {
		t.Helper()
		for i := 0; i < 8; i++ {
			if err := tt.Click(label); err == nil {
				return
			}
			tt.Scroll(ui.Point{X: 225, Y: 330}, 0, 170)
			tt.Frame()
		}
		t.Fatalf("窄窗口未找到可点击的 %q：%q", label, tt.Texts())
	}
	wait("项目可交办", func() bool { return tt.HasExactText("稿件项目") })
	click("稿件项目")
	f := liveTaskAssignFormFor(a, project.ID)
	f.title.Set("修订稿件")
	f.text.Set("补清楚正文开头")
	f.criteria.Set("保留其他文件")
	pump()
	if f.write.Peek() || len(f.files.Peek().selected) != 0 {
		t.Fatal("给新交办默认授予了写入")
	}
	click("选择写入文件")
	wait("成功请求 workspace.roots 和 workspace.files.list", func() bool { return tt.HasExactText("docs /") })
	if tt.HasExactText("封面.png") || tt.HasExactText("credentials.md") {
		t.Fatal("显示了不可授权文件")
	}
	click("docs /")
	wait("进入子目录", func() bool { return tt.HasExactText("稿件.md") })
	click("无效.md")
	wait("二进制内容被拒绝", func() bool { return f.files.Peek().errorText != "" && !f.files.Peek().busy })
	if len(f.files.Peek().selected) != 0 {
		t.Fatal("加入了不可授权文件")
	}
	click("稿件.md")
	wait("通过 workspace.files.read 校验文本", func() bool { return slices.Equal(f.files.Peek().selected, []string{"docs/稿件.md"}) })
	if st.desktopRestartBlock() == "" {
		t.Fatal("未提交的授权没有拦截更新")
	}
	// Changed/deleted files must also fail against the authoritative gateway,
	// even if the user managed to select them while they still existed.
	request := map[string]any{"title": "检查", "text": "只用合成文件", "criteria": "不落单", "originId": "main", "write": true, "paths": []string{"docs/不存在.md"}}
	if err := client.Call(ctx, "task.assign", project.ID, request, miosvc.NewKey(), nil); miosvc.Code(err) != "FORBIDDEN" {
		t.Fatalf("期望目录检查拒绝，得到 %v", err)
	}
	click("确认交办")
	await := func(state string, round int) liveTask {
		t.Helper()
		var result liveTask
		wait(state, func() bool {
			s := st.Snapshot()
			if s.Error != "" || (s.ActiveTask != nil && liveTaskValue(s.ActiveTask.Reason) != "") {
				t.Fatalf("任务停在 %q：%s / %s", state, s.Error, func() string {
					if s.ActiveTask == nil {
						return ""
					}
					return liveTaskValue(s.ActiveTask.Reason)
				}())
			}
			if s.ActiveTask == nil || s.OpInFlight || s.LoadingDetail || s.ActiveTask.State != state || s.ActiveTask.Round != round {
				return false
			}
			result = *s.ActiveTask
			return true
		})
		return result
	}
	first := await("reviewReady", 1)
	if !slices.Equal(first.Paths, []string{"docs/稿件.md"}) {
		t.Fatalf("服务保存的写入范围不符：%v", first.Paths)
	}
	tt.Scroll(ui.Point{X: 225, Y: 330}, 0, -2000)
	click("提交审查")
	rework := await("rework", 1)
	liveTaskActionNoteSig(a, rework).Set("补一个使用例子")
	pump()
	click("退回原会话返工")
	second := await("reviewReady", 2)
	if first.SessionID != second.SessionID || liveTaskActionNoteSig(a, rework).Peek() != "" {
		t.Fatal("原执行会话或已提交备注未按预期保留")
	}
	tt.Scroll(ui.Point{X: 225, Y: 330}, 0, -2000)
	click("提交复审")
	final := await("acceptance", 2)
	if liveTaskValue(final.Verdict) != "pass" || final.SessionID != first.SessionID {
		t.Fatal("未进入复审通过")
	}
	if st.desktopRestartBlock() != "" {
		t.Fatal("已提交的任务表单还在阻止重启")
	}
	var items struct {
		Items []liveTask `json:"items"`
	}
	if err := client.Call(ctx, "task.list", project.ID, nil, "", &items); err != nil || len(items.Items) != 1 {
		t.Fatalf("任务账本应恰有一笔：%v", err)
	}
	for name, want := range map[string]string{"稿件.md": "原稿", "保持.md": "不改动"} {
		data, err := os.ReadFile(filepath.Join(repo, "docs", name))
		if err != nil || string(data) != want {
			t.Fatalf("项目原目录文件变化：%s", name)
		}
	}
}

func TestTask255ReadOnlyDoesNotSendPaths(t *testing.T) {
	a := NewApp()
	fake := &task255Delayed{fakeTaskTransport: newFakeTaskTransport(), started: make(chan string, 1), release: make(chan struct{}, 1)}
	lc := attachLiveClient(a, fake, t.TempDir())
	defer lc.Close()
	st := liveTasksFor(a)
	waitTask255(t, "读取项目", func() {}, func() bool { return len(st.Snapshot().Projects) > 0 })
	st.AssignTask("proj-alpha", "交办", "内容", "条件", false, "sample.md")
	waitTask255(t, "读取待提交请求", func() {}, func() bool { return st.Snapshot().PendingOp != nil })
	b, err := json.Marshal(st.Snapshot().PendingOp.Params)
	if err != nil || strings.Contains(string(b), `"paths"`) || !strings.Contains(string(b), `"write":false`) {
		t.Fatalf("只读请求不符合服务契约：%s", b)
	}
	fake.release <- struct{}{}
}
