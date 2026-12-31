package main

// #149 窄窗口统一工作台回归：同一 App / Demo 状态下核对 390×480、
// 312×384 与桌面宽度的抽屉、底部导航、菜单、焦点隔离、Esc 和临界宽度；
// 核对设置节点表单与监听操作组、主聊交办与任务操作、预算提醒、输入器
// 561 边界以及第 18 页共享会话/草稿/任务在缩放后的保持。
// 全部使用 ui.NewTester 的真实可见矩形与指针命中，不使用 UIA Invoke。

import (
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func nfNew(t *testing.T, page int, w, h float32) (*App, *ui.Tester) {
	t.Helper()
	a := NewApp()
	a.startAt(page)
	tt := ui.NewTesterWith(a.View, w, h, ui.TesterOptions{Now: time.Date(2026, 12, 31, 19, 31, 0, 0, time.Local)})
	t.Cleanup(tt.Close)
	tt.Frame()
	tt.Frame()
	return a, tt
}

func nfInside(t *testing.T, what string, r ui.Rect, w, h float32) {
	t.Helper()
	if r.W <= 0 || r.H <= 0 {
		t.Errorf("%s 无实际尺寸：%+v", what, r)
		return
	}
	if r.X < -0.6 || r.Y < -0.6 || r.X+r.W > w+0.6 || r.Y+r.H > h+0.6 {
		t.Errorf("%s 超出客户区 %gx%g：%+v", what, w, h, r)
	}
}

func nfByRole(t *testing.T, tt *ui.Tester, role ui.AccessRole, name string, w, h float32) ui.AccessInfo {
	t.Helper()
	info, ok := tt.AccessByRole(role, name)
	if !ok {
		t.Fatalf("找不到控件 %v %q；当前文字 %q", role, name, tt.Texts())
	}
	nfInside(t, name, info.Bounds, w, h)
	return info
}

func nfClickRole(t *testing.T, tt *ui.Tester, role ui.AccessRole, name string, w, h float32) ui.AccessInfo {
	t.Helper()
	info := nfByRole(t, tt, role, name, w, h)
	tt.ClickAt(info.Bounds.Center())
	tt.Frame()
	tt.Frame()
	return info
}

func nfClick(t *testing.T, tt *ui.Tester, name string, w, h float32) {
	t.Helper()
	info, ok := tt.AccessNamed(name)
	if !ok {
		t.Fatalf("找不到控件 %q；当前文字 %q", name, tt.Texts())
	}
	nfInside(t, name, info.Bounds, w, h)
	if err := tt.Click(name); err != nil {
		t.Fatalf("真实点击 %q 失败：%v", name, err)
	}
	tt.Frame()
	tt.Frame()
}

func nfScrollClick(t *testing.T, tt *ui.Tester, name string, center ui.Point, w, h float32) ui.AccessInfo {
	t.Helper()
	for i := 0; i < 50; i++ {
		if info, ok := tt.AccessNamed(name); ok && info.Bounds.W > 0 && info.Bounds.H > 0 {
			nfInside(t, name, info.Bounds, w, h)
			if err := tt.Click(name); err == nil {
				tt.Frame()
				tt.Frame()
				return info
			}
		}
		tt.Scroll(center, 0, 96)
		tt.Frame()
	}
	t.Fatalf("滚动后仍无法点击 %q；当前文字 %q", name, tt.Texts())
	return ui.AccessInfo{}
}

func nfScrollUntil(t *testing.T, tt *ui.Tester, name string, center ui.Point, w, h float32) ui.AccessInfo {
	t.Helper()
	for i := 0; i < 50; i++ {
		if info, ok := tt.AccessNamed(name); ok && info.Bounds.W > 0 && info.Bounds.H > 0 {
			nfInside(t, name, info.Bounds, w, h)
			return info
		}
		tt.Scroll(center, 0, 96)
		tt.Frame()
	}
	t.Fatalf("滚动后仍找不到可见控件 %q；当前文字 %q", name, tt.Texts())
	return ui.AccessInfo{}
}

func nfCheckClean(t *testing.T, tt *ui.Tester) {
	t.Helper()
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("有信号在绑定之外被读取：%v", u)
	}
	if ow := tt.OwnedWrites(); len(ow) > 0 {
		t.Errorf("在绑定范围内写信号：%v", ow)
	}
	if st := tt.StaticEffects(); len(st) > 0 {
		t.Errorf("有静态效果未读取信号：%v", st)
	}
	if sw := tt.StoreWrites(); len(sw) > 0 {
		t.Errorf("在 setter 之外写 store：%v", sw)
	}
}

func nfFocusedInfo(tt *ui.Tester) (ui.AccessInfo, bool) {
	for _, info := range tt.AccessAll() {
		if info.Focused {
			return info, true
		}
	}
	return ui.AccessInfo{}, false
}

func nfRectOverlap(a, b ui.Rect) bool {
	return a.X < b.X+b.W-0.5 && b.X < a.X+a.W-0.5 && a.Y < b.Y+b.H-0.5 && b.Y < a.Y+a.H-0.5
}

// TestNarrowDrawerBottomNavMenuFocusEsc 核对 390×480 抽屉、底部导航、菜单、
// 焦点隔离与 Esc，并保留抽屉「搜索」入口。
func TestNarrowDrawerBottomNavMenuFocusEsc(t *testing.T) {
	const w, h = 390, 480
	a, tt := nfNew(t, 1, w, h)
	menu := nfByRole(t, tt, ui.RoleButton, "打开导航菜单", w, h)
	if menu.Bounds.W < 44 || menu.Bounds.H < 44 {
		t.Errorf("窄窗菜单按钮尺寸不足 44：%+v", menu.Bounds)
	}
	tt.ClickAt(menu.Bounds.Center())
	tt.Frame()
	tt.Frame()
	if !a.DrawerOpen() {
		t.Fatal("点击菜单按钮未打开抽屉")
	}
	closeBtn := nfByRole(t, tt, ui.RoleButton, "关闭菜单", w, h)
	if closeBtn.Bounds.W < 44 || closeBtn.Bounds.H < 44 {
		t.Errorf("抽屉关闭按钮尺寸不足：%+v", closeBtn.Bounds)
	}
	search := nfByRole(t, tt, ui.RoleButton, "搜索", w, h)
	if search.Bounds.H < 44 {
		t.Errorf("抽屉搜索入口高度不足 44：%+v", search.Bounds)
	}
	drawerW := float32(w) * 0.84
	drawerRow := nfByRole(t, tt, ui.RoleButton, "RoamBlocks 工程 Bot", w, h)
	if drawerRow.Bounds.W > drawerW-24+0.8 || drawerRow.Bounds.W < drawerW-24-0.8 {
		t.Errorf("390 宽抽屉内行宽 = %g，期望 %g（抽屉 %g）", drawerRow.Bounds.W, drawerW-24, drawerW)
	}
	for i := 0; i < 16; i++ {
		focused, ok := nfFocusedInfo(tt)
		if !ok {
			t.Fatalf("Tab 第 %d 次后没有焦点", i)
		}
		if focused.Name == "消息" || focused.Name == "发送" || focused.Name == "添加附件" {
			t.Fatalf("抽屉打开时焦点逃到背景控件 %q：%+v", focused.Name, focused.Bounds)
		}
		if focused.Bounds.X < -0.5 || focused.Bounds.X > drawerW+0.5 {
			t.Errorf("抽屉内焦点超出抽屉宽度：%q %+v", focused.Name, focused.Bounds)
		}
		tt.Key(0, ui.KeyTab)
		tt.Frame()
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	tt.Frame()
	if a.DrawerOpen() {
		t.Fatal("Esc 未关闭抽屉")
	}
	if !tt.Focused("打开导航菜单") {
		f, _ := nfFocusedInfo(tt)
		t.Errorf("Esc 关闭抽屉后焦点未回到菜单按钮，当前焦点 %+v", f)
	}
	nfClickRole(t, tt, ui.RoleButton, "打开导航菜单", w, h)
	tt.ClickAt(ui.Point{X: 360, Y: 240})
	tt.Frame()
	tt.Frame()
	if a.DrawerOpen() {
		t.Fatal("点遮罩未关闭抽屉")
	}
	nfClickRole(t, tt, ui.RoleButton, "打开导航菜单", w, h)
	nfClickRole(t, tt, ui.RoleButton, "搜索", w, h)
	if !tt.HasText("命令面板") || !a.DrawerOpen() {
		t.Fatalf("抽屉搜索未原位打开命令面板或关闭了抽屉：%q", tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if !a.DrawerOpen() || !tt.Focused("搜索") {
		t.Error("Esc 取消面板后应保留抽屉并还焦到搜索")
	}
	nfClickRole(t, tt, ui.RoleButton, "关闭菜单", w, h)
	if a.DrawerOpen() {
		t.Fatal("关闭菜单未关闭抽屉")
	}
	tabs := []struct {
		label string
		page  int
	}{
		{"看板", 4}, {"定时", 6}, {"记忆", 13}, {"设置", 7},
	}
	for _, tab := range tabs {
		btn := nfByRole(t, tt, ui.RoleButton, tab.label, w, h)
		if btn.Bounds.H < 44 || btn.Bounds.W < 60 || btn.Bounds.Y+btn.Bounds.H > h+0.6 {
			t.Errorf("底部导航 %s 尺寸异常：%+v", tab.label, btn.Bounds)
		}
		nfClickRole(t, tt, ui.RoleButton, tab.label, w, h)
		if a.Page() != tab.page {
			t.Errorf("底部导航 %s 打开页面 %d，期望 %d", tab.label, a.Page(), tab.page)
		}
	}
	nfClickRole(t, tt, ui.RoleButton, "对话", w, h)
	if a.Page() != 1 || a.CurrentSessionID() != SessionMioMain {
		t.Errorf("底部导航对话回到 page=%d session=%q", a.Page(), a.CurrentSessionID())
	}
	nfClickRole(t, tt, ui.RoleButton, "打开导航菜单", w, h)
	nfScrollClick(t, tt, "独立审查 · #14", ui.Point{X: 160, Y: 260}, w, h)
	if a.Page() != 3 || a.CurrentSessionID() != SessionReview || a.DrawerOpen() {
		t.Errorf("抽屉会话行打开 page=%d session=%q drawer=%v", a.Page(), a.CurrentSessionID(), a.DrawerOpen())
	}
	nfCheckClean(t, tt)
}

// TestNarrowCriticalWidthThresholds 核对 390/768/769/955/956/1195/1196
// 临界值的布局分支与同一状态保持。
func TestNarrowCriticalWidthThresholds(t *testing.T) {
	if g := shellGeomAt(768, false, true, shellUnfoldKey{}); !g.narrow {
		t.Error("768 应走窄窗单列布局")
	}
	if g := shellGeomAt(769, false, true, shellUnfoldKey{}); g.narrow {
		t.Error("769 应切回桌面外壳")
	}
	g955 := shellGeomAt(955, false, true, shellUnfoldKey{})
	g956 := shellGeomAt(956, false, true, shellUnfoldKey{})
	if !g955.autoFold || !g955.paneOverlay {
		t.Errorf("955 应自动折叠侧栏并让右栏浮层：%+v", g955)
	}
	if !g956.autoFold || g956.paneOverlay {
		t.Errorf("956 应自动折叠侧栏但右栏不再浮层：%+v", g956)
	}
	if g := shellGeomAt(1195, false, true, shellUnfoldKey{}); !g.autoFold {
		t.Errorf("1195 应自动折叠侧栏：%+v", g)
	}
	if g := shellGeomAt(1196, false, true, shellUnfoldKey{}); g.autoFold {
		t.Errorf("1196 不应自动折叠侧栏：%+v", g)
	}

	const draft = "宽度边界草稿"
	a := NewApp()
	a.startAt(1)
	tt := ui.NewTesterWith(a.View, 390, 900, ui.TesterOptions{Now: time.Date(2026, 12, 31, 19, 31, 0, 0, time.Local)})
	defer tt.Close()
	tt.Frame()
	if err := tt.Focus("消息"); err != nil {
		t.Fatal(err)
	}
	tt.Type(draft)
	if !workspaceSelectTool(a, PaneHistory) {
		t.Fatal("切换右栏工具失败")
	}
	tt.Frame()
	for _, width := range []float32{390, 768, 769, 955, 956, 1195, 1196, 1440, 390} {
		tt.Resize(width, 900)
		tt.Frame()
		tt.Frame()
		if a.CurrentSessionID() != SessionMioMain {
			t.Errorf("宽度 %g 后当前会话 = %q", width, a.CurrentSessionID())
		}
		if a.Demo().Draft(SessionMioMain) != draft {
			t.Errorf("宽度 %g 后草稿 = %q", width, a.Demo().Draft(SessionMioMain))
		}
		if got := a.Demo().Session(SessionMioMain).PaneTab; got != PaneHistory {
			t.Errorf("宽度 %g 后工具 = %q，期望 %q", width, got, PaneHistory)
		}
		if !tt.HasText(draft) {
			t.Errorf("宽度 %g 后界面丢失草稿", width)
		}
		if width <= shellNarrowMax {
			nfByRole(t, tt, ui.RoleButton, "打开导航菜单", width, 900)
			if _, ok := tt.AccessByRole(ui.RoleButton, "收起侧栏"); ok {
				t.Errorf("宽度 %g 窄窗不应显示桌面侧栏折叠按钮", width)
			}
			if _, ok := tt.AccessByRole(ui.RoleButton, "展开侧栏"); ok {
				t.Errorf("宽度 %g 窄窗不应显示展开侧栏", width)
			}
		} else {
			if _, ok := tt.AccessByRole(ui.RoleButton, "打开导航菜单"); ok {
				t.Errorf("宽度 %g 桌面布局不应显示窄窗菜单按钮", width)
			}
			_, fold1 := tt.AccessByRole(ui.RoleButton, "收起侧栏")
			_, fold2 := tt.AccessByRole(ui.RoleButton, "展开侧栏")
			if !fold1 && !fold2 {
				t.Errorf("宽度 %g 缺少桌面侧栏折叠按钮", width)
			}
			if a.DrawerOpen() {
				t.Errorf("宽度 %g 桌面布局抽屉应关闭", width)
			}
		}
	}
	if err := tt.Focus("消息"); err != nil {
		t.Fatal(err)
	}
	nfClick(t, tt, "发送", 390, 900)
	tt.Advance(2 * time.Second)
	tt.Frame()
	if a.Demo().Draft(SessionMioMain) != "" {
		t.Errorf("发送后草稿未清空：%q", a.Demo().Draft(SessionMioMain))
	}
	if !tt.HasText(draft) {
		t.Error("发送后对话流缺少刚发送的草稿")
	}
	nfCheckClean(t, tt)
}

// TestNarrowWorkbenchStatePreservedAcrossResize 核对会话、选中任务、草稿与
// 右栏工具在 390 ↔ 桌面之间缩放保持。
func TestNarrowWorkbenchStatePreservedAcrossResize(t *testing.T) {
	const w, h = 390, 480
	a, tt := nfNew(t, 1, w, h)
	if err := tt.Focus("消息"); err != nil {
		t.Fatal(err)
	}
	tt.Type("窄窗共享草稿")
	if !workspaceSelectTool(a, PaneHistory) {
		t.Fatal("选择历史工具失败")
	}
	tt.Frame()
	nfClickRole(t, tt, ui.RoleButton, "打开导航菜单", w, h)
	nfScrollClick(t, tt, "统筹", ui.Point{X: 160, Y: 260}, w, h)
	if a.CurrentSessionID() != SessionCoord {
		t.Fatalf("抽屉切会话 = %q，期望 %q", a.CurrentSessionID(), SessionCoord)
	}
	if err := tt.Focus("消息"); err != nil {
		t.Fatal(err)
	}
	tt.Type("统筹草稿")
	tt.MoveTo(ui.Point{X: 0, Y: 0})
	tt.Key(ui.Cmd, ui.KeyK)
	tt.Frame()
	tt.Type("导航焦点与热更新")
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	tt.Frame()
	if a.Page() != 11 || a.Demo().TaskID != "#14" {
		t.Fatalf("选择任务后 page=%d task=%q", a.Page(), a.Demo().TaskID)
	}
	for _, width := range []float32{390, 768, 769, 956, 1196, 1440, 390} {
		tt.Resize(width, 620)
		tt.Frame()
		tt.Frame()
		if a.Page() != 11 || a.Demo().TaskID != "#14" {
			t.Errorf("宽度 %g 后选中任务丢失：page=%d task=%q", width, a.Page(), a.Demo().TaskID)
		}
		if !tt.HasText("#14") {
			t.Errorf("宽度 %g 后任务详情标题缺失", width)
		}
	}
	if a.Demo().Draft(SessionCoord) != "统筹草稿" {
		t.Errorf("缩放后统筹草稿丢失：%q", a.Demo().Draft(SessionCoord))
	}
	if a.Demo().Draft(SessionMioMain) != "窄窗共享草稿" {
		t.Errorf("缩放后 Mio 草稿丢失：%q", a.Demo().Draft(SessionMioMain))
	}
	if a.Demo().Session(SessionMioMain).PaneTab != PaneHistory {
		t.Errorf("缩放后 Mio 右栏工具 = %q", a.Demo().Session(SessionMioMain).PaneTab)
	}
	if !a.OpenSession(SessionMioMain) {
		t.Fatal("切回 Mio 会话失败")
	}
	tt.Frame()
	tt.Frame()
	if !tt.HasText("窄窗共享草稿") {
		t.Error("切回 Mio 会话后草稿未恢复")
	}
	if a.Demo().Session(SessionMioMain).PaneTab != PaneHistory {
		t.Error("切回 Mio 会话后工具未恢复")
	}
	nfCheckClean(t, tt)
}

// TestNarrowP16FormsAndListenerControls 核对 390×480 与 312×384 的设置节点
// 表单、监听入口及操作组的可见矩形、触控高度和真实点击。
func TestNarrowP16FormsAndListenerControls(t *testing.T) {
	for _, size := range [][2]float32{{390, 480}, {312, 384}} {
		w, h := size[0], size[1]
		a, tt := nfNew(t, 16, w, h)
		nfClick(t, tt, "添加节点", w, h)
		dlg := nfByRole(t, tt, ui.RoleDialog, "添加节点", w, h)
		nfInside(t, "添加节点弹层", dlg.Bounds, w, h)
		for _, name := range []string{"取消", "添加"} {
			btn := nfByRole(t, tt, ui.RoleButton, name, w, h)
			if btn.Bounds.H < 44 {
				t.Errorf("%g 宽添加节点按钮 %s 高度 = %g，期望 44", w, name, btn.Bounds.H)
			}
			if btn.Bounds.X < dlg.Bounds.X-0.5 || btn.Bounds.X+btn.Bounds.W > dlg.Bounds.X+dlg.Bounds.W+0.5 ||
				btn.Bounds.Y < dlg.Bounds.Y-0.5 || btn.Bounds.Y+btn.Bounds.H > dlg.Bounds.Y+dlg.Bounds.H+0.5 {
				t.Errorf("%g 宽按钮 %s 超出弹层：%+v / %+v", w, name, btn.Bounds, dlg.Bounds)
			}
		}
		// 弹层内滚动到字段完整可见后输入。
		scrollField := func(name string) ui.AccessInfo {
			t.Helper()
			for i := 0; i < 20; i++ {
				if fi, ok := tt.AccessByRole(ui.RoleTextField, name); ok &&
					fi.Bounds.W > 0 && fi.Bounds.H >= 31 {
					nfInside(t, name, fi.Bounds, w, h)
					return fi
				}
				tt.Scroll(dlg.Bounds.Center(), 0, 64)
				tt.Frame()
			}
			t.Fatalf("%g 宽滚动后字段 %q 仍不可见", w, name)
			return ui.AccessInfo{}
		}
		nameField := scrollField("节点名称")
		tt.ClickAt(nameField.Bounds.Center())
		tt.Frame()
		tt.Type("narrow-node")
		descField := scrollField("连接说明")
		tt.ClickAt(descField.Bounds.Center())
		tt.Frame()
		tt.Type("SSH 直连 · 窄窗模拟节点")
		nfClick(t, tt, "添加", w, h)
		if len(p16StateOf(a).hosts) != 3 {
			t.Fatalf("%g 宽添加节点后主机数 = %d，期望 3", w, len(p16StateOf(a).hosts))
		}
		nfScrollClick(t, tt, "配置", ui.Point{X: w / 2, Y: h / 2}, w, h)
		cdn := nfByRole(t, tt, ui.RoleDialog, "配置云端常驻节点", w, h)
		nfInside(t, "云端节点弹层", cdn.Bounds, w, h)
		nfClick(t, tt, "取消", w, h)

		// 监听入口与操作组：逐个滚到完整可见并核对 44px 触控高度。
		scrollFullButton := func(name string) ui.AccessInfo {
			t.Helper()
			for i := 0; i < 60; i++ {
				if info, ok := tt.AccessByRole(ui.RoleButton, name); ok &&
					info.Bounds.W > 0 && info.Bounds.H >= 43.5 {
					nfInside(t, name, info.Bounds, w, h)
					return info
				}
				tt.Scroll(ui.Point{X: w / 2, Y: h / 2}, 0, 64)
				tt.Frame()
			}
			t.Fatalf("%g 宽滚动后监听按钮 %q 仍不可完整点击", w, name)
			return ui.AccessInfo{}
		}
		switchBtn := scrollFullButton("切换项目")
		if switchBtn.Bounds.H < 44 {
			t.Errorf("%g 宽切换项目高度 = %g，期望 44", w, switchBtn.Bounds.H)
		}
		scrollFullButton("暂停监听")
		nfClick(t, tt, "暂停监听", w, h)
		project := p16StateOf(a).selectedEventProject()
		if project == nil || !a.Demo().ProjectListenerPaused(project.ID) {
			t.Errorf("%g 宽暂停监听未生效", w)
		}
		nfClick(t, tt, "恢复监听", w, h)
		if project != nil && a.Demo().ProjectListenerPaused(project.ID) {
			t.Errorf("%g 宽恢复监听未生效", w)
		}
		for _, name := range []string{"模拟 GitHub 事件", "模拟网站反馈", "重放上一条"} {
			info := scrollFullButton(name)
			if info.Bounds.H < 44 {
				t.Errorf("%g 宽监听按钮 %s 高度 = %g，期望 44", w, name, info.Bounds.H)
			}
			if name == "模拟 GitHub 事件" {
				title := nfByRole(t, tt, ui.RoleText, "模拟渠道事件", w, h)
				if title.Bounds.W < 60 || title.Bounds.H > 30 {
					t.Errorf("%g 宽监听操作组标题被挤压：%+v", w, title.Bounds)
				}
				if err := tt.Click("模拟 GitHub 事件"); err != nil {
					t.Fatalf("%g 宽点击模拟 GitHub 事件失败：%v", w, err)
				}
				tt.Frame()
				tt.Frame()
				if len(p16StateOf(a).events) == 0 {
					t.Errorf("%g 宽点击模拟 GitHub 事件未生成事件", w)
				}
			}
		}
		nfCheckClean(t, tt)
		tt.Close()
	}
}

// TestNarrowMainChatTaskAndToolSheet 核对 390×480 主聊交办、右栏工具浮层的
// 最近交办与后台推进、打开任务详情，以及 312×384 的任务操作可达。
func TestNarrowMainChatTaskAndToolSheet(t *testing.T) {
	const w, h = 390, 480
	a, tt := nfNew(t, 1, w, h)
	if err := tt.Focus("消息"); err != nil {
		t.Fatal(err)
	}
	tt.Type("主聊窄窗交办")
	nfClick(t, tt, "交办任务", w, h)
	nfClick(t, tt, "选择项目 RoamBlocks 工程 Bot", w, h)
	nfClick(t, tt, "确认交办", w, h)
	if !tt.HasText("已交办任务 #22") {
		t.Fatalf("窄窗交办未确认：%q", tt.Texts())
	}
	openInDialog := nfByRole(t, tt, ui.RoleButton, "打开交办任务 #22", w, h)
	_ = openInDialog
	nfClick(t, tt, "关闭", w, h)
	nfClickRole(t, tt, ui.RoleButton, "打开导航菜单", w, h)
	nfClick(t, tt, "本页工具 · 看板", w, h)
	sheet := nfByRole(t, tt, ui.RoleDialog, "本页工具 · 看板", w, h)
	if sheet.Bounds.X > 0.5 || sheet.Bounds.Y < 0 || sheet.Bounds.Y+sheet.Bounds.H > h+0.5 {
		t.Errorf("工具浮层超出窄窗：%+v", sheet.Bounds)
	}
	nfScrollUntil(t, tt, "后台推进 #22", ui.Point{X: 160, Y: 260}, w, h)
	adv := nfByRole(t, tt, ui.RoleButton, "后台推进 #22", w, h)
	open := nfByRole(t, tt, ui.RoleButton, "打开交办任务 #22", w, h)
	if adv.Bounds.X < sheet.Bounds.X-0.5 || adv.Bounds.X+adv.Bounds.W > sheet.Bounds.X+sheet.Bounds.W+0.5 {
		t.Errorf("后台推进按钮超出浮层：%+v", adv.Bounds)
	}
	if open.Bounds.X < sheet.Bounds.X-0.5 || open.Bounds.X+open.Bounds.W > sheet.Bounds.X+sheet.Bounds.W+0.5 {
		t.Errorf("打开交办任务按钮超出浮层：%+v", open.Bounds)
	}
	if err := tt.Click("后台推进 #22"); err != nil {
		t.Fatalf("点击后台推进失败：%v", err)
	}
	tt.Frame()
	tt.Frame()
	if a.Demo().Task("#22") == nil || a.Demo().Task("#22").Status == TaskQueued {
		t.Errorf("后台推进后任务未推进：%+v", a.Demo().Task("#22"))
	}
	tt.Scroll(ui.Point{X: 160, Y: 260}, 0, -3000)
	tt.Frame()
	nfScrollClick(t, tt, "打开交办任务 #22", ui.Point{X: 160, Y: 260}, w, h)
	if a.Page() != 11 || a.Demo().TaskID != "#22" {
		t.Errorf("打开交办任务后 page=%d task=%q", a.Page(), a.Demo().TaskID)
	}
	// 任务详情页操作：390×480 与 312×384 都核对真实按钮、弹层与点击。
	for _, size := range [][2]float32{{390, 480}, {312, 384}} {
		tw, th := size[0], size[1]
		app := NewApp()
		d := app.Demo()
		task := usageTask(t, d, "窄窗任务操作", ContactBotID, SessionDev)
		d.OpenTask(task.ID)
		app.startAt(11)
		tt2 := ui.NewTesterWith(app.View, tw, th, ui.TesterOptions{Now: time.Date(2026, 12, 31, 19, 31, 0, 0, time.Local)})
		tt2.Frame()
		tt2.Frame()
		for _, name := range []string{"退回修改", "验收结案"} {
			nfByRole(t, tt2, ui.RoleButton, name, tw, th)
		}
		nfScrollClick(t, tt2, "编辑任务", ui.Point{X: tw / 2, Y: th / 2}, tw, th)
		edit := nfByRole(t, tt2, ui.RoleDialog, "编辑任务 "+task.ID, tw, th)
		nfInside(t, "编辑任务弹层", edit.Bounds, tw, th)
		save := nfByRole(t, tt2, ui.RoleButton, "保存任务", tw, th)
		if save.Bounds.Y+save.Bounds.H > th+0.5 {
			t.Errorf("%g 宽保存任务按钮超出窗口：%+v", tw, save.Bounds)
		}
		tt2.Key(0, ui.KeyEscape)
		tt2.Frame()
		tt2.Frame()
		nfScrollClick(t, tt2, "开始执行", ui.Point{X: tw / 2, Y: th / 2}, tw, th)
		if task.Status != TaskDoing {
			t.Errorf("%g 宽开始执行后状态 = %q", tw, task.Status)
		}
		nfScrollClick(t, tt2, "暂停任务", ui.Point{X: tw / 2, Y: th / 2}, tw, th)
		if task.Status != TaskPaused {
			t.Errorf("%g 宽暂停后状态 = %q", tw, task.Status)
		}
		nfScrollClick(t, tt2, "恢复任务", ui.Point{X: tw / 2, Y: th / 2}, tw, th)
		if task.Status != TaskDoing {
			t.Errorf("%g 宽恢复后状态 = %q", tw, task.Status)
		}
		nfScrollClick(t, tt2, "取消任务", ui.Point{X: tw / 2, Y: th / 2}, tw, th)
		if confirm := nfByRole(t, tt2, ui.RoleButton, "确认取消任务", tw, th); confirm.Bounds.Y+confirm.Bounds.H > th+0.5 {
			t.Errorf("%g 宽取消确认超出窗口：%+v", tw, confirm.Bounds)
		}
		tt2.Key(0, ui.KeyEscape)
		tt2.Frame()
		tt2.Frame()
		// 回到顶部点开退回弹层并取消。
		tt2.Scroll(ui.Point{X: tw / 2, Y: th / 2}, 0, -3000)
		tt2.Frame()
		nfClick(t, tt2, "退回修改", tw, th)
		if btn := nfByRole(t, tt2, ui.RoleButton, "确认退回", tw, th); btn.Bounds.Y+btn.Bounds.H > th+0.5 {
			t.Errorf("%g 宽退回弹层按钮超出窗口：%+v", tw, btn.Bounds)
		}
		tt2.Key(0, ui.KeyEscape)
		tt2.Frame()
		nfCheckClean(t, tt2)
		tt2.Close()
	}
	nfCheckClean(t, tt)
}

// TestNarrowBudgetReminderTopbar 核对 390×480 与 312×384 顶栏预算提醒的可见
// 矩形、真实点击进入第 15 页，以及不遮挡菜单与连接入口。
func TestNarrowBudgetReminderTopbar(t *testing.T) {
	for _, size := range [][2]float32{{390, 480}, {312, 384}} {
		w, h := size[0], size[1]
		for _, tc := range []struct {
			budget int64
			full   string
		}{
			{10_000_000, "用量提醒：本月用量已超出预算：12.6M / 10M tokens"},
			{15_000_000, "用量提醒：本月用量已达 84%：12.6M / 15M tokens"},
		} {
			a, tt := nfNew(t, 1, w, h)
			if err := a.Demo().SetMonthlyBudgetTokens(tc.budget); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			tt.Frame()
			var info ui.AccessInfo
			var ok bool
			for _, node := range tt.AccessAll() {
				if strings.HasPrefix(node.Name, tc.full) {
					info, ok = node, true
					break
				}
			}
			if !ok {
				t.Fatalf("%g 宽缺少预算提醒 %q：%q", w, tc.full, tt.Texts())
			}
			nfInside(t, "预算提醒", info.Bounds, w, h)
			if info.Bounds.Y+info.Bounds.H > 52.5 {
				t.Errorf("%g 宽预算提醒不在顶栏：%+v", w, info.Bounds)
			}
			menu := nfByRole(t, tt, ui.RoleButton, "打开导航菜单", w, h)
			if nfRectOverlap(info.Bounds, menu.Bounds) {
				t.Errorf("%g 宽预算提醒遮挡菜单按钮", w)
			}
			conn, ok := tt.AccessByRole(ui.RoleButton, "模拟连接：在线")
			if ok && nfRectOverlap(info.Bounds, conn.Bounds) {
				t.Errorf("%g 宽预算提醒遮挡连接入口", w)
			}
			tt.ClickAt(info.Bounds.Center())
			tt.Frame()
			tt.Frame()
			if a.Page() != 15 {
				t.Errorf("%g 宽点击预算提醒后 page=%d，期望 15", w, a.Page())
			}
			tt.Close()
		}
	}
}

// TestNarrowComposerWidthBoundaries 核对 390×480、312×384、561×480 与桌面
// 主卡 560 时，输入器保留 #145 的分档自适应：可见控件在卡片内、互不重叠且可点击。
func TestNarrowComposerWidthBoundaries(t *testing.T) {
	for _, tc := range []struct {
		name string
		w, h float32
		long bool
		dis  bool
	}{
		{"390", 390, 480, false, false},
		{"312", 312, 384, false, false},
		{"390-disabled-long", 390, 480, true, true},
		{"312-disabled-long", 312, 384, true, true},
		{"561-disabled-long", 561, 480, true, true},
		{"561", 561, 480, false, false},
		{"1196-desktop-min", 1196, 900, true, true},
	} {
		a, tt := nfNew(t, 1, tc.w, tc.h)
		d := a.Demo()
		modelName := "Claude Sonnet 4"
		if tc.long {
			modelName = "SuperLongModelNameForNarrowWindowTesting"
			if err := d.SaveModelProvider(ModelProvider{Name: "长模型", URL: "http://127.0.0.1:9000/v1", Models: modelName}); err != nil {
				t.Fatalf("%s: save provider: %v", tc.name, err)
			}
			if err := d.SetGlobalRole(RoleMain, modelName, "max"); err != nil {
				t.Fatalf("%s: set global role: %v", tc.name, err)
			}
		}
		if tc.dis {
			if err := d.SetModelDisabled(modelName, true); err != nil {
				t.Fatalf("%s: disable model: %v", tc.name, err)
			}
		}
		tt.Frame()
		tt.Frame()
		names := []string{"添加附件", "交办任务", "发送"}
		if tc.dis {
			names = append(names, "模型已停用")
		}
		modelExpected := tc.w > 600 || (tc.w > 430) || (tc.w > 360 && !tc.dis)
		if modelExpected {
			names = append(names, "模型："+modelName)
		}
		if tc.w > 600 {
			effortLabel := "推理档位：高"
			for _, node := range tt.AccessAll() {
				if strings.HasPrefix(node.Name, "推理档位：") {
					effortLabel = node.Name
					break
				}
			}
			names = append(names, effortLabel)
		}
		rects := make(map[string]ui.Rect, len(names))
		for _, name := range names {
			info, ok := tt.AccessNamed(name)
			if !ok {
				for _, node := range tt.AccessAll() {
					if node.Name == name {
						info, ok = node, true
						break
					}
				}
			}
			if !ok {
				t.Fatalf("%s: 输入器缺少控件 %q；文字 %q", tc.name, name, tt.Texts())
			}
			nfInside(t, tc.name+" "+name, info.Bounds, tc.w, tc.h)
			rects[name] = info.Bounds
			if tc.w <= 768 {
				left := float32(28)
				right := tc.w - 28
				if info.Bounds.X < left-0.6 || info.Bounds.X+info.Bounds.W > right+0.6 {
					t.Errorf("%s: %s 超出输入器卡片 [%g,%g]：%+v", tc.name, name, left, right, info.Bounds)
				}
				if tc.w == 312 || tc.w == 390 {
					if info.Bounds.Y+info.Bounds.H > tc.h-56+0.6 {
						t.Errorf("%s: %s 与底部导航重叠：%+v", tc.name, name, info.Bounds)
					}
				}
			}
		}
		list := make([]string, 0, len(rects))
		for name := range rects {
			list = append(list, name)
		}
		for i := 0; i < len(list); i++ {
			for j := i + 1; j < len(list); j++ {
				if nfRectOverlap(rects[list[i]], rects[list[j]]) {
					t.Errorf("%s: %s 与 %s 重叠：%+v / %+v", tc.name, list[i], list[j], rects[list[i]], rects[list[j]])
				}
			}
		}
		if tc.w == 561 && rects["交办任务"].W <= 32 {
			t.Errorf("561 宽交办按钮应为文字按钮：%+v", rects["交办任务"])
		}
		if tc.w == 390 && rects["交办任务"].W > 32 {
			t.Errorf("390 宽交办按钮应为图标按钮：%+v", rects["交办任务"])
		}
		if err := tt.Focus("消息"); err != nil {
			t.Fatalf("%s: 输入框无法聚焦：%v", tc.name, err)
		}
		tt.Type("宽度检查")
		if !tt.HasText("宽度检查") {
			t.Errorf("%s: 输入草稿未显示", tc.name)
		}
		tt.Close()
	}
}

// TestNarrowPage18SharedWorkspaceState 核对第 18 页对话、抽屉、详情使用
// 共享工作台状态：草稿、消息、搜索、折叠、选中任务与动态项目 Bot 身份在
// 390 ↔ 1440 缩放之间保持，且无私有副本。
func TestNarrowPage18SharedWorkspaceState(t *testing.T) {
	const w, h = 390, 480
	a, tt := nfNew(t, 18, w, h)
	if err := tt.Focus("发消息"); err != nil {
		t.Fatal(err)
	}
	tt.Type("第18页共享草稿")
	if got := a.Demo().Draft(a.CurrentSessionID()); got != "第18页共享草稿" {
		t.Fatalf("第18页输入未写入共享草稿：%q", got)
	}
	tt.Resize(1440, 900)
	tt.Frame()
	tt.Frame()
	if !tt.HasText("第18页共享草稿") {
		t.Error("1440 宽屏丢失第18页草稿")
	}
	tt.Resize(w, h)
	tt.Frame()
	tt.Frame()
	if err := tt.Focus("发消息"); err != nil {
		t.Fatal(err)
	}
	tt.Type("，追加")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	tt.Frame()
	if !tt.HasText("第18页共享草稿，追加") {
		t.Errorf("第18页发送后缺少消息：%q", tt.Texts())
	}
	if got := a.Demo().Draft(a.CurrentSessionID()); got != "" {
		t.Errorf("第18页发送后共享草稿 = %q", got)
	}
	msgs := a.Demo().Session(a.CurrentSessionID()).Messages
	found := false
	for _, m := range msgs {
		if m != nil && strings.Contains(composerMessageText(m), "第18页共享草稿，追加") {
			found = true
			break
		}
	}
	if !found {
		t.Error("第18页发送未写入共享会话消息")
	}
	tt.Resize(1440, 900)
	tt.Frame()
	tt.Frame()
	if !tt.HasText("第18页共享草稿，追加") {
		t.Error("1440 宽屏未显示共享消息")
	}
	tt.Resize(w, h)
	tt.Frame()
	tt.Frame()
	// 底部导航「对话」按真实当前会话打开第 1 页，消息保持共享。
	tt.ClickAt(nfByRole(t, tt, ui.RoleButton, "对话", w, h).Bounds.Center())
	tt.Frame()
	tt.Frame()
	if a.Page() != 1 || !tt.HasText("第18页共享草稿，追加") {
		t.Errorf("第18页底部对话导航未进入共享会话：page=%d", a.Page())
	}

	// 抽屉搜索过滤在缩放后保持。
	_, tb := nfNew(t, 18, w, h)
	nfClickRole(t, tb, ui.RoleButton, "切换状态：抽屉", w, h)
	if err := tb.Focus("搜索会话或任务"); err != nil {
		t.Fatal(err)
	}
	tb.Type("审查")
	tb.Frame()
	if !tb.HasExactText("独立审查 · #14") || tb.HasExactText("统筹") {
		t.Fatalf("第18页抽屉搜索过滤不符：%q", tb.Texts())
	}
	tb.Resize(1440, 900)
	tb.Frame()
	tb.Frame()
	if got := nfByRole(t, tb, ui.RoleTextField, "搜索会话或任务", 1440, 900).Value; got != "审查" {
		t.Errorf("1440 宽屏抽屉搜索未保持：%q", got)
	}
	tb.Resize(w, h)
	tb.Frame()
	tb.Frame()
	if got := nfByRole(t, tb, ui.RoleTextField, "搜索会话或任务", w, h).Value; got != "审查" {
		t.Errorf("390 宽屏抽屉搜索未保持：%q", got)
	}
	// 清空搜索并切换详情，折叠状态跨宽度保持。
	if err := tb.Focus("搜索会话或任务"); err != nil {
		t.Fatal(err)
	}
	tb.Key(ui.Cmd, ui.KeyA)
	tb.Key(0, ui.KeyBackspace)
	tb.Frame()
	nfClickRole(t, tb, ui.RoleButton, "切换状态：详情", w, h)
	nfScrollClick(t, tb, "展开全部说明", ui.Point{X: w / 2, Y: 300}, w, h)
	if !tb.HasExactText("收起说明") {
		t.Fatal("详情展开未生效")
	}
	tb.Resize(1440, 900)
	tb.Frame()
	tb.Frame()
	if !tb.HasExactText("收起说明") {
		t.Error("1440 宽屏详情折叠状态丢失")
	}
	tb.Resize(w, h)
	tb.Frame()
	tb.Frame()
	if !tb.HasExactText("收起说明") || p18CountRegions(tb, "移动端任务详情") != 1 {
		t.Error("返回 390 宽屏详情状态丢失")
	}

	// 选中任务通过共享 Demo.TaskID 保持：命令面板选 #14，回到第18页详情。
	c, tc := nfNew(t, 18, w, h)
	tc.MoveTo(ui.Point{X: 0, Y: 0})
	tc.Key(ui.Cmd, ui.KeyK)
	tc.Frame()
	tc.Type("导航焦点与热更新")
	tc.Frame()
	tc.Key(0, ui.KeyEnter)
	tc.Frame()
	tc.Frame()
	if c.Page() != 11 || c.Demo().TaskID != "#14" {
		t.Fatalf("命令面板选中任务失败：page=%d task=%q", c.Page(), c.Demo().TaskID)
	}
	tc.MoveTo(ui.Point{X: 0, Y: 0})
	tc.Key(ui.Cmd, ui.KeyK)
	tc.Frame()
	tc.Type("18")
	tc.Frame()
	tc.Key(0, ui.KeyEnter)
	tc.Frame()
	tc.Frame()
	if c.Page() != 18 {
		t.Fatalf("命令面板回到第18页失败：page=%d", c.Page())
	}
	nfClickRole(t, tc, ui.RoleButton, "切换状态：详情", w, h)
	if !tc.HasText("#14 任务详情") || !tc.HasText("导航焦点与热更新") {
		t.Errorf("第18页详情未展示共享选中任务：%q", tc.Texts())
	}
	tc.Resize(1440, 900)
	tc.Frame()
	tc.Frame()
	if !tc.HasText("#14 任务详情") || !tc.HasText("导航焦点与热更新") {
		t.Error("1440 宽屏丢失共享选中任务")
	}
	tc.Resize(w, h)
	tc.Frame()
	tc.Frame()
	if !tc.HasText("#14 任务详情") {
		t.Error("返回 390 丢失共享选中任务")
	}

	// 第18页抽屉列出动态项目 Bot，并用 OpenProjectMain 打开独立主聊。
	d := NewApp()
	proj, err := d.Demo().CreateProject(DefaultProjectConfig("云杉工程组", "owner/yunshan"))
	if err != nil {
		t.Fatal(err)
	}
	main := d.Demo().PrimarySession(proj.ID)
	if main == nil {
		t.Fatal("新项目缺少主会话")
	}
	d.startAt(18)
	td := ui.NewTesterWith(d.View, w, h, ui.TesterOptions{Now: time.Date(2026, 12, 31, 19, 31, 0, 0, time.Local)})
	defer td.Close()
	td.Frame()
	td.Frame()
	nfClickRole(t, td, ui.RoleButton, "切换状态：抽屉", w, h)
	nfScrollClick(t, td, "云杉工程组", ui.Point{X: 160, Y: 280}, w, h)
	if d.CurrentSessionID() != main.ID || d.Page() != 5 {
		t.Errorf("动态项目 Bot 打开后 session=%q page=%d，期望 %q/5", d.CurrentSessionID(), d.Page(), main.ID)
	}
	nfCheckClean(t, tt)
	nfCheckClean(t, tb)
	nfCheckClean(t, tc)
	nfCheckClean(t, td)
}

// TestNarrowSmallDialogs312 核对 125% 缩放等效 312×384 下常见弹层可达。
func TestNarrowSmallDialogs312(t *testing.T) {
	const w, h = 312, 384
	// 新增记忆。
	a13, t13 := nfNew(t, 13, w, h)
	nfClick(t, t13, "新增记忆", w, h)
	md := nfByRole(t, t13, ui.RoleDialog, "新增记忆", w, h)
	nfInside(t, "新增记忆弹层", md.Bounds, w, h)
	nfByRole(t, t13, ui.RoleButton, "保存记忆", w, h)
	t13.Key(0, ui.KeyEscape)
	t13.Frame()
	t13.Close()
	_ = a13

	// 聊天生成记忆候选。
	a1, t1 := nfNew(t, 1, w, h)
	nfScrollClick(t, t1, "记入记忆：m01-1", ui.Point{X: w / 2, Y: 110}, w, h)
	cd := nfByRole(t, t1, ui.RoleDialog, "生成记忆候选", w, h)
	nfInside(t, "生成记忆候选弹层", cd.Bounds, w, h)
	nfByRole(t, t1, ui.RoleButton, "生成候选", w, h)
	t1.Key(0, ui.KeyEscape)
	t1.Frame()
	t1.Close()
	_ = a1

	// 计划新建与回传会话下拉。
	a6, t6 := nfNew(t, 6, w, h)
	nfClick(t, t6, "新建计划", w, h)
	pd := nfByRole(t, t6, ui.RoleDialog, "新建计划", w, h)
	nfInside(t, "新建计划弹层", pd.Bounds, w, h)
	nfByRole(t, t6, ui.RoleButton, "创建计划", w, h)
	nfScrollClick(t, t6, "回传会话", pd.Bounds.Center(), w, h)
	if _, ok := t6.AccessNamed("RoamBlocks 工程 Bot · 统筹"); !ok {
		t.Fatalf("312 计划回传会话下拉缺少统筹：%q", t6.Texts())
	}
	opt := nfByRole(t, t6, ui.RoleListItem, "RoamBlocks 工程 Bot · 统筹", w, h)
	if opt.Bounds.X < -0.5 || opt.Bounds.X+opt.Bounds.W > w+0.5 {
		t.Errorf("312 回传会话选项超出窗口：%+v", opt.Bounds)
	}
	t6.Key(0, ui.KeyEscape)
	t6.Frame()
	t6.Key(0, ui.KeyEscape)
	t6.Frame()
	t6.Close()
	_ = a6

	// 模型供应商添加弹层。
	a15, t15 := nfNew(t, 15, w, h)
	nfClick(t, t15, "添加供应商", w, h)
	pv := nfByRole(t, t15, ui.RoleDialog, "添加供应商", w, h)
	nfInside(t, "添加供应商弹层", pv.Bounds, w, h)
	for _, name := range []string{"取消", "校验", "添加"} {
		nfByRole(t, t15, ui.RoleButton, name, w, h)
	}
	nfClick(t, t15, "取消", w, h)
	nfCheckClean(t, t15)
	t15.Close()
	_ = a15

	// Bot 设置的示例目录弹层。
	a12, t12 := nfNew(t, 12, w, h)
	st12 := p12StateOf(a12)
	st12.dirViewPath.Set("owner/RoamBlocks")
	st12.dirViewOpen.Set(true)
	t12.Frame()
	t12.Frame()
	dv := nfByRole(t, t12, ui.RoleDialog, "示例项目目录", w, h)
	nfInside(t, "示例项目目录弹层", dv.Bounds, w, h)
	nfByRole(t, t12, ui.RoleButton, "关闭", w, h)
	nfClick(t, t12, "关闭", w, h)
	nfCheckClean(t, t12)
	t12.Close()
	_ = a12
}

// nfMaxNew 建立 390×480 窗口并选择特大字号 125% 与界面缩放 125%：
// 实际内容区等效 312×384，用于联测窄窗弹层与操作。Tester 坐标保持窗口 DIPs。
func nfMaxNew(t *testing.T, page int) (*App, *ui.Tester) {
	t.Helper()
	t.Cleanup(appearanceResetActive)
	a := NewApp()
	st := appearanceFor(a)
	st.SetFontPercent(125)
	st.SetZoomPercent(125)
	a.startAt(page)
	tt := ui.NewTesterWith(a.View, 390, 480, ui.TesterOptions{Now: time.Date(2026, 12, 31, 19, 31, 0, 0, time.Local)})
	t.Cleanup(tt.Close)
	tt.Frame()
	tt.Frame()
	return a, tt
}

func nfScrollUntilStep(t *testing.T, tt *ui.Tester, name string, center ui.Point, w, h, dy float32) ui.AccessInfo {
	t.Helper()
	for i := 0; i < 80; i++ {
		if info, ok := tt.AccessNamed(name); ok && info.Bounds.W > 0 && info.Bounds.H > 0 {
			nfInside(t, name, info.Bounds, w, h)
			return info
		}
		tt.Scroll(center, 0, dy)
		tt.Frame()
	}
	t.Fatalf("滚动后找不到 %q：%q", name, tt.Texts())
	return ui.AccessInfo{}
}

func nfScrollClickStep(t *testing.T, tt *ui.Tester, name string, center ui.Point, w, h, dy float32) ui.AccessInfo {
	t.Helper()
	for i := 0; i < 80; i++ {
		if info, ok := tt.AccessNamed(name); ok && info.Bounds.W > 0 && info.Bounds.H > 0 {
			nfInside(t, name, info.Bounds, w, h)
			if err := tt.Click(name); err == nil {
				tt.Frame()
				tt.Frame()
				return info
			}
		}
		tt.Scroll(center, 0, dy)
		tt.Frame()
	}
	t.Fatalf("滚动后无法真实点击 %q：%q", name, tt.Texts())
	return ui.AccessInfo{}
}

func nfFieldVisible(t *testing.T, tt *ui.Tester, role ui.AccessRole, name string, center ui.Point, w, h, dy float32) ui.AccessInfo {
	t.Helper()
	for i := 0; i < 80; i++ {
		if info, ok := tt.AccessByRole(role, name); ok && info.Bounds.W > 0 && info.Bounds.H >= 24 {
			nfInside(t, name, info.Bounds, w, h)
			return info
		}
		tt.Scroll(center, 0, dy)
		tt.Frame()
	}
	t.Fatalf("滚动后字段 %q 不可见", name)
	return ui.AccessInfo{}
}

// TestNarrowMaxFontZoom312DialogsAndForms 联测特大字与 125% 缩放后的
// 312×384 等效内容区：各设置、计划、记忆、节点、任务和 Bot 弹层完整在边界内
// 并完成真实保存、选择、取消或关闭操作。
func TestNarrowMaxFontZoom312DialogsAndForms(t *testing.T) {
	const w, h = 390, 480
	// 01 页：缩放后有效宽度 312，输入器按 #145 分档只保留必要控件，预算提醒与命令面板在窗口内。
	a1, t1 := nfMaxNew(t, 1)
	if err := a1.Demo().SetMonthlyBudgetTokens(10_000_000); err != nil {
		t.Fatal(err)
	}
	t1.Frame()
	t1.Frame()
	if _, ok := t1.AccessNamed("模型：Claude Sonnet 4"); ok {
		t.Error("125% 缩放后 312 宽输入器仍显示模型胶囊")
	}
	remFound := false
	for _, node := range t1.AccessAll() {
		if strings.HasPrefix(node.Name, "用量提醒：") {
			nfInside(t, "312 预算提醒", node.Bounds, w, h)
			remFound = true
			break
		}
	}
	if !remFound {
		t.Fatal("312 等效预算提醒缺失")
	}
	for _, name := range []string{"添加附件", "交办任务", "发送"} {
		info, ok := t1.AccessNamed(name)
		if !ok {
			t.Fatalf("312 输入器缺少 %q", name)
		}
		nfInside(t, "312 输入器 "+name, info.Bounds, w, h)
	}
	t1.MoveTo(ui.Point{X: 0, Y: 0})
	t1.Key(ui.Cmd, ui.KeyK)
	t1.Frame()
	t1.Frame()
	pal := nfByRole(t, t1, ui.RoleDialog, "命令面板", w, h)
	nfInside(t, "命令面板", pal.Bounds, w, h)
	t1.Key(0, ui.KeyEscape)
	t1.Frame()
	nfClick(t, t1, "交办任务", w, h)
	dd := nfByRole(t, t1, ui.RoleDialog, "交办任务", w, h)
	nfInside(t, "交办弹层", dd.Bounds, w, h)
	t1.Key(0, ui.KeyEscape)
	t1.Frame()
	nfCheckClean(t, t1)
	t1.Close()

	// 04 页新建任务。
	a4, t4 := nfMaxNew(t, 4)
	beforeTasks := len(a4.Demo().Tasks)
	nfClick(t, t4, "新建任务", w, h)
	d4 := nfByRole(t, t4, ui.RoleDialog, "新建任务", w, h)
	nfInside(t, "新建任务弹层", d4.Bounds, w, h)
	title4 := nfByRole(t, t4, ui.RoleTextField, "任务标题", w, h)
	t4.ClickAt(title4.Bounds.Center())
	t4.Frame()
	t4.Type("312 放大新任务")
	nfClick(t, t4, "新建", w, h)
	if len(a4.Demo().Tasks) != beforeTasks+1 {
		t.Errorf("312 新建任务后数量 = %d，期望 %d", len(a4.Demo().Tasks), beforeTasks+1)
	}
	nfCheckClean(t, t4)
	t4.Close()

	// 06 页新建计划、回传会话选择与编辑。
	a6, t6 := nfMaxNew(t, 6)
	nfClick(t, t6, "新建计划", w, h)
	d6 := nfByRole(t, t6, ui.RoleDialog, "新建计划", w, h)
	nfInside(t, "新建计划弹层", d6.Bounds, w, h)
	for _, name := range []string{"创建计划", "取消"} {
		nfByRole(t, t6, ui.RoleButton, name, w, h)
	}
	nameField := nfFieldVisible(t, t6, ui.RoleTextField, "计划名称", ui.Point{X: w / 2, Y: h / 2}, w, h, 36)
	t6.ClickAt(nameField.Bounds.Center())
	t6.Frame()
	t6.Type("312 放大新计划")
	// 滚动到回传会话触发器并展开，核对选项完整边界后真实选择。
	triggerFound := false
	for i := 0; i < 60; i++ {
		var trig ui.AccessInfo
		for _, node := range t6.AccessAll() {
			if node.Name == "回传会话" && node.Role != ui.RoleText && node.Bounds.H >= 20 {
				if node.Bounds.Y > 35 && node.Bounds.Y+node.Bounds.H < 418 {
					trig = node
					triggerFound = true
					break
				}
			}
		}
		if triggerFound {
			nfInside(t, "回传会话", trig.Bounds, w, h)
			t6.ClickAt(trig.Bounds.Center())
			t6.Frame()
			t6.Frame()
			break
		}
		t6.Scroll(ui.Point{X: w / 2, Y: h / 2}, 0, 24)
		t6.Frame()
	}
	if !triggerFound {
		t.Fatal("312 计划弹层滚动后仍找不到回传会话")
	}
	opt, ok := t6.AccessNamed("RoamBlocks 工程 Bot · 统筹")
	if !ok {
		t.Fatalf("312 回传会话缺少统筹选项：%q", t6.Texts())
	}
	nfInside(t, "回传会话选项", opt.Bounds, w, h)
	t6.ClickAt(opt.Bounds.Center())
	t6.Frame()
	t6.Frame()
	nfClick(t, t6, "创建计划", w, h)
	var createdPlan *SchedulePlan
	for _, p := range scheduleStoreFor(a6).Plans {
		if p != nil && p.Title == "312 放大新计划" {
			createdPlan = p
			break
		}
	}
	if createdPlan == nil || createdPlan.SessionID != SessionCoord {
		t.Fatalf("312 创建计划或回传会话错误：%+v", createdPlan)
	}
	// 编辑弹层：底栏保存与取消在窗口内，真实保存关闭。
	nfScrollClickStep(t, t6, "编辑：312 放大新计划", ui.Point{X: w / 2, Y: 200}, w, h, 48)
	d6e := nfByRole(t, t6, ui.RoleDialog, "编辑计划", w, h)
	nfInside(t, "编辑计划弹层", d6e.Bounds, w, h)
	nfByRole(t, t6, ui.RoleButton, "保存修改", w, h)
	nfClick(t, t6, "保存修改", w, h)
	if _, ok := t6.AccessByRole(ui.RoleDialog, "编辑计划"); ok {
		t.Error("312 保存修改后编辑计划弹层未关闭")
	}
	nfCheckClean(t, t6)
	t6.Close()

	// 13 页新增记忆与 01 页聊天生成记忆候选。
	a13, t13 := nfMaxNew(t, 13)
	beforeMem := memoryStoreFor(a13).Count()
	nfClick(t, t13, "新增记忆", w, h)
	d13 := nfByRole(t, t13, ui.RoleDialog, "新增记忆", w, h)
	nfInside(t, "新增记忆弹层", d13.Bounds, w, h)
	nfByRole(t, t13, ui.RoleButton, "保存记忆", w, h)
	f13 := nfFieldVisible(t, t13, ui.RoleTextField, "记忆标题", ui.Point{X: w / 2, Y: h / 2}, w, h, 36)
	t13.ClickAt(f13.Bounds.Center())
	t13.Frame()
	t13.Type("312 放大记忆")
	// 记忆内容是多行文本框，按名称点击并输入。
	contentField := nfFieldVisible(t, t13, ui.RoleTextField, "记忆内容", ui.Point{X: w / 2, Y: h / 2}, w, h, 36)
	t13.ClickAt(contentField.Bounds.Center())
	t13.Frame()
	t13.Type("特大字与 125% 缩放下保存的本地记忆。")
	nfClick(t, t13, "保存记忆", w, h)
	if memoryStoreFor(a13).Count() != beforeMem+1 {
		t.Errorf("312 新增记忆后数量 = %d，期望 %d", memoryStoreFor(a13).Count(), beforeMem+1)
	}
	nfCheckClean(t, t13)
	t13.Close()

	aC, tC := nfMaxNew(t, 1)
	nfScrollClickStep(t, tC, "记入记忆：m01-1", ui.Point{X: w / 2, Y: 110}, w, h, 36)
	candDlg := nfByRole(t, tC, ui.RoleDialog, "生成记忆候选", w, h)
	nfInside(t, "生成记忆候选弹层", candDlg.Bounds, w, h)
	candBefore := len(memoryStoreFor(aC).Candidates())
	nfByRole(t, tC, ui.RoleButton, "生成候选", w, h)
	nfScrollClickStep(t, tC, "个人", candDlg.Bounds.Center(), w, h, 36)
	nfClick(t, tC, "生成候选", w, h)
	if _, ok := tC.AccessByRole(ui.RoleDialog, "生成记忆候选"); ok {
		t.Error("312 生成候选后弹层未关闭")
	}
	if len(memoryStoreFor(aC).Candidates()) != candBefore+1 {
		t.Errorf("312 生成候选后数量 = %d，期望 %d", len(memoryStoreFor(aC).Candidates()), candBefore+1)
	}
	nfCheckClean(t, tC)
	tC.Close()

	// 15 页供应商添加与编辑弹层。
	a15, t15 := nfMaxNew(t, 15)
	beforeProviders := len(a15.Demo().ModelProviders())
	nfScrollClickStep(t, t15, "添加供应商", ui.Point{X: w / 2, Y: 240}, w, h, 48)
	d15 := nfByRole(t, t15, ui.RoleDialog, "添加供应商", w, h)
	nfInside(t, "添加供应商弹层", d15.Bounds, w, h)
	for _, name := range []string{"取消", "校验", "添加"} {
		nfByRole(t, t15, ui.RoleButton, name, w, h)
	}
	for _, pair := range [][2]string{{"供应商名称", "312 放大供应商"}, {"接入地址", "http://127.0.0.1:9999/v1"}, {"默认模型", "Demo Model X"}} {
		f := nfFieldVisible(t, t15, ui.RoleTextField, pair[0], ui.Point{X: w / 2, Y: h / 2}, w, h, 36)
		t15.ClickAt(f.Bounds.Center())
		t15.Frame()
		t15.Type(pair[1])
	}
	nfClick(t, t15, "添加", w, h)
	if len(a15.Demo().ModelProviders()) != beforeProviders+1 {
		t.Errorf("312 添加供应商后数量 = %d，期望 %d", len(a15.Demo().ModelProviders()), beforeProviders+1)
	}
	nfScrollClickStep(t, t15, "配置 Anthropic", ui.Point{X: w / 2, Y: 240}, w, h, 48)
	d15e := nfByRole(t, t15, ui.RoleDialog, "配置供应商", w, h)
	nfInside(t, "配置供应商弹层", d15e.Bounds, w, h)
	nfClick(t, t15, "取消", w, h)
	nfCheckClean(t, t15)
	t15.Close()

	// 16 页节点添加、云端配置取消与监听操作。
	a16, t16 := nfMaxNew(t, 16)
	beforeHosts := len(p16StateOf(a16).hosts)
	nfScrollClickStep(t, t16, "添加节点", ui.Point{X: w / 2, Y: 110}, w, h, 48)
	d16 := nfByRole(t, t16, ui.RoleDialog, "添加节点", w, h)
	nfInside(t, "添加节点弹层", d16.Bounds, w, h)
	for _, name := range []string{"取消", "添加"} {
		nfByRole(t, t16, ui.RoleButton, name, w, h)
	}
	for _, pair := range [][2]string{{"节点名称", "mf-node"}, {"连接说明", "SSH 直连 · 放大测试"}} {
		f := nfFieldVisible(t, t16, ui.RoleTextField, pair[0], ui.Point{X: w / 2, Y: h / 2}, w, h, 36)
		t16.ClickAt(f.Bounds.Center())
		t16.Frame()
		t16.Type(pair[1])
	}
	nfClick(t, t16, "添加", w, h)
	if len(p16StateOf(a16).hosts) != beforeHosts+1 {
		t.Errorf("312 添加节点后主机数量 = %d，期望 %d", len(p16StateOf(a16).hosts), beforeHosts+1)
	}
	nfScrollClickStep(t, t16, "配置", ui.Point{X: w / 2, Y: h / 2}, w, h, 48)
	d16c := nfByRole(t, t16, ui.RoleDialog, "配置云端常驻节点", w, h)
	nfInside(t, "云端常驻节点弹层", d16c.Bounds, w, h)
	nfClick(t, t16, "取消", w, h)
	nfScrollClickStep(t, t16, "暂停监听", ui.Point{X: w / 2, Y: h / 2}, w, h, 48)
	proj := p16StateOf(a16).selectedEventProject()
	if proj == nil || !a16.Demo().ProjectListenerPaused(proj.ID) {
		t.Error("312 暂停监听未生效")
	}
	nfClick(t, t16, "恢复监听", w, h)
	nfScrollClickStep(t, t16, "模拟 GitHub 事件", ui.Point{X: w / 2, Y: h / 2}, w, h, 48)
	if len(p16StateOf(a16).events) == 0 {
		t.Error("312 模拟事件未生成")
	}
	nfCheckClean(t, t16)
	t16.Close()

	// 12 页示例目录弹层完整边界与真实关闭。
	a12, t12 := nfMaxNew(t, 12)
	st12 := p12StateOf(a12)
	st12.dirViewPath.Set("owner/RoamBlocks")
	st12.dirViewOpen.Set(true)
	t12.Frame()
	t12.Frame()
	d12 := nfByRole(t, t12, ui.RoleDialog, "示例项目目录", w, h)
	nfInside(t, "示例项目目录弹层", d12.Bounds, w, h)
	for _, name := range []string{"关闭目录弹层", "在文件页查看（示例）", "关闭"} {
		nfByRole(t, t12, ui.RoleButton, name, w, h)
	}
	nfClick(t, t12, "关闭", w, h)
	if st12.dirViewOpen.Peek() {
		t.Error("312 关闭示例项目目录弹层未生效")
	}
	nfCheckClean(t, t12)
	t12.Close()
}

// TestNarrowMaxFontZoom312WorkbenchAndTaskOps 联测特大字与 125% 缩放后
// 312×384 等效内容区的任务操作、主聊天预算提醒、第 18 页三态与真实点击。
func TestNarrowMaxFontZoom312WorkbenchAndTaskOps(t *testing.T) {
	const w, h = 390, 480
	// 11 页新流程任务操作、编辑与取消弹层。
	t.Cleanup(appearanceResetActive)
	a := NewApp()
	task := usageTask(t, a.Demo(), "312 放大任务操作", ContactBotID, SessionDev)
	a.Demo().OpenTask(task.ID)
	st := appearanceFor(a)
	st.SetFontPercent(125)
	st.SetZoomPercent(125)
	a.startAt(11)
	tt := ui.NewTesterWith(a.View, w, h, ui.TesterOptions{Now: time.Date(2026, 12, 31, 19, 31, 0, 0, time.Local)})
	defer tt.Close()
	tt.Frame()
	tt.Frame()
	for _, name := range []string{"退回修改", "验收结案"} {
		nfByRole(t, tt, ui.RoleButton, name, w, h)
	}
	nfScrollClickStep(t, tt, "编辑任务", ui.Point{X: w / 2, Y: 200}, w, h, 48)
	editDlg := nfByRole(t, tt, ui.RoleDialog, "编辑任务 "+task.ID, w, h)
	nfInside(t, "编辑任务弹层", editDlg.Bounds, w, h)
	nfByRole(t, tt, ui.RoleButton, "保存任务", w, h)
	nfByRole(t, tt, ui.RoleButton, "取消编辑", w, h)
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	tt.Frame()
	nfScrollClickStep(t, tt, "开始执行", ui.Point{X: w / 2, Y: 200}, w, h, 48)
	if task.Status != TaskDoing {
		t.Errorf("312 开始执行状态 = %q", task.Status)
	}
	nfScrollClickStep(t, tt, "暂停任务", ui.Point{X: w / 2, Y: 200}, w, h, 48)
	if task.Status != TaskPaused {
		t.Errorf("312 暂停状态 = %q", task.Status)
	}
	nfScrollClickStep(t, tt, "恢复任务", ui.Point{X: w / 2, Y: 200}, w, h, 48)
	if task.Status != TaskDoing {
		t.Errorf("312 恢复状态 = %q", task.Status)
	}
	nfScrollClickStep(t, tt, "取消任务", ui.Point{X: w / 2, Y: 200}, w, h, 48)
	nfByRole(t, tt, ui.RoleButton, "确认取消任务", w, h)
	nfByRole(t, tt, ui.RoleButton, "取消", w, h)
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	tt.Scroll(ui.Point{X: w / 2, Y: 200}, 0, -3000)
	tt.Frame()
	nfClick(t, tt, "退回修改", w, h)
	nfByRole(t, tt, ui.RoleButton, "确认退回", w, h)
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	nfCheckClean(t, tt)

	// 01 页预算提醒真实点击进入第 15 页。
	a1, t1 := nfMaxNew(t, 1)
	if err := a1.Demo().SetMonthlyBudgetTokens(10_000_000); err != nil {
		t.Fatal(err)
	}
	t1.Frame()
	t1.Frame()
	var rem ui.AccessInfo
	foundRem := false
	for _, node := range t1.AccessAll() {
		if strings.HasPrefix(node.Name, "用量提醒：") {
			rem, foundRem = node, true
			break
		}
	}
	if !foundRem {
		t.Fatal("312 预算提醒缺失")
	}
	nfInside(t, "312 预算提醒", rem.Bounds, w, h)
	if rem.Bounds.Y+rem.Bounds.H > 65 {
		t.Errorf("312 预算提醒不在顶栏：%+v", rem.Bounds)
	}
	t1.ClickAt(rem.Bounds.Center())
	t1.Frame()
	t1.Frame()
	if a1.Page() != 15 {
		t.Errorf("312 点击预算提醒后 page=%d，期望 15", a1.Page())
	}
	t1.Close()

	// 18 页窄窗对话、抽屉与详情在放大偏好下完整可达并真实操作。
	a18, t18 := nfMaxNew(t, 18)
	for _, name := range []string{"打开侧栏", "打开看板", "发送"} {
		nfByRole(t, t18, ui.RoleButton, name, w, h)
	}
	nfClickRole(t, t18, ui.RoleButton, "切换状态：抽屉", w, h)
	if drawer, ok := t18.Find("会话抽屉"); ok {
		nfInside(t, "第18页会话抽屉", drawer, w, h)
	}
	search18 := nfByRole(t, t18, ui.RoleTextField, "搜索会话或任务", w, h)
	t18.ClickAt(search18.Bounds.Center())
	t18.Frame()
	t18.Type("审查")
	t18.Frame()
	if !t18.HasExactText("独立审查 · #14") || t18.HasExactText("统筹") {
		t.Errorf("312 第18页抽屉搜索过滤不符：%q", t18.Texts())
	}
	nfClickRole(t, t18, ui.RoleButton, "切换状态：详情", w, h)
	for _, name := range []string{"返回看板", "更多", "退回修改", "验收结案"} {
		info, ok := t18.AccessByRole(ui.RoleButton, name)
		if !ok {
			t.Fatalf("312 第18页详情缺少 %q", name)
		}
		nfInside(t, "第18页详情 "+name, info.Bounds, w, h)
	}
	beforeRound := a18.Demo().Task(p18TaskID).Round
	nfScrollClickStep(t, t18, "退回修改", ui.Point{X: w / 2, Y: 300}, w, h, 36)
	if got := a18.Demo().Task(p18TaskID).Round; got != beforeRound+1 {
		t.Errorf("312 第18页退回修改轮次 = %d，期望 %d", got, beforeRound+1)
	}
	nfCheckClean(t, t18)
	t18.Close()
}

func nfScrollUntilRole(t *testing.T, tt *ui.Tester, role ui.AccessRole, name string, center ui.Point, w, h, dy float32) ui.AccessInfo {
	t.Helper()
	for i := 0; i < 80; i++ {
		if info, ok := tt.AccessByRole(role, name); ok && info.Bounds.W > 0 && info.Bounds.H > 0 {
			nfInside(t, name, info.Bounds, w, h)
			return info
		}
		tt.Scroll(center, 0, dy)
		tt.Frame()
	}
	t.Fatalf("滚动后找不到角色 %v %q；当前文字 %q", role, name, tt.Texts())
	return ui.AccessInfo{}
}

func nfAssertNoHorizontalOverflow(t *testing.T, tt *ui.Tester, what string, w, h float32) {
	t.Helper()
	for _, info := range tt.AccessAll() {
		switch info.Role {
		case ui.RoleButton, ui.RoleTextField, ui.RoleComboBox, ui.RolePopUpButton, ui.RoleSwitch, ui.RoleRadio:
		default:
			continue
		}
		r := info.Bounds
		if r.W <= 0 || r.H <= 0 {
			continue
		}
		if r.X < -0.6 || r.X+r.W > w+0.6 || r.Y < -0.6 || r.Y+r.H > h+0.6 {
			t.Errorf("%s 控件越界：%v %q %+v", what, info.Role, info.Name, r)
		}
	}
}

// TestNarrowP12BotSettingsMaxFontZoomAnd390 回归第 12 页 Bot 设置在
// 390×480 标准与特大字号 125% + 界面缩放 125% 两种配置下的窄窗真实矩形、
// 鼠标点击、说明文字宽度、弹层完整边界、多目录、角色会话与保存区。
func TestNarrowP12BotSettingsMaxFontZoomAnd390(t *testing.T) {
	const w, h = 390, 480
	for _, tc := range []struct {
		name string
		max  bool
	}{
		{"390标准", false},
		{"特大125缩放125", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Cleanup(appearanceResetActive)
			a := NewApp()
			if tc.max {
				st := appearanceFor(a)
				st.SetFontPercent(125)
				st.SetZoomPercent(125)
			}
			a.startAt(1)
			tt := ui.NewTesterWith(a.View, w, h, ui.TesterOptions{Now: time.Date(2026, 12, 31, 19, 31, 0, 0, time.Local)})
			t.Cleanup(tt.Close)
			tt.Frame()
			tt.Frame()
			// 真实路径：抽屉右键 Bot → Bot 设置。
			nfClickRole(t, tt, ui.RoleButton, "打开导航菜单", w, h)
			botRow := nfByRole(t, tt, ui.RoleButton, "RoamBlocks 工程 Bot", w, h)
			tt.RightClickAt(botRow.Bounds.Center())
			tt.Frame()
			tt.Frame()
			menuItem, ok := tt.AccessNamed("Bot 设置")
			if !ok {
				t.Fatalf("右键菜单缺少 Bot 设置：%q", tt.Texts())
			}
			nfInside(t, "Bot 设置菜单项", menuItem.Bounds, w, h)
			if err := tt.Click("Bot 设置"); err != nil {
				t.Fatalf("点击 Bot 设置菜单项失败：%v", err)
			}
			tt.Frame()
			tt.Frame()
			if a.Page() != 12 {
				t.Fatalf("Bot 设置未进入第 12 页：page=%d", a.Page())
			}
			if _, open := tt.AccessByRole(ui.RoleMenu, "Bot 右键菜单"); open {
				t.Error("进入 Bot 设置后右键菜单未关闭")
			}
			// 顶部保存区。
			topSave := nfByRole(t, tt, ui.RoleButton, "保存配置", w, h)
			if topSave.Bounds.W < 100 {
				t.Errorf("顶部保存按钮宽度异常：%+v", topSave.Bounds)
			}
			nfAssertNoHorizontalOverflow(t, tt, "初始", w, h)

			center := ui.Point{X: w / 2, Y: 220}
			// 行标题和说明不再被挤空。
			titleName := nfScrollUntilRole(t, tt, ui.RoleText, "Bot 名称", center, w, h, 36)
			if titleName.Bounds.W < 40 {
				t.Errorf("Bot 名称标题宽度 = %g", titleName.Bounds.W)
			}
			descName := nfScrollUntilStep(t, tt, "用于直聊与任务归属标识", center, w, h, 36)
			if descName.Bounds.W < 140 {
				t.Errorf("Bot 名称说明被挤掉：%+v", descName.Bounds)
			}
			nameField := nfScrollUntilRole(t, tt, ui.RoleTextField, "Bot 名称", center, w, h, 36)
			nfInside(t, "Bot 名称输入", nameField.Bounds, w, h)
			descDir := nfScrollUntilStep(t, tt, "仅可见并操作所选仓库目录", center, w, h, 36)
			if descDir.Bounds.W < 140 {
				t.Errorf("目录说明被挤掉：%+v", descDir.Bounds)
			}
			// 选择目录弹层完整边界与真实选择。
			pickDir := nfScrollUntilRole(t, tt, ui.RoleButton, "选择目录", center, w, h, 36)
			tt.ClickAt(pickDir.Bounds.Center())
			tt.Frame()
			tt.Frame()
			dirPopup := nfByRole(t, tt, ui.RolePopup, "选择示例项目目录", w, h)
			nfInside(t, "选择示例项目目录弹层", dirPopup.Bounds, w, h)
			optDir := nfScrollUntilRole(t, tt, ui.RoleButton, "owner/mio-docs", center, w, h, 0)
			tt.ClickAt(optDir.Bounds.Center())
			tt.Frame()
			tt.Frame()
			if got := p12StateOf(a).dir.Peek(); got != "owner/mio-docs" {
				t.Errorf("真实选择目录后草稿 = %q", got)
			}
			if got := p12AccessNamedField(t, tt, "示例项目目录").Value; got != "owner/mio-docs" {
				t.Errorf("选择目录后输入框 = %q", got)
			}

			// 添加目录弹层：示例目录、移除、自定义目录与添加到列表。
			addDir := nfScrollUntilRole(t, tt, ui.RoleButton, "添加目录", center, w, h, 36)
			tt.ClickAt(addDir.Bounds.Center())
			tt.Frame()
			tt.Frame()
			addPopup := nfByRole(t, tt, ui.RolePopup, "添加获准目录", w, h)
			nfInside(t, "添加获准目录弹层", addPopup.Bounds, w, h)
			sampleOpt, ok := tt.AccessByRole(ui.RoleButton, "owner/RoamBlocks-web")
			if !ok {
				t.Fatalf("添加目录弹层缺少示例目录：%q", tt.Texts())
			}
			nfInside(t, "示例目录项", sampleOpt.Bounds, w, h)
			tt.ClickAt(sampleOpt.Bounds.Center())
			tt.Frame()
			tt.Frame()
			if !dirListHas(p12StateOf(a).extraDirs.Peek(), "owner/RoamBlocks-web") {
				t.Errorf("添加示例目录失败：%v", p12StateOf(a).extraDirs.Peek())
			}
			descExtra := nfScrollUntilStep(t, tt, "同一 Bot 可管理多个本地模拟目录", center, w, h, 36)
			if descExtra.Bounds.W < 140 {
				t.Errorf("多目录说明被挤掉：%+v", descExtra.Bounds)
			}
			extraText := nfScrollUntilStep(t, tt, "owner/RoamBlocks-web", center, w, h, 36)
			nfInside(t, "已添加目录文本", extraText.Bounds, w, h)
			removeBtn := nfScrollUntilRole(t, tt, ui.RoleButton, "移除目录 owner/RoamBlocks-web", center, w, h, 36)
			tt.ClickAt(removeBtn.Bounds.Center())
			tt.Frame()
			tt.Frame()
			if dirListHas(p12StateOf(a).extraDirs.Peek(), "owner/RoamBlocks-web") {
				t.Error("移除目录按钮未移除示例目录")
			}
			// 重新打开添加目录，滚动到自定义目录并真实输入添加。
			addDir = nfScrollUntilRole(t, tt, ui.RoleButton, "添加目录", center, w, h, 36)
			tt.ClickAt(addDir.Bounds.Center())
			tt.Frame()
			tt.Frame()
			addPopup = nfByRole(t, tt, ui.RolePopup, "添加获准目录", w, h)
			nfInside(t, "添加获准目录弹层2", addPopup.Bounds, w, h)
			customIn := nfByRole(t, tt, ui.RoleTextField, "自定义目录", w, h)
			tt.ClickAt(customIn.Bounds.Center())
			tt.Frame()
			tt.Type("owner/custom-demo")
			addCustom := nfByRole(t, tt, ui.RoleButton, "添加到列表", w, h)
			tt.ClickAt(addCustom.Bounds.Center())
			tt.Frame()
			tt.Frame()
			if !dirListHas(p12StateOf(a).extraDirs.Peek(), "owner/custom-demo") {
				t.Errorf("自定义目录未添加：%v", p12StateOf(a).extraDirs.Peek())
			}
			extraCustom := nfScrollUntilStep(t, tt, "owner/custom-demo", center, w, h, 36)
			nfInside(t, "自定义目录文本", extraCustom.Bounds, w, h)

			// 默认模型与推理档位：完整矩形、弹层与真实选择。
			modelBtn := nfScrollUntilRole(t, tt, ui.RolePopUpButton, "默认模型", center, w, h, 36)
			if modelBtn.Bounds.W < 180 {
				t.Errorf("窄窗默认模型选择器过窄：%+v", modelBtn.Bounds)
			}
			tt.ClickAt(modelBtn.Bounds.Center())
			tt.Frame()
			tt.Frame()
			modelOpt, ok := tt.AccessNamed("GPT-5")
			if !ok {
				t.Fatalf("默认模型下拉缺少 GPT-5：%q", tt.Texts())
			}
			nfInside(t, "模型选项 GPT-5", modelOpt.Bounds, w, h)
			tt.ClickAt(modelOpt.Bounds.Center())
			tt.Frame()
			tt.Frame()
			if got := p12StateOf(a).model.Peek(); got != "GPT-5" {
				t.Errorf("选择模型后草稿 = %q", got)
			}
			effortBtn := nfScrollUntilRole(t, tt, ui.RolePopUpButton, "默认推理档位", center, w, h, 36)
			tt.ClickAt(effortBtn.Bounds.Center())
			tt.Frame()
			tt.Frame()
			effortOpt, ok := tt.AccessNamed("最大")
			if !ok {
				t.Fatalf("推理档位下拉缺少最大：%q", tt.Texts())
			}
			nfInside(t, "推理档位 最大", effortOpt.Bounds, w, h)
			tt.ClickAt(effortOpt.Bounds.Center())
			tt.Frame()
			tt.Frame()
			if got := p12StateOf(a).effort.Peek(); got != "max" {
				t.Errorf("选择推理档位后草稿 = %q", got)
			}
			nfAssertNoHorizontalOverflow(t, tt, "模型档位选择后", w, h)

			// 保存区：顶部保存真实点击并核对保存值和提示。
			tt.Scroll(center, 0, -3000)
			tt.Frame()
			topSave = nfByRole(t, tt, ui.RoleButton, "保存配置", w, h)
			tt.ClickAt(topSave.Bounds.Center())
			tt.Frame()
			tt.Frame()
			notice := nfScrollUntilStep(t, tt, "已保存到本地示例：侧栏与标签已同步。", center, w, h, 0)
			nfInside(t, "保存提示", notice.Bounds, w, h)
			if dirs := a.Demo().ProjectDirs(ContactBotID); !dirListEqual(dirs, []string{"owner/mio-docs", "owner/custom-demo"}) {
				t.Errorf("保存后的多目录 = %v", dirs)
			}
			rc, ok := a.Demo().ProjectRole(ContactBotID, RoleMain)
			if !ok || rc.Model != "GPT-5" || rc.Effort != "max" {
				t.Errorf("保存后的默认模型与档位 = %+v ok=%v", rc, ok)
			}
			// 底部保存区完整边界与真实点击。
			cancelBtn := nfScrollUntilRole(t, tt, ui.RoleButton, "取消", center, w, h, 36)
			nfInside(t, "底部取消按钮", cancelBtn.Bounds, w, h)
			saveBtns := nfScrollUntilNamedRoleButton(t, tt, "保存配置", center, w, h, 36)
			if saveBtns.Bounds.W < 100 {
				t.Errorf("底部保存按钮宽度异常：%+v", saveBtns.Bounds)
			}
			tt.ClickAt(saveBtns.Bounds.Center())
			tt.Frame()
			tt.Frame()
			if a.Page() != 12 {
				t.Fatalf("点击底部保存配置后离开第 12 页：page=%d", a.Page())
			}
			nfAssertNoHorizontalOverflow(t, tt, "底部保存区", w, h)

			// 会话与角色行：说明不被挤掉，三个按钮真实可点；点击新建独立审查。
			descRole := nfScrollUntilStep(t, tt, "新建统筹、执行或独立审查会话并立即进入", center, w, h, 36)
			if descRole.Bounds.W < 140 {
				t.Errorf("角色会话说明被挤掉：%+v", descRole.Bounds)
			}
			for _, btnName := range []string{"新建统筹会话", "新建执行会话", "新建独立审查"} {
				btn := nfScrollUntilRole(t, tt, ui.RoleButton, btnName, center, w, h, 36)
				if btn.Bounds.H < 40 {
					t.Errorf("角色按钮 %s 高度不足：%+v", btnName, btn.Bounds)
				}
			}
			reviewBefore := len(a.Demo().Sessions)
			reviewBtn := nfScrollUntilRole(t, tt, ui.RoleButton, "新建独立审查", center, w, h, 36)
			tt.ClickAt(reviewBtn.Bounds.Center())
			tt.Frame()
			tt.Frame()
			if a.Page() != 3 {
				t.Errorf("点击新建独立审查后 page=%d，期望 3", a.Page())
			}
			if sess := a.Demo().Session(a.CurrentSessionID()); sess == nil || sess.Role != RoleReviewer {
				t.Errorf("新建独立审查会话角色不符：%+v", sess)
			}
			if len(a.Demo().Sessions) <= reviewBefore {
				t.Error("新建独立审查未创建会话")
			}
			nfCheckClean(t, tt)
		})
	}
}

func p12AccessNamedField(t *testing.T, tt *ui.Tester, name string) ui.AccessInfo {
	t.Helper()
	info, ok := tt.AccessByRole(ui.RoleTextField, name)
	if !ok {
		t.Fatalf("找不到输入框 %q：%q", name, tt.Texts())
	}
	return info
}

// nfScrollUntilNamedRoleButton 找到可见的指定名称按钮（如底部保存按钮）。
func nfScrollUntilNamedRoleButton(t *testing.T, tt *ui.Tester, name string, center ui.Point, w, h, dy float32) ui.AccessInfo {
	t.Helper()
	for i := 0; i < 80; i++ {
		for _, info := range tt.AccessAll() {
			if info.Role == ui.RoleButton && info.Name == name && info.Bounds.W > 0 && info.Bounds.H > 0 {
				nfInside(t, name, info.Bounds, w, h)
				return info
			}
		}
		tt.Scroll(center, 0, dy)
		tt.Frame()
	}
	t.Fatalf("滚动后找不到可见按钮 %q", name)
	return ui.AccessInfo{}
}

// TestNarrowPage18SharedSendAttachmentRestartOfflineDedupe 回归第 18 页通过
// 日常共享提交链路发送：跨页草稿与待发附件经重启进入三态样例后仍可见，
// 停用/离线/生成中不丢草稿或附件，重连后按请求去重只发一次，附件随消息
// 写入并在发送后清除，用量只加一笔，回复为共享场景化流式回复。
func TestNarrowPage18SharedSendAttachmentRestartOfflineDedupe(t *testing.T) {
	const w, h = 390, 480
	path := filepath.Join(t.TempDir(), "issue149-shared-send.json")
	a1, st1 := wsTestAttach(t, path)
	a1.startAt(1)
	tt1 := ui.NewTesterWith(a1.View, w, h, ui.TesterOptions{Now: time.Date(2026, 12, 31, 19, 31, 0, 0, time.Local)})
	tt1.Frame()
	tt1.Frame()
	if err := tt1.Focus("消息"); err != nil {
		t.Fatal(err)
	}
	tt1.Type("联动检查当前附件")
	attach, ok := tt1.AccessNamed("添加附件")
	if !ok {
		t.Fatalf("未找到添加附件：%q", tt1.Texts())
	}
	nfInside(t, "添加附件", attach.Bounds, w, h)
	tt1.ClickAt(attach.Bounds.Center())
	tt1.Frame()
	tt1.Frame()
	sample := "截图 · 1440×900.png"
	item, ok := tt1.AccessByRole(ui.RoleMenuItem, sample)
	if !ok {
		item, ok = tt1.AccessNamed(sample)
	}
	if !ok {
		t.Fatalf("附件菜单缺少 %q：%q", sample, tt1.Texts())
	}
	nfInside(t, "截图附件菜单项", item.Bounds, w, h)
	tt1.ClickAt(item.Bounds.Center())
	tt1.Frame()
	tt1.Frame()
	ws1 := sessionWorkspaceFor(a1)
	if atts := ws1.Attachments(SessionMioMain); len(atts) != 1 || atts[0].Name != sample {
		t.Fatalf("添加截图后待发附件 = %+v", atts)
	}
	if got := a1.Demo().Draft(SessionMioMain); got != "联动检查当前附件" {
		t.Fatalf("添加附件后草稿 = %q", got)
	}
	if err := st1.Flush(); err != nil {
		t.Fatalf("flush workspace: %v", err)
	}
	nfCheckClean(t, tt1)
	tt1.Close()

	// 同档重启并带 -page 18 语义进入三态样例，共享草稿与待发附件仍在。
	a2, st2 := wsTestAttach(t, path)
	a2.startAt(18)
	tt2 := ui.NewTesterWith(a2.View, w, h, ui.TesterOptions{Now: time.Date(2026, 12, 31, 19, 31, 0, 0, time.Local)})
	t.Cleanup(tt2.Close)
	tt2.Frame()
	tt2.Frame()
	field, ok := tt2.AccessByRole(ui.RoleTextField, "发消息")
	if !ok || field.Value != "联动检查当前附件" {
		t.Fatalf("重启第 18 页草稿 = %+v ok=%v", field, ok)
	}
	chip, ok := tt2.AccessNamed(sample)
	if !ok {
		t.Fatalf("第 18 页未显示待发附件：%q", tt2.Texts())
	}
	nfInside(t, "第 18 页待发附件", chip.Bounds, w, h)
	if remove, ok := tt2.AccessByRole(ui.RoleButton, "移除附件 "+sample); !ok {
		t.Fatalf("第 18 页待发附件缺少移除按钮：%q", tt2.Texts())
	} else {
		nfInside(t, "移除待发附件", remove.Bounds, w, h)
	}
	ws2 := sessionWorkspaceFor(a2)
	if atts := ws2.Attachments(SessionMioMain); len(atts) != 1 || atts[0].Name != sample {
		t.Fatalf("重启后待发附件 = %+v", atts)
	}
	d := a2.Demo()
	sess := d.Session(SessionMioMain)
	if sess == nil {
		t.Fatal("mio-main session missing")
	}
	baseMsgs := len(sess.Messages)
	baseUsage := len(d.UsageRecords())

	sendAndFrame := func() {
		t.Helper()
		btn := nfByRole(t, tt2, ui.RoleButton, "发送", w, h)
		tt2.ClickAt(btn.Bounds.Center())
		tt2.Frame()
		tt2.Frame()
	}
	assertKept := func(stage string) {
		t.Helper()
		if len(sess.Messages) != baseMsgs {
			t.Errorf("%s：不应追加消息，当前 %d 条", stage, len(sess.Messages))
		}
		if got := d.Draft(SessionMioMain); got != "联动检查当前附件" {
			t.Errorf("%s：草稿丢失 = %q", stage, got)
		}
		if got := ws2.Attachments(SessionMioMain); len(got) != 1 || got[0].Name != sample {
			t.Errorf("%s：附件丢失 = %+v", stage, got)
		}
		if got := len(d.UsageRecords()); got != baseUsage {
			t.Errorf("%s：不应记账，用量条数 = %d", stage, got)
		}
	}

	// 停用指定模型：拒绝发送并保留草稿与附件。
	cfg, _ := d.ResolveSessionModel(SessionMioMain)
	if cfg.Model == "" {
		t.Fatal("会话未解析模型")
	}
	if err := d.SetModelDisabled(cfg.Model, true); err != nil {
		t.Fatal(err)
	}
	tt2.Frame()
	tt2.Frame()
	sendAndFrame()
	assertKept("模型停用")
	if err := d.SetModelDisabled(cfg.Model, false); err != nil {
		t.Fatal(err)
	}
	tt2.Frame()

	// 离线：重复点击发送都保留现场；重连后同一请求只发送一次。
	conn := connectionStoreFor(a2)
	if !conn.SimulateOffline() {
		t.Fatal("模拟断线失败")
	}
	tt2.Frame()
	tt2.Frame()
	sendAndFrame()
	sendAndFrame()
	assertKept("离线")
	if !conn.Reconnect() {
		t.Fatal("重连失败")
	}
	tt2.Frame()
	tt2.Frame()
	sendAndFrame()
	if len(sess.Messages) != baseMsgs+2 {
		t.Fatalf("重连发送后消息数 = %d，期望 %d", len(sess.Messages), baseMsgs+2)
	}
	user := sess.Messages[baseMsgs]
	if !user.FromUser || user.Origin != OriginUser || !strings.Contains(composerMessageText(user), "联动检查当前附件") {
		t.Fatalf("发送消息身份/正文不符：%+v text=%q", user, composerMessageText(user))
	}
	if len(user.Attachments) != 1 || user.Attachments[0].Name != sample {
		t.Fatalf("发送消息未带结构化附件：%+v", user.Attachments)
	}
	if got := ws2.Attachments(SessionMioMain); len(got) != 0 {
		t.Fatalf("发送后待发附件未清除：%+v", got)
	}
	if got := d.Draft(SessionMioMain); got != "" {
		t.Errorf("发送后共享草稿 = %q", got)
	}
	if got := p18StateOf(a2).narrow.draft.Peek(); got != "" {
		t.Errorf("发送后第 18 页草稿 = %q", got)
	}
	if got := len(d.UsageRecords()); got != baseUsage+1 {
		t.Errorf("发送后用量条数 = %d，期望 %d", got, baseUsage+1)
	}
	reply := sess.Messages[baseMsgs+1]
	if reply.Origin != OriginMock || reply.ReplyTo != user.ID || !reply.Streaming {
		t.Fatalf("共享流式回复不符：%+v", reply)
	}
	if !tt2.HasText("联动检查当前附件") {
		t.Error("第 18 页未显示刚发送的消息")
	}
	if _, ok := tt2.AccessByRole(ui.RoleButton, "移除附件 "+sample); ok {
		t.Error("发送后第 18 页仍显示待发附件移除按钮")
	}

	// 生成中：新草稿和新附件再次发送被拒绝并保留，待流式回复完成后才可发送。
	if err := tt2.Focus("发消息"); err != nil {
		t.Fatal(err)
	}
	tt2.Type("生成中草稿")
	if err := ws2.ToggleAttachment(SessionMioMain, ChatAttachment{Name: "guard.log", Meta: "18 KB"}); err != nil {
		t.Fatal(err)
	}
	tt2.Frame()
	tt2.Frame()
	if _, ok := tt2.AccessNamed("guard.log"); !ok {
		t.Fatalf("生成中新附加的待发附件未显示：%q", tt2.Texts())
	}
	beforeGenerating := len(sess.Messages)
	sendAndFrame()
	if len(sess.Messages) != beforeGenerating {
		t.Errorf("生成中不应追加消息，当前 %d 条", len(sess.Messages))
	}
	if got := d.Draft(SessionMioMain); got != "生成中草稿" {
		t.Errorf("生成中草稿丢失：%q", got)
	}
	if got := ws2.Attachments(SessionMioMain); len(got) != 1 || got[0].Name != "guard.log" {
		t.Errorf("生成中附件丢失：%+v", got)
	}
	tt2.Advance(3 * time.Second)
	tt2.Frame()
	tt2.Frame()
	if sess.Running || reply.Streaming {
		t.Fatalf("流式回复未结束：running=%v streaming=%v", sess.Running, reply.Streaming)
	}
	if text := strings.TrimSpace(composerMessageText(reply)); text == "" || strings.Contains(text, "（本地模拟回复）已收到，本期只演示本机交互") {
		t.Errorf("回复仍为旧固定文案或为空：%q", text)
	}
	if reply.ReplyTo != user.ID {
		t.Errorf("回复来源 = %q，期望 %q", reply.ReplyTo, user.ID)
	}
	sendAndFrame()
	if len(sess.Messages) != beforeGenerating+2 {
		t.Fatalf("流式完成后发送消息数 = %d，期望 %d", len(sess.Messages), beforeGenerating+2)
	}
	user2 := sess.Messages[beforeGenerating]
	if len(user2.Attachments) != 1 || user2.Attachments[0].Name != "guard.log" {
		t.Errorf("第二条消息附件 = %+v", user2.Attachments)
	}
	if got := ws2.Attachments(SessionMioMain); len(got) != 0 {
		t.Errorf("第二条发送后待发附件未清除：%+v", got)
	}
	if got := len(d.UsageRecords()); got != baseUsage+2 {
		t.Errorf("两次发送后用量条数 = %d，期望 %d", got, baseUsage+2)
	}
	tt2.Advance(3 * time.Second)
	tt2.Frame()
	tt2.Frame()
	nfCheckClean(t, tt2)

	// 关闭再重启：附件消息保留，已清空的待发附件不再复活。
	if err := st2.Flush(); err != nil {
		t.Fatalf("flush second workspace: %v", err)
	}
	tt2.Close()
	a3, st3 := wsTestAttach(t, path)
	if status := st3.Status(); status.LastError != "" || status.ReadOnly {
		t.Fatalf("重启工作台状态异常：%+v", status)
	}
	if got := sessionWorkspaceFor(a3).Attachments(SessionMioMain); len(got) != 0 {
		t.Errorf("重启后待发附件复活：%+v", got)
	}
	d3 := a3.Demo()
	if got := len(d3.UsageRecords()); got < baseUsage+2 {
		t.Errorf("重启后用量条数 = %d，期望至少 %d", got, baseUsage+2)
	}
	foundScreenshot, foundGuard := false, false
	for _, m := range d3.Session(SessionMioMain).Messages {
		if m == nil || len(m.Attachments) == 0 {
			continue
		}
		for _, at := range m.Attachments {
			if at.Name == sample && strings.Contains(composerMessageText(m), "联动检查当前附件") {
				foundScreenshot = true
			}
			if at.Name == "guard.log" && strings.Contains(composerMessageText(m), "生成中草稿") {
				foundGuard = true
			}
		}
	}
	if !foundScreenshot || !foundGuard {
		t.Errorf("重启后附件消息未完整保留：screenshot=%v guard=%v", foundScreenshot, foundGuard)
	}
}

// TestNarrowCapture149 在 MIO_CAPTURE_149 指定路径时输出原生脱敏实图：
// 390×480 第18页共享草稿与抽屉搜索（合成数据），用于 PR 说明。
func TestNarrowCapture149(t *testing.T) {
	out := strings.TrimSpace(os.Getenv("MIO_CAPTURE_149"))
	if out == "" {
		t.Skip("set MIO_CAPTURE_149=<path.png> to write the narrow workbench screenshot")
	}
	a, tt := nfNew(t, 18, 390, 480)
	if err := tt.Focus("发消息"); err != nil {
		t.Fatal(err)
	}
	tt.Type("帮我看下 #12 审查通过没，通过的话发我结论。")
	nfClickRole(t, tt, ui.RoleButton, "切换状态：抽屉", 390, 480)
	if err := tt.Focus("搜索会话或任务"); err != nil {
		t.Fatal(err)
	}
	tt.Type("审查")
	tt.Frame()
	tt.Advance(240 * time.Millisecond)
	tt.Frame()
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		t.Fatalf("create capture dir: %v", err)
	}
	f, err := os.Create(out)
	if err != nil {
		t.Fatalf("create capture: %v", err)
	}
	if err := png.Encode(f, tt.Image()); err != nil {
		f.Close()
		t.Fatalf("encode capture: %v", err)
	}
	if err := f.Close(); err != nil {
		t.Fatalf("close capture: %v", err)
	}
	nfCheckClean(t, tt)
	_ = a
}
