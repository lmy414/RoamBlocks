package main

import (
	"image/png"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func openNavFixture(t *testing.T, rpc *fakeProjectsTransport, width, height float32) (*App, *liveClient, *ui.Tester, func()) {
	t.Helper()
	a := NewApp()
	lc := attachLiveClient(a, rpc, t.TempDir())
	drain := setupLiveTestPost(lc)
	tr := ui.NewTester(a.View, width, height)
	t.Cleanup(func() {
		_ = lc.Close()
		lc.SetPostMain(nil)
		tr.Close()
	})
	tr.Frame()
	// Keep the fixture free of unrelated runtime polling. The real shell calls
	// the project's service interface and shares its cache across both layouts.
	switchWaitCondDrain(t, 2*time.Second, drain, func() bool {
		return liveProjectsStateOf(a, lc).isLoaded()
	}, "project catalog")
	tr.Frame()
	return a, lc, tr, drain
}

func liveNavFixture() *fakeProjectsTransport {
	f := newFakeProjectsTransport()
	p, q, archived := "atlas", "paper", "archived"
	f.projects = []liveProject{
		{ID: p, BotName: "星图 Bot", State: "active"},
		{ID: q, BotName: "纸舟 Bot", State: "paused", Avatar: p12AvatarBot2},
		{ID: archived, BotName: "存档 Bot", State: "archived"},
	}
	f.privateSessions = append(f.privateSessions,
		liveSession{ID: "topic", Role: "topic", Title: "读书笔记"},
		liveSession{ID: "hidden-topic", Role: "topic", Title: "存档专题", Archived: true},
	)
	f.projectSessions[p] = []liveSession{
		{ID: "atlas-main", ProjectID: &p, Role: "main", Title: "星图 Bot"},
		{ID: "atlas-plan", ProjectID: &p, Role: "planner", Title: "星图统筹"},
		{ID: "atlas-listen", ProjectID: &p, Role: "listener", Title: "星图监听"},
		{ID: "atlas-exec", ProjectID: &p, Role: "executor", Title: "资料整理"},
		{ID: "atlas-review", ProjectID: &p, Role: "reviewer", Title: "星图审查"},
		{ID: "atlas-hidden", ProjectID: &p, Role: "executor", Title: "存档执行", Archived: true},
	}
	f.projectSessions[q] = []liveSession{
		{ID: "paper-main", ProjectID: &q, Role: "main", Title: "纸舟 Bot"},
	}
	f.messages[liveScopeKey(p, "atlas-plan")] = []liveMessage{
		{ID: "message-one", ProjectID: &p, SessionID: "atlas-plan", Role: "owner", Text: "请整理这周的阅读笔记。", State: "completed"},
		{ID: "message-two", ProjectID: &p, SessionID: "atlas-plan", CreatedAt: 2, Role: "assistant", Text: "先按主题归类，再列出值得重读的段落。", State: "completed"},
	}
	return f
}

func navClick(t *testing.T, tr *ui.Tester, label string) {
	t.Helper()
	if err := tr.Click(label); err != nil {
		t.Fatal(err)
	}
	tr.Frame()
}

func navRequire(t *testing.T, tr *ui.Tester, label string) ui.Rect {
	t.Helper()
	r, ok := tr.Find(label)
	if !ok {
		t.Fatalf("找不到 %q", label)
	}
	return r
}

func navAbsent(t *testing.T, tr *ui.Tester, labels ...string) {
	t.Helper()
	for _, label := range labels {
		if _, ok := tr.Find(label); ok {
			t.Errorf("不应出现 %q", label)
		}
	}
}

func navWaitCatalog(t *testing.T, a *App, lc *liveClient, tr *ui.Tester, drain func()) {
	t.Helper()
	st := liveProjectsStateOf(a, lc)
	switchWaitCondDrain(t, 2*time.Second, drain, func() bool {
		cat := readLiveNavCatalog(st)
		return len(cat.topics) == 1 && len(cat.projects) == 2 && cat.projects[0].main.id != "" && cat.projects[1].main.id != ""
	}, "both project scopes and private topic")
	tr.Frame()
}

func TestLiveNavigationWideSessionTabsAndProjectEntries(t *testing.T) {
	a, lc, tr, drain := openNavFixture(t, liveNavFixture(), 1440, 900)
	navWaitCatalog(t, a, lc, tr, drain)
	navAbsent(t, tr, "项目管理", "模拟在线", "存档 Bot", "存档专题", "存档执行", "已连接")
	if listener, plan, worker := navRequire(t, tr, "星图监听"), navRequire(t, tr, "星图统筹"), navRequire(t, tr, "资料整理"); listener.Y >= plan.Y || worker.X <= plan.X {
		t.Fatal("项目监听应在统筹上方，执行会话应再缩进")
	}
	navClick(t, tr, "收起 星图 Bot")
	navAbsent(t, tr, "星图统筹")
	navClick(t, tr, "展开 星图 Bot")
	navClick(t, tr, "读书笔记")
	switchWaitCondDrain(t, 2*time.Second, drain, func() bool { return lc.SessionID() == "topic" }, "private topic")
	tr.Frame()
	navClick(t, tr, "星图统筹")
	if lc.ProjectID() != "atlas" || lc.SessionID() != "atlas-plan" {
		t.Fatal("统筹行没有定位到项目会话")
	}
	navClick(t, tr, "纸舟 Bot")
	if lc.ProjectID() != "paper" || lc.SessionID() != "paper-main" {
		t.Fatal("Bot 行没有定位到项目主聊")
	}
	// Click the actual top strip, not the same label in the project tree.
	tabClose := navRequire(t, tr, "关闭星图统筹")
	tr.ClickAt(ui.Point{X: tabClose.X - 12, Y: tabClose.Center().Y})
	tr.Frame()
	if lc.ProjectID() != "atlas" || lc.SessionID() != "atlas-plan" {
		t.Fatalf("顶栏没有切回统筹会话，当前 %s/%s", lc.ProjectID(), lc.SessionID())
	}
	navClick(t, tr, "关闭星图统筹")
	if lc.ProjectID() != "paper" || lc.SessionID() != "paper-main" {
		t.Fatal("关闭活跃的统筹标签没有切到相邻标签")
	}
	navClick(t, tr, "星图统筹") // A closed tab did not archive the session.
	switchWaitCondDrain(t, 2*time.Second, drain, func() bool { return len(lc.Snapshot().Messages) == 2 }, "history for capture")
	tr.Frame()
	if path := os.Getenv("MIO_CAPTURE_250"); path != "" {
		lc.Refresh()
		switchWaitCondDrain(t, 2*time.Second, drain, func() bool { return lc.Snapshot().Status.ContractLoaded }, "synthetic service connection")
		tr.Frame()
		f, err := os.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, tr.Image()); err != nil {
			t.Fatal(err)
		}
	}

	old := liveProjectEntry
	t.Cleanup(func() { registerLiveProjectEntry(old) })
	var entries []string
	registerLiveProjectEntry(func(app *App, id string) {
		if app != a {
			t.Fatal("项目回调收到其他窗口")
		}
		entries = append(entries, id)
	})
	bot := navRequire(t, tr, "星图 Bot")
	tr.RightClickAt(bot.Center())
	tr.Frame()
	navClick(t, tr, "编辑项目 Bot")
	navClick(t, tr, "新建项目 Bot")
	if !slices.Equal(entries, []string{"atlas", ""}) || lc.SessionID() != "atlas-plan" {
		t.Fatalf("项目入口参数或会话不符: %q, %s", entries, lc.SessionID())
	}
}

func TestLiveNavigationSettingsWideAndNarrowPreserveScope(t *testing.T) {
	for _, width := range []float32{1440, 390} {
		name := "桌面"
		if width == 390 {
			name = "窄窗"
		}
		t.Run(name, func(t *testing.T) {
			f := liveNavFixture()
			a, lc, tr, drain := openNavFixture(t, f, width, 796)
			navWaitCatalog(t, a, lc, tr, drain)
			lc.OpenSession("atlas", "atlas-plan")
			switchWaitCondDrain(t, 2*time.Second, drain, func() bool { return len(lc.Snapshot().Messages) == 2 }, "initial conversation history")
			tr.Frame()
			if width > 768 {
				// Wait for the visible history pane's first page before counting
				// requests caused by settings navigation.
				switchWaitCondDrain(t, 2*time.Second, func() { tr.Frame(); drain() }, func() bool {
					st := liveHistoryStateFor(a)
					st.mu.Lock()
					defer st.mu.Unlock()
					return st.lastProjectID == "atlas" && !st.loading && len(st.sessions) > 0
				}, "initial history panel page")
			}
			lc.UpdateDraftText("留在原会话的草稿")
			tr.Frame()
			f.mu.Lock()
			before := slices.Clone(f.calls)
			f.mu.Unlock()
			navClick(t, tr, "设置")
			for _, dst := range []struct {
				label string
				page  int
			}{{"服务器与登录", 19}, {"版本与更新", 14}} {
				if width == 390 {
					navClick(t, tr, "打开导航菜单")
				}
				navAbsent(t, tr, "搜索", "项目管理", "站长菜单", "模拟在线")
				navClick(t, tr, dst.label)
				if a.Page() != dst.page || a.DrawerOpen() || !tr.Focused("返回工作台") {
					t.Fatalf("%s 设置页或焦点不符: page=%d drawer=%t focused=%t", dst.label, a.Page(), a.DrawerOpen(), tr.Focused("返回工作台"))
				}
			}
			navClick(t, tr, "返回工作台")
			if a.Page() != 1 || lc.SessionID() != "atlas-plan" || lc.Snapshot().DraftText != "留在原会话的草稿" {
				t.Fatal("从设置返回导致会话或草稿变更")
			}
			focus := "Mio"
			if width == 390 {
				focus = "打开导航菜单"
			}
			if !tr.Focused(focus) {
				t.Fatalf("从设置返回后焦点没有落到 %s", focus)
			}
			f.mu.Lock()
			defer f.mu.Unlock()
			for _, method := range f.calls[len(before):] {
				if method == "session.list" || method == "message.list" || method == "project.list" {
					t.Fatalf("设置翻页不应重载会话或列表：%s", method)
				}
			}
		})
	}
}

func TestLiveNavigationEmptyDrawerAndSearchEntry(t *testing.T) {
	a, lc, tr, _ := openNavFixture(t, newFakeProjectsTransport(), 390, 480)
	navClick(t, tr, "打开导航菜单")
	navRequire(t, tr, "项目 Bots")
	navAbsent(t, tr, "RoamBlocks 工程 Bot", "项目管理", "服务端会话")
	searchPage := a.routes.livePages[overlaysPage]
	a.routes.livePages[overlaysPage] = func(*App) {}
	navClick(t, tr, "搜索")
	if !a.palette.Peek() || !a.DrawerOpen() || a.Page() != 1 || lc.SessionID() != "main" {
		t.Fatal("搜索应调用命令面板，而不切换会话或关闭抽屉")
	}
	a.palette.Set(false)
	if searchPage == nil {
		delete(a.routes.livePages, overlaysPage)
	} else {
		a.routes.livePages[overlaysPage] = searchPage
	}
	tr.Frame()
	old := liveProjectEntry
	t.Cleanup(func() { registerLiveProjectEntry(old) })
	registerLiveProjectEntry(nil)
	navClick(t, tr, "新建项目 Bot")
	if a.Page() != 12 || a.DrawerOpen() || lc.SessionID() != "main" || !tr.Focused("返回工作台") {
		t.Fatal("空列表新建未进入真实设置 12 或焦点未交给设置页")
	}
}
