package main

// #145 窄窗交办弹层回归：390×480 窗口叠加 125% 界面缩放、特大字 125% 与
// 减弱动效后，弹层高度受窗口约束，内容区可滚动，错误提示与主操作固定在
// 弹层内可点击；覆盖草稿、空标题、多项目选择与只读项目反馈。

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func delegatePopoverInside(t *testing.T, name string, inner, outer ui.Rect) {
	t.Helper()
	if inner.W <= 0 || inner.H <= 0 {
		t.Fatalf("%s 无尺寸：%+v", name, inner)
	}
	if inner.X < outer.X-0.75 || inner.Y < outer.Y-0.75 ||
		inner.X+inner.W > outer.X+outer.W+0.75 || inner.Y+inner.H > outer.Y+outer.H+0.75 {
		t.Fatalf("%s 超出 %s：控件 %+v 外层 %+v", name, name, inner, outer)
	}
}

func delegatePopoverApp(t *testing.T) *App {
	t.Helper()
	a := appearanceTestApp(t)
	st := appearanceFor(a)
	st.SetFontPercent(125)
	st.SetZoomPercent(125)
	st.SetMotion(appearanceMotionReduced)
	return a
}

func delegatePopoverDialog(t *testing.T, tt *ui.Tester) ui.Rect {
	t.Helper()
	info, ok := tt.AccessByRole(ui.RoleDialog, "交办任务")
	if !ok {
		t.Fatalf("交办弹层未打开：%q", tt.Texts())
	}
	return info.UnclippedBounds
}

// delegatePopoverButtonBounds 返回按钮未裁剪的完整矩形，避免只检查中心或
// 被弹层裁掉右边缘的 Bounds。
func delegatePopoverButtonBounds(t *testing.T, tt *ui.Tester, label string) ui.Rect {
	t.Helper()
	info, ok := tt.AccessNamed(label)
	if !ok {
		t.Fatalf("找不到控件 %q；文字 %q", label, tt.Texts())
	}
	return info.UnclippedBounds
}

func TestDelegatePopoverNarrowMaxPrefsPinnedActions(t *testing.T) {
	a := delegatePopoverApp(t)
	d := a.Demo()
	d.SetDraft(SessionMioMain, "窄窗交办草稿")
	a.startAt(1)
	const w, h float32 = 390, 480
	tt := testerFor(t, a, w, h)
	tt.Frame()

	if err := tt.Click("交办任务"); err != nil {
		t.Fatalf("打开交办弹层：%v", err)
	}
	tt.Frame()
	window := ui.Rect{X: 0, Y: 0, W: w, H: h}
	dialog := delegatePopoverDialog(t, tt)
	delegateUIInside(t, "交办弹层", dialog, w, h)

	cancel := delegatePopoverButtonBounds(t, tt, "取消")
	confirm := delegatePopoverButtonBounds(t, tt, "确认交办")
	delegateUIInside(t, "取消按钮", cancel, w, h)
	delegateUIInside(t, "确认交办按钮", confirm, w, h)
	delegatePopoverInside(t, "取消按钮", cancel, dialog)
	delegatePopoverInside(t, "确认交办按钮", confirm, dialog)
	delegatePopoverInside(t, "取消按钮", cancel, window)
	delegatePopoverInside(t, "确认交办按钮", confirm, window)
	if delegateUIOverlap(cancel, confirm) {
		t.Fatalf("取消与确认交办按钮重叠：取消 %+v 确认 %+v", cancel, confirm)
	}
	if strings.TrimSpace(a.Demo().Draft(SessionMioMain)) != "窄窗交办草稿" {
		t.Fatalf("打开弹层改动了草稿：%q", a.Demo().Draft(SessionMioMain))
	}

	// 取消按钮真实可点并关闭弹层。
	if err := tt.Click("取消"); err != nil {
		t.Fatalf("点击取消：%v", err)
	}
	tt.Frame()
	if _, ok := tt.AccessByRole(ui.RoleDialog, "交办任务"); ok {
		t.Fatal("取消后交办弹层仍打开")
	}

	// 重新打开、选择项目并点击确认交办，创建任务后确认态按钮仍在窗口内。
	if err := tt.Click("交办任务"); err != nil {
		t.Fatalf("重新打开交办弹层：%v", err)
	}
	tt.Frame()
	if err := tt.Click("选择项目 RoamBlocks 工程 Bot"); err != nil {
		t.Fatalf("选择项目：%v", err)
	}
	tt.Frame()
	confirm = delegatePopoverButtonBounds(t, tt, "确认交办")
	delegateUIInside(t, "选择项目后的确认交办", confirm, w, h)
	if err := tt.Click("确认交办"); err != nil {
		t.Fatalf("点击确认交办：%v", err)
	}
	tt.Frame()
	if !tt.HasText("已交办任务 #22") {
		t.Fatalf("确认交办后缺少结果：%q", tt.Texts())
	}
	dialog = delegatePopoverDialog(t, tt)
	delegateUIInside(t, "交办结果弹层", dialog, w, h)
	for _, label := range []string{"后台推进一轮", "关闭", "打开交办任务 #22"} {
		r := delegatePopoverButtonBounds(t, tt, label)
		delegateUIInside(t, "交办结果 "+label, r, w, h)
		delegatePopoverInside(t, "交办结果 "+label, r, dialog)
	}
	advance := delegatePopoverButtonBounds(t, tt, "后台推进一轮")
	closeBtn := delegatePopoverButtonBounds(t, tt, "关闭")
	openBtn := delegatePopoverButtonBounds(t, tt, "打开交办任务 #22")
	if delegateUIOverlap(advance, closeBtn) || delegateUIOverlap(advance, openBtn) || delegateUIOverlap(closeBtn, openBtn) {
		t.Fatalf("交办结果按钮重叠：推进 %+v 关闭 %+v 打开 %+v", advance, closeBtn, openBtn)
	}
	if err := tt.Click("打开交办任务 #22"); err != nil {
		t.Fatalf("点击打开交办任务：%v", err)
	}
	tt.Frame()
	if a.Page() != 11 {
		t.Fatalf("打开交办任务后 page=%d，期望 11", a.Page())
	}
	if d.Task("#22") == nil {
		t.Fatal("确认交办未创建任务 #22")
	}
}

func TestDelegatePopoverMultiProjectReadOnlyAndEmptyTitle(t *testing.T) {
	a := delegatePopoverApp(t)
	d := a.Demo()
	docBot, err := d.CreateProject(DefaultProjectConfig("文档 Bot", "owner/docs"))
	if err != nil {
		t.Fatalf("创建文档项目：%v", err)
	}
	roCfg := DefaultProjectConfig("只读项目", "owner/readonly")
	roCfg.Permission = ProjectPermissionReadOnly
	roBot, err := d.CreateProject(roCfg)
	if err != nil {
		t.Fatalf("创建只读项目：%v", err)
	}
	if docBot == nil || roBot == nil {
		t.Fatal("创建项目返回空")
	}
	if got := len(d.ProjectBots()); got < 3 {
		t.Fatalf("可选项目数量 = %d，期望至少 3", got)
	}
	d.SetDraft(SessionMioMain, "多项目交办草稿")
	a.startAt(1)
	const w, h float32 = 390, 480
	tt := testerFor(t, a, w, h)
	tt.Frame()

	if err := tt.Click("交办任务"); err != nil {
		t.Fatalf("打开交办弹层：%v", err)
	}
	tt.Frame()
	dialog := delegatePopoverDialog(t, tt)
	// 多项目列表可选：依次选择文档项目和只读项目。
	if _, ok := tt.AccessNamed("选择项目 文档 Bot"); !ok {
		t.Fatalf("多项目列表缺少文档 Bot：%q", tt.Texts())
	}
	if err := tt.Click("选择项目 文档 Bot"); err != nil {
		t.Fatalf("选择文档 Bot：%v", err)
	}
	tt.Frame()
	if list, ok := tt.Find("交办项目列表"); ok {
		tt.Scroll(ui.Point{X: list.X + list.W/2, Y: list.Y + list.H/2}, 0, 160)
		tt.Frame()
	}
	if err := tt.Click("选择项目 只读项目"); err != nil {
		t.Fatalf("选择只读项目：%v", err)
	}
	tt.Frame()
	tasksBefore := len(d.Tasks)
	if err := tt.Click("确认交办"); err != nil {
		t.Fatalf("提交只读项目：%v", err)
	}
	tt.Frame()
	const roErr = "项目仅允许只读，不能交办需要改动的模拟任务"
	if !tt.HasExactText(roErr) {
		t.Fatalf("只读反馈缺失：%q", tt.Texts())
	}
	errRect, ok := tt.Find(roErr)
	if !ok {
		t.Fatalf("找不到只读反馈位置")
	}
	delegateUIInside(t, "只读反馈", errRect, w, h)
	delegatePopoverInside(t, "只读反馈", errRect, dialog)
	if len(d.Tasks) != tasksBefore {
		t.Fatalf("只读项目创建了任务：%d -> %d", tasksBefore, len(d.Tasks))
	}
	// 只读反馈出现后按钮仍在弹层和窗口内。
	cancel := delegatePopoverButtonBounds(t, tt, "取消")
	confirm := delegatePopoverButtonBounds(t, tt, "确认交办")
	delegatePopoverInside(t, "只读后取消按钮", cancel, dialog)
	delegatePopoverInside(t, "只读后确认按钮", confirm, dialog)
	delegateUIInside(t, "只读后取消按钮", cancel, w, h)
	delegateUIInside(t, "只读后确认按钮", confirm, w, h)

	// 滚动内容区让被压缩的标题输入框进入视野，清空标题后确认禁用。
	tt.Scroll(ui.Point{X: 200, Y: 60}, 0, 400)
	tt.Frame()
	if err := tt.Focus("交办标题"); err != nil {
		t.Fatalf("滚动后聚焦标题输入：%v；可访问 %q", err, tt.Texts())
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Key(0, ui.KeyBackspace)
	tt.Frame()
	if got := strings.TrimSpace(delegateUIFor(a).title.Peek()); got != "" {
		t.Fatalf("清空后标题 = %q", got)
	}
	if info, ok := tt.AccessByRole(ui.RoleButton, "确认交办"); !ok || !info.Disabled {
		t.Fatalf("空标题时确认交办应禁用：%+v ok=%v", info, ok)
	}
	// 滚动后取消与确认按钮仍固定在弹层内并可取消。
	tt.Scroll(ui.Point{X: 200, Y: 140}, 0, 400)
	tt.Frame()
	cancel = delegatePopoverButtonBounds(t, tt, "取消")
	confirm = delegatePopoverButtonBounds(t, tt, "确认交办")
	delegatePopoverInside(t, "滚动后取消按钮", cancel, dialog)
	delegatePopoverInside(t, "滚动后确认按钮", confirm, dialog)
	if err := tt.Click("取消"); err != nil {
		t.Fatalf("滚动后点击取消：%v", err)
	}
	tt.Frame()
	if _, ok := tt.AccessByRole(ui.RoleDialog, "交办任务"); ok {
		t.Fatal("取消后弹层仍打开")
	}

	// 空草稿打开时同样保持弹层在窗口内，可取消。
	d.SetDraft(SessionMioMain, "")
	if err := tt.Click("交办任务"); err != nil {
		t.Fatalf("空草稿打开交办弹层：%v", err)
	}
	tt.Frame()
	dialog = delegatePopoverDialog(t, tt)
	cancel = delegatePopoverButtonBounds(t, tt, "取消")
	confirm = delegatePopoverButtonBounds(t, tt, "确认交办")
	delegatePopoverInside(t, "空草稿取消按钮", cancel, dialog)
	delegatePopoverInside(t, "空草稿确认按钮", confirm, dialog)
	delegateUIInside(t, "空草稿取消按钮", cancel, w, h)
	delegateUIInside(t, "空草稿确认按钮", confirm, w, h)
	if err := tt.Click("取消"); err != nil {
		t.Fatalf("空草稿点击取消：%v", err)
	}
	tt.Frame()
	checkViewClean(t, tt)
}
