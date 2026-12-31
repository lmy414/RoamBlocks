package main

// #68 · 页面 14 · 更新与审批队列.
//
// 还原 design/mio-ui/screens/14-updates-approvals/14-Updates-Approvals.html（v12
// 定稿，深色页面）：版本标题与唯一主操作、本版变更摘要、已保留的历史快照与就地
// 回退确认、以及右栏「待批事项」队列。
//
// 页面只画主卡片里顶栏（#62，高 52）以下的内容，右栏由 registerPanel 注册并自绘
// 标题（#62 的右栏工具标签只覆盖 01、02、05、08、09、10、17）。页面里的版本、快照
// 和审批全部来自本地演示状态 a.Demo()（#60）：升级、回退和批准只改内存里的演示
// 状态，不安装、不回退真实插件、不热更新、不发送数据，也不读写磁盘；重启后按定稿
// 默认值恢复。
//
// 批准与拒绝对 hot-update-14 与 03、18 页共用同一条 Approval 记录，任何一页处理
// 后其余页读到的都是同一份结果。

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	p14Page  = 14
	p14Title = "更新与审批队列"

	// 版式尺寸取自定稿 CSS（14-Updates-Approvals.html）。
	p14DocWidth      = 720 // .doc-wrap max-width
	p14HeadPadV      = 18  // .page-head padding-top
	p14HeadPadBottom = 14  // .page-head padding-bottom
	p14HeadPadH      = 28  // .page-head 与 .page-scroll 左右内边距
	p14ScrollPadTop  = 20  // .page-scroll padding-top
	p14ScrollPadBot  = 24  // .page-scroll padding-bottom
	p14DocGap        = 20  // .doc-wrap gap
	p14RowPadV       = 11  // 变更摘要行 padding-block（.st-row 的 11px 覆盖）
	p14ListPadV      = 14  // .snap-row 与 .ap-item 的 padding-block
	p14SnapGap       = 16  // .snap-row gap
	p14SnapReserve   = 130 // 快照区留白，避免确认卡遮住最后一屏内容
	p14PopWidth      = 276 // .pop-confirm width
	p14PopPad        = 14  // .pop-confirm padding
	p14PopRadius     = 10  // .pop-confirm radius
	p14PopBackground = "#1C1C20"
	p14PaneHeadH     = 52 // .rp-head height
	p14PaneBodyPadV  = 6  // .rp-body padding-block（padding: 6px 16px）
	p14PaneBodyPadH  = 16 // .rp-body 与 .rp-head 左右内边距
	p14PaneGap       = 14 // .rp-body gap
	p14WellPadV      = 10 // 就地展开的说明块内边距
	p14WellPadH      = 12
	p14WellGap       = 6
	p14SnapItemGap   = 8 // .ap-item gap
	p14HotUpdateKind = "hot-update"
	p14LineHeight    = 1.5 // 定稿 body 的 line-height，全页文字沿用
	p14NarrowMax     = 768 // 与外壳（#61 shellNarrowMax）一致的窄窗上限：外壳隐藏右栏
)

// p14State 是页面 14 自己的视图状态，按 App 存在 a.Local 里，切页重画后保留。
// 所有字段都不落盘、不联网。
type p14State struct {
	// confirm 是每个可回退快照的就地确认开关；ui.Popover 自己订阅它，
	// 只有被点开的那个版本会展开确认卡。
	confirm map[string]*ui.Signal[bool]
	// manifest 是当前展开「查看清单」的已归档快照版本，空表示都收起。
	manifest *ui.Signal[string]
	// detail 是当前展开「查看详情」的审批 id，空表示都收起。
	detail *ui.Signal[string]

	// focusApprovalID 与 revealApprovalSeq 供通知中心等入口按稳定审批 ID
	// 高亮并滚动到对应待批事项，同一次定位只滚动一次。
	focusApprovalID   *ui.Signal[string]
	revealApprovalSeq *ui.Signal[uint64]
	revealApprovalID  string
	revealedApproval  uint64
}

func init() {
	registerPage(p14Page, p14Title, p14DrawPage)
	registerPanel(p14Page, p14DrawPanel)
}

// p14StateFor 返回当前 App 的页面状态，第一次调用时建立。
func p14StateFor(a *App) *p14State {
	return a.Local("page14", func() any {
		return &p14State{
			confirm:           map[string]*ui.Signal[bool]{},
			manifest:          ui.NewSignal(""),
			detail:            ui.NewSignal(""),
			focusApprovalID:   ui.NewSignal(""),
			revealApprovalSeq: ui.NewSignal(uint64(0)),
		}
	}).(*p14State)
}

// confirmFor 返回某个版本的确认开关，第一次用到时建立。
func (st *p14State) confirmFor(version string) *ui.Signal[bool] {
	sig, ok := st.confirm[version]
	if !ok {
		sig = ui.NewSignal(false)
		st.confirm[version] = sig
	}
	return sig
}

// p14FocusApproval 按稳定审批 ID 选中一条待批事项并请求滚动到可见处；
// 审批不存在时返回 false，不改变页面。
func p14FocusApproval(a *App, approvalID string) bool {
	if a == nil || strings.TrimSpace(approvalID) == "" {
		return false
	}
	d := a.Demo()
	if d == nil || d.Approval(approvalID) == nil {
		return false
	}
	st := p14StateFor(a)
	if st.focusApprovalID == nil {
		st.focusApprovalID = ui.NewSignal("")
	}
	st.focusApprovalID.Set(approvalID)
	if st.revealApprovalSeq == nil {
		st.revealApprovalSeq = ui.NewSignal(uint64(0))
	}
	st.revealApprovalID = approvalID
	st.revealApprovalSeq.Set(st.revealApprovalSeq.Peek() + 1)
	return true
}

// p14ApprovalRevealPending reports whether this approval row should scroll into
// view once for the latest locate request.
func p14ApprovalRevealPending(st *p14State, approvalID string) bool {
	if st == nil || st.revealApprovalSeq == nil || st.revealApprovalID == "" || st.revealApprovalID != approvalID {
		return false
	}
	seq := st.revealApprovalSeq.Peek()
	if seq == 0 || seq == st.revealedApproval {
		return false
	}
	st.revealedApproval = seq
	return true
}

func p14WatchFocus(st *p14State) {
	if st == nil {
		return
	}
	if st.focusApprovalID != nil {
		_ = st.focusApprovalID.Get()
	}
	if st.revealApprovalSeq != nil {
		_ = st.revealApprovalSeq.Get()
	}
}

// p14DrawPage 画页面 14 在主卡片里的主体。它读演示版本号，所以演示状态的每次
// 写入都会让本页重画；路由切页时由外层 Dynamic 重画整页。
func p14DrawPage(a *App) {
	updateFlowBind(a)
	ui.Dynamic(func() {
		_ = a.DemoVersion().Get()
		p14WatchFocus(p14StateFor(a))
		p14Main(a)
	})
}

// p14DrawPanel 画页面 14 的右栏卡片：待批事项标题与队列。右栏内容自己订阅
// 演示版本号，演示状态变化时不必等整个窗口重画。
func p14DrawPanel(a *App) {
	updateFlowBind(a)
	ui.Dynamic(func() {
		_ = a.DemoVersion().Get()
		p14WatchFocus(p14StateFor(a))
		p14Panel(a)
	})
}

// p14Main 画主卡片正文：版本标题栏与可滚动的内容区。窗口不宽于 768 时（外壳隐藏
// 右栏）采用窄窗页头，并在版本列表后多画一段「待批事项」，让审批仍可从本页到达；
// 桌面宽度（> 768）的布局与定稿一致。
func p14Main(a *App) {
	const light = false // 01 为浅色，02–18 为深色
	p := palette(light)
	d := a.Demo()
	st := p14StateFor(a)
	narrow := ui.Current().Size().Get().Width <= p14NarrowMax
	ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
		p14PageHead(a, light, d, narrow)
		ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
			ui.Column().Style(
				s.Width(s.Fill), s.Padding(p14ScrollPadTop, p14HeadPadH, p14ScrollPadBot, p14HeadPadH),
				s.Direction(s.Vertical), s.Align(s.Center), s.Gap(p14DocGap),
			).Children(func() {
				p14Changelog(light, d, p)
				p14FlowStatus(d, light, p)
				p14Snapshots(a, d, st, light, p, narrow)
				if narrow {
					p14ApprovalsSection(a, light, p, d, st)
				}
			})
		})
	})
}

// p14PageHead 画 .page-head：左边版本标题与副标题，右边唯一的主操作。
// 没有可用版本时不画升级按钮，标题改成已是最新（由 Demo.UpdateHeadline 给出）。
// 窄窗下一行只放标题与按钮（放不下就折行），副标题单独占一行，不再被按钮遮住。
func p14PageHead(a *App, light bool, d *Demo, narrow bool) {
	p := palette(light)
	title, sub := d.UpdateHeadline()
	if narrow {
		ui.Column().Style(
			s.Width(s.Fill), s.NoShrink(true),
			s.Padding(p14HeadPadV, p14HeadPadH, p14HeadPadBottom, p14HeadPadH),
			s.Direction(s.Vertical), s.Gap(4), s.BorderWidth(0, 0, 1, 0), s.BorderColor(p.Line),
		).Children(func() {
			ui.Row().Style(
				s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween),
				s.Gap(12), s.Wrap(true),
			).Children(func() {
				p14HeadTitle(light, p, title)
				p14UpgradeAction(a, light, p, d)
			})
			ui.Text(sub).Style(p14Type(kitSizeCaption, s.Regular, p.Subtle))
		})
		return
	}
	ui.Row().Style(
		s.Width(s.Fill), s.NoShrink(true),
		s.Padding(p14HeadPadV, p14HeadPadH, p14HeadPadBottom, p14HeadPadH),
		s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(16),
		s.BorderWidth(0, 0, 1, 0), s.BorderColor(p.Line),
	).Children(func() {
		ui.Row().Style(s.Direction(s.Horizontal), s.Align(s.Baseline), s.Gap(10), s.MinWidth(0)).Children(func() {
			p14HeadTitle(light, p, title)
			ui.Text(sub).Style(p14Type(kitSizeCaption, s.Regular, p.Subtle))
		})
		p14UpgradeAction(a, light, p, d)
	})
}

// p14HeadTitle 是定稿的 .page-title：17px semibold、-0.02em 字距、墨色，等宽数字。
func p14HeadTitle(light bool, p Colors, title string) ui.Element {
	return ui.Text(title).Style(
		s.Font(kitFontSans), s.FontSize(kitFont(17)), s.FontWeight(s.Semibold), s.LineHeight(p14LineHeight),
		s.LetterSpacing(-0.34), s.TextColor(p.Ink), s.FontFeatures("tnum"), s.NoWrap(true),
	)
}

// p14UpgradeAction 是页头唯一的主操作；没有可用版本时不画。点击统一进入
// 审批后的模拟执行：执行中禁用防重复，失败后可重试。
func p14UpgradeAction(a *App, light bool, p Colors, d *Demo) {
	if d.Update.AvailableVersion == "" {
		return
	}
	flow := d.UpdateFlowState()
	if flow.Phase == UpdateFlowRejected {
		return
	}
	label := "升级并热更新"
	iconName := "download"
	onClick := func() { updateFlowApprove(a, UpdateApprovalID) }
	disabled := false
	switch flow.Phase {
	case UpdateFlowRunning:
		label = "模拟执行中…"
		iconName = "rotate-ccw"
		onClick = nil
		disabled = true
	case UpdateFlowFailed, UpdateFlowStale:
		label = "重试模拟执行"
		iconName = "rotate-ccw"
		onClick = func() { updateFlowRetry(a) }
	}
	el := kitButtonWith(light, kitBtnPrimary, label, onClick, func() {
		icon(iconName, 13, p.OnAccent())
		ui.Text(label)
	}).Style(s.Height(32), s.Padding(0, 14))
	if disabled {
		el.Disabled(true)
	}
}

// p14FlowStatus 在版本变更摘要后显示审批后的模拟执行结果；初始待批准不显示，
// 保持定稿首屏。
func p14FlowStatus(d *Demo, light bool, p Colors) {
	flow := d.UpdateFlowState()
	if flow.Phase == UpdateFlowIdle {
		return
	}
	text, tone := updateFlowStatus(d)
	if text == "" {
		return
	}
	ui.Column().Style(
		kitWellStyle(light), s.Width(s.Fill), s.MaxWidth(p14DocWidth),
		s.Padding(p14WellPadV, p14WellPadH), s.Direction(s.Vertical), s.Gap(p14WellGap),
	).Children(func() {
		ui.Row().Style(
			s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(7),
		).Children(func() {
			if flow.Phase == UpdateFlowRunning {
				kitSpinRing()
			} else {
				kitDot(light, tone)
			}
			ui.Text(text).Style(
				p14Type(kitSizeCaption, s.Medium, kitToneText(light, tone)), s.Grow(1), s.MinWidth(0),
			)
		})
		if flow.Phase == UpdateFlowSucceeded {
			ui.Text("可在下方历史快照回退到 " + flow.BaseVersion + "，会话、任务与草稿保留。").Style(
				p14Type(kitSizeCaption, s.Regular, p.Subtle),
			)
		} else if flow.Phase == UpdateFlowRolledBack && flow.RolledBackVersion != "" {
			ui.Text("当前运行 " + flow.RolledBackVersion + "，会话、任务与草稿保留。").Style(
				p14Type(kitSizeCaption, s.Regular, p.Subtle),
			)
		}
	})
}

// p14Changelog 画「本版变更」：可用版本（升级后为当前版本）的变更摘要。
func p14Changelog(light bool, d *Demo, p Colors) {
	version := d.Update.AvailableVersion
	if version == "" {
		version = d.Update.CurrentVersion
	}
	ui.Column().Style(s.Width(s.Fill), s.MaxWidth(p14DocWidth)).Children(func() {
		p14SectionTitle(light, version+" 变更摘要")
		ui.Column().Style(s.Width(s.Fill)).Children(func() {
			for _, item := range d.Update.Changelog {
				ui.Row().Style(
					s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween),
					s.Gap(20), s.Padding(p14RowPadV, 0), s.BorderWidth(0, 0, 1, 0), s.BorderColor(p.Line),
				).Children(func() {
					ui.Text(item.Text).Style(p14Type(kitSizeBody, s.Regular, p.Ink))
					ui.Text(item.Ref).Style(p14Type(kitSizeCaption, s.Regular, p.Subtle), s.NoShrink(true))
				})
			}
		})
	})
}

// p14Snapshots 画「已保留的历史快照」：每个快照一行；已归档快照展开的清单紧跟
// 在它那一行下面。定稿的 130px 底部留白给就地确认卡让位，窄窗下确认卡是浮层，
// 不再留白，好让后面的「待批事项」更早露出。
func p14Snapshots(a *App, d *Demo, st *p14State, light bool, p Colors, narrow bool) {
	reserve := float32(p14SnapReserve)
	if narrow {
		reserve = 0
	}
	ui.Column().Style(s.Width(s.Fill), s.MaxWidth(p14DocWidth), s.PaddingBottom(reserve)).Children(func() {
		p14SectionTitle(light, "已保留的历史快照")
		for _, snap := range d.Update.Snapshots {
			p14SnapshotRow(a, d, st, light, p, snap)
			if snap.State == SnapshotArchived && st.manifest.Get() == snap.Version {
				p14Manifest(light, p, snap)
			}
		}
	})
}

// p14SnapshotRow 画一个快照行：版本、状态标签、说明与右侧操作。
func p14SnapshotRow(a *App, d *Demo, st *p14State, light bool, p Colors, snap *Snapshot) {
	ui.Row().Style(
		s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween),
		s.Gap(p14SnapGap), s.Padding(p14ListPadV, 0), s.BorderWidth(0, 0, 1, 0), s.BorderColor(p.Line),
	).Children(func() {
		ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
			ui.Row().Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Text(snap.Version).Style(p14Type(kitSizeBody, s.Medium, p.Ink), s.NoWrap(true))
				switch snap.State {
				case SnapshotCurrent:
					p14Tag(light, p, snap.State, kitToneText(light, kitToneOK))
				case SnapshotRollback:
					p14Tag(light, p, snap.State, p.Muted)
				}
			})
			if snap.Meta != "" {
				ui.Text(snap.Meta).Style(p14Type(kitSizeCaption, s.Regular, p.Subtle), s.MarginTop(3))
			}
		})
		switch snap.State {
		case SnapshotRollback:
			p14RollbackAction(d, st, light, p, snap)
		case SnapshotArchived:
			const label = "查看清单"
			version := snap.Version
			kitButtonWith(light, kitBtnGhost, label+" "+version, func() {
				if st.manifest.Peek() == version {
					st.manifest.Set("")
					return
				}
				st.manifest.Set(version)
			}, func() { ui.Text(label) })
		default:
			ui.Text("无需操作").Style(p14Type(kitSizeCaption, s.Regular, p.Subtle), s.NoShrink(true))
		}
	})
}

// p14RollbackAction 画「可回退」行的「回退到此版本」按钮，以及挂在该按钮下方的
// 就地确认卡（定稿 .pop-confirm）。确认只回退本地演示状态，不替换任何真实文件。
func p14RollbackAction(d *Demo, st *p14State, light bool, p Colors, snap *Snapshot) {
	const label = "回退到此版本"
	version := snap.Version
	open := st.confirmFor(version)
	trigger := kitButtonWith(light, kitBtnSecondary, label+" "+version, func() {
		open.Set(!open.Peek())
	}, func() {
		icon("rotate-ccw", 12, p.Muted)
		ui.Text(label)
	}).Expanded(open)

	ui.PopoverBase(trigger, open, func(panel ui.Element) {
		p14ConfirmPanel(light, p, panel, version, func() {
			open.Set(false)
			d.Rollback(version)
		}, func() {
			open.Set(false)
		})
	}, p14PopPlacement())
}

// p14PopPlacement 把确认卡放在锚点按钮下方、右边对齐，并向上压 4px：定稿里
// .pop-confirm 是 .snap-row 内的 right:0; top:46px，正好盖住按钮下沿 4px。
func p14PopPlacement() ui.Placement {
	return ui.Placement{Side: ui.SideBottom, Align: s.End, Offset: -4}
}

// p14ConfirmPanel 画就地回退确认：定稿 .pop-confirm 的标题、说明和两个按钮。
func p14ConfirmPanel(light bool, p Colors, panel ui.Element, version string, confirm, cancel func()) {
	panel.Style(
		s.Width(p14PopWidth), s.Padding(p14PopPad), s.Direction(s.Vertical), s.Gap(8),
		s.Radius(p14PopRadius), s.Background(func() s.Color {
			if p.IsLight() {
				return p.Card
			}
			return s.Hex(p14PopBackground)
		}()),
		s.BorderWidth(1), s.BorderColor(p.Strong),
		s.Shadow(s.BoxShadow{Y: 14, Blur: 36, Color: s.RGBA(0, 0, 0, 0.52)}),
	)
	ui.Text("回退到 " + version + "？").Style(p14Type(kitSizeBody, s.Medium, p.Ink))
	ui.Text("将替换当前工作台 UI 插件，保留所有会话记录与草稿。").Style(p14Type(kitSizeCaption, s.Regular, p.Subtle))
	ui.Row().Style(
		s.Width(s.Fill), s.Direction(s.Horizontal), s.Justify(s.End), s.Gap(6), s.MarginTop(4),
	).Children(func() {
		kitButton(light, kitBtnSecondary, "取消", cancel)
		kitButtonWith(light, kitBtnPrimary, "确认回退 "+version, confirm, func() { ui.Text("确认回退") })
	})
}

// p14Manifest 就在已归档快照行下面展开清单：归档快照只读，没有回退入口。
func p14Manifest(light bool, p Colors, snap *Snapshot) {
	ui.Column().Style(
		kitWellStyle(light), s.Width(s.Fill), s.Padding(p14WellPadV, p14WellPadH),
		s.Direction(s.Vertical), s.Gap(p14WellGap), s.MarginBottom(p14ListPadV),
	).Children(func() {
		ui.Text(snap.Version + " 快照清单").Style(p14Type(kitSizeCaption, s.Medium, p.Ink))
		if snap.Meta != "" {
			ui.Text(snap.Meta).Style(p14Type(kitSizeCaption, s.Regular, p.Subtle))
		}
		ui.Text("已归档快照只读：不提供回退入口，也不改动当前运行版本、会话记录与草稿。").Style(
			p14Type(kitSizeCaption, s.Regular, p.Subtle),
		)
	})
}

// p14Panel 画右栏正文：自绘的 52px 标题与待批事项列表。
func p14Panel(a *App) {
	const light = false
	p := palette(light)
	d := a.Demo()
	st := p14StateFor(a)
	ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
		p14PanelHead(light, p, d.PendingApprovalCount())
		ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
			ui.Column().Style(
				s.Width(s.Fill), s.Padding(p14PaneBodyPadV, p14PaneBodyPadH), s.Direction(s.Vertical), s.Gap(p14PaneGap),
			).Children(func() {
				for _, ap := range d.Approvals {
					p14ApprovalItem(a, light, p, d, st, ap)
				}
				if len(d.Approvals) == 0 {
					ui.Text("暂无待批事项").Style(p14Type(kitSizeCaption, s.Regular, p.Subtle), s.Padding(8, 0))
				}
			})
		})
	})
}

// p14PendingBadge 是「N 项待定」徽标：有待定事项时用告警色加呼吸点，全部处理完
// 改用弱文字，不再闪烁。桌面右栏标题与窄窗主区的待批事项区共用。
func p14PendingBadge(light bool, p Colors, pending int) ui.Element {
	count := fmt.Sprintf("%d 项待定", pending)
	return ui.Row().Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.NoShrink(true)).Children(func() {
		if pending <= 0 {
			ui.Text(count).Style(p14Type(kitSizeCaption, s.Regular, p.Subtle))
			return
		}
		kitBeacon(light, kitToneWarn)
		ui.Text(count).Style(p14Type(kitSizeCaption, s.Regular, kitToneText(light, kitToneWarn)))
	})
}

// p14PanelHead 画定稿的 .rp-head：盾牌图标 +「待批事项」，右侧待定数量。
func p14PanelHead(light bool, p Colors, pending int) {
	ui.Row().Style(
		s.Width(s.Fill), s.Height(p14PaneHeadH), s.NoShrink(true), s.Padding(0, p14PaneBodyPadH),
		s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(2),
		s.BorderWidth(0, 0, 1, 0), s.BorderColor(p.Line),
	).Children(func() {
		ui.Row().Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(7)).Children(func() {
			icon("shield", 14, p.Ink)
			ui.Text("待批事项").Style(p14Type(kitSizeBody, s.Semibold, p.Ink))
		})
		p14PendingBadge(light, p, pending)
	})
}

// p14ApprovalsSection 是窄窗（≤ 768，外壳隐藏右栏）时放在版本列表后的「待批事项」。
// 它和桌面右栏读同一份 Demo 审批记录、用同一套事项行，窗口拉宽后随外壳回到右栏，
// 桌面布局不变。
func p14ApprovalsSection(a *App, light bool, p Colors, d *Demo, st *p14State) {
	ui.Column().Style(s.Width(s.Fill), s.MaxWidth(p14DocWidth)).Children(func() {
		ui.Row().Style(
			s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween),
			s.Gap(8), s.PaddingBottom(8), s.BorderWidth(0, 0, 1, 0), s.BorderColor(p.Line),
		).Children(func() {
			ui.Row().Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(7)).Children(func() {
				icon("shield", 14, p.Ink)
				ui.Text("待批事项").Style(p14Type(kitSizeBody, s.Semibold, p.Ink))
			})
			p14PendingBadge(light, p, d.PendingApprovalCount())
		})
		ui.Column().Style(s.Width(s.Fill)).Children(func() {
			for _, ap := range d.Approvals {
				p14ApprovalItem(a, light, p, d, st, ap)
			}
			if len(d.Approvals) == 0 {
				ui.Text("暂无待批事项").Style(p14Type(kitSizeCaption, s.Regular, p.Subtle), s.Padding(14, 0))
			}
		})
	})
}

// p14ApprovalItem 画一条待批事项：标题与时间、说明、左侧依据与右侧决定按钮。
// 已决定的事项保留在列表里，按钮换成结果标签，方便对照 03、18 的同一份记录。
func p14ApprovalItem(a *App, light bool, p Colors, d *Demo, st *p14State, ap *Approval) ui.Element {
	title := ap.Title
	if ap.TaskID != "" {
		title = ap.TaskID + " " + ap.Title
	}
	focused := st != nil && st.focusApprovalID != nil && st.focusApprovalID.Peek() == ap.ID
	rowStyle := []s.Attr{
		s.Width(s.Fill), s.Padding(p14ListPadV, 0), s.Direction(s.Vertical), s.Gap(p14SnapItemGap),
		s.BorderWidth(0, 0, 1, 0), s.BorderColor(p.Line),
	}
	if focused {
		rowStyle = append(rowStyle, s.Background(p.Active()))
	}
	row := ui.Column().Style(rowStyle...).Children(func() {
		ui.Row().Style(
			s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8),
		).Children(func() {
			ui.Text(title).Style(p14Type(kitSizeBody, s.Medium, p.Ink))
			ui.Text(ap.Time).Style(p14Type(kitSizeCaption, s.Regular, p.Subtle), s.NoShrink(true))
		})
		if ap.Summary != "" {
			ui.Text(ap.Summary).Style(p14Type(kitSizeCaption, s.Regular, p.Subtle))
		}
		if ap.Kind == p14HotUpdateKind {
			p14HotUpdateFlowRow(a, light, p, d, ap)
		}
		ui.Row().Style(
			s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween),
			s.Gap(8), s.MarginTop(2),
		).Children(func() {
			p14ApprovalLead(light, p, st, ap)
			p14ApprovalActions(a, light, p, d, ap)
		})
		if p14ApprovalHasDetail(ap) && st.detail.Get() == ap.ID {
			p14ApprovalDetail(light, p, ap)
		}
	})
	if p14ApprovalRevealPending(st, ap.ID) {
		row.ScrollIntoView(ui.ScrollIntoViewOptions{NearestContainer: true})
	}
	return row
}

// p14HotUpdateFlowRow 在热更新事项里显示受控模拟结果、稍后提醒和模拟执行
// 状态；与 03、08、18 页共用同一份 Demo 流程。
func p14HotUpdateFlowRow(a *App, light bool, p Colors, d *Demo, ap *Approval) {
	flow := d.UpdateFlowState()
	if ap.Status == ApprovalPending {
		if flow.Snoozed {
			ui.Row().Style(
				s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.Wrap(true),
			).Children(func() {
				ui.Text("已稍后提醒").Style(p14Type(kitSizeCaption, s.Regular, p.Subtle))
				kitButtonWith(light, kitBtnGhost, "恢复提醒", func() { d.SetUpdateSnoozed(false) }, func() {
					ui.Text("恢复提醒")
				}).Style(s.Height(24), s.Padding(0, 6))
			})
		}
		if d.Update.AvailableVersion != "" {
			updateOutcomeRow(light, d)
		}
		return
	}
	if ap.Status != ApprovalApproved {
		return
	}
	text, tone := updateFlowStatus(d)
	if text == "" {
		return
	}
	ui.Column().Style(s.Width(s.Fill), s.Direction(s.Vertical), s.Gap(6)).Children(func() {
		ui.Row().Style(
			s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6),
		).Children(func() {
			if flow.Phase == UpdateFlowRunning {
				kitSpinRing()
			} else {
				kitDot(light, tone)
			}
			ui.Text(text).Style(
				p14Type(kitSizeCaption, s.Medium, kitToneText(light, tone)), s.Grow(1), s.MinWidth(0),
			)
		})
		if flow.Phase == UpdateFlowFailed || flow.Phase == UpdateFlowStale {
			if d.Update.AvailableVersion != "" {
				updateOutcomeRow(light, d)
			}
			kitButtonWith(light, kitBtnSecondary, "重试 #14 模拟热更新", func() {
				updateFlowRetry(a)
			}, func() {
				icon("rotate-ccw", 12, p.Muted)
				ui.Text("重试")
			}).Style(s.Height(24), s.Padding(0, 8))
		}
	})
}

// p14ApprovalLead 画待批事项底部左侧：有独立审查结果时显示审查头像与结论，
// 否则提供「查看详情」就地展开。
func p14ApprovalLead(light bool, p Colors, st *p14State, ap *Approval) {
	if ap.ReviewLine != "" && ap.ReviewOK {
		ui.Row().Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.MinWidth(0)).Children(func() {
			avatar(false, 16) // 请求热更新的是工程 Bot
			ui.Text(ap.ReviewLine).Style(p14Type(kitSizeCaption, s.Regular, p.Subtle))
		})
		return
	}
	if !p14ApprovalHasDetail(ap) {
		return
	}
	open := st.detail.Get() == ap.ID
	label, iconName := "查看详情", "arrow-up-right"
	if open {
		label, iconName = "收起详情", "chevron-up"
	}
	id := ap.ID
	kitButtonWith(light, kitBtnGhost, label+" "+ap.ID, func() {
		if st.detail.Peek() == id {
			st.detail.Set("")
			return
		}
		st.detail.Set(id)
	}, func() {
		ui.Text(label)
		icon(iconName, 12, p.Muted)
	}).Style(s.Padding(0), s.Gap(5))
}

// p14ApprovalActions 画待批事项底部右侧：待确认时是「拒绝」与「批准」，决定后
// 换成结果标签。两个按钮的辅助名称带上事项名，读屏与测试都能分清是哪一条。
func p14ApprovalActions(a *App, light bool, p Colors, d *Demo, ap *Approval) {
	if ap.Status != ApprovalPending {
		col := p.Muted
		switch ap.Status {
		case ApprovalApproved:
			col = kitToneText(light, kitToneOK)
		case ApprovalRejected:
			col = kitToneText(light, kitToneErr)
		}
		p14Tag(light, p, ap.Status, col)
		return
	}
	reject, approve := ap.RejectLabel, ap.QueueApproveLabel
	if reject == "" {
		reject = "拒绝"
	}
	if approve == "" {
		approve = "批准"
	}
	name := ap.Title
	if ap.TaskID != "" {
		name = ap.TaskID + " " + ap.Title
	}
	id := ap.ID
	ui.Row().Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.NoShrink(true)).Children(func() {
		kitButtonWith(light, kitBtnSecondary, reject+" "+name, func() { updateFlowReject(a, id) }, func() {
			ui.Text(reject)
		})
		kitButtonWith(light, kitBtnPrimary, approve+" "+name, func() { updateFlowApprove(a, id) }, func() {
			ui.Text(approve)
		})
	})
}

// p14ApprovalHasDetail 报告一条待批事项是否有「查看详情」：窗口热更新由审批人
// 在 03 会话里看完整确认卡，其余事项在本页就地展开详情。
func p14ApprovalHasDetail(ap *Approval) bool {
	if ap.Kind == p14HotUpdateKind {
		return false
	}
	return ap.Detail != "" || ap.Summary != ""
}

// p14ApprovalDetail 就地展开一条待批事项的详情与记录字段。
func p14ApprovalDetail(light bool, p Colors, ap *Approval) {
	ui.Column().Style(
		kitWellStyle(light), s.Width(s.Fill), s.Padding(p14WellPadV, p14WellPadH),
		s.Direction(s.Vertical), s.Gap(p14WellGap), s.MarginTop(2),
	).Children(func() {
		if ap.Detail != "" {
			ui.Text(ap.Detail).Style(p14Type(kitSizeCaption, s.Regular, p.Muted))
		}
		meta := ""
		if ap.RequestedBy != "" {
			meta = "请求方：" + ap.RequestedBy
		}
		if ap.Time != "" {
			if meta != "" {
				meta += " · "
			}
			meta += "请求时间：" + ap.Time
		}
		if meta != "" {
			ui.Text(meta).Style(p14Type(kitSizeCaption, s.Regular, p.Subtle))
		}
		if ap.Scope != "" {
			ui.Text("影响范围：" + ap.Scope).Style(p14Type(kitSizeCaption, s.Regular, p.Subtle))
		}
		if ap.Hint != "" {
			ui.Text(ap.Hint).Style(p14Type(kitSizeCaption, s.Regular, p.Subtle))
		}
	})
}

// p14Tag 是定稿的 .tag-pill：20 高、4 圆角、veil 底色和 12px 文字；col 是文字
// 颜色（如「当前运行」用通过色，「已批准」「已拒绝」用对应语义色）。
func p14Tag(light bool, p Colors, label string, col s.Color) {
	ui.Row().Style(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center),
		s.Height(20), s.Padding(0, 7), s.Radius(4), s.Background(p.Veil(0.05)), s.NoShrink(true),
	).Children(func() {
		ui.Text(label).Style(p14Type(kitSizeCaption, s.Regular, col), s.NoWrap(true), s.MaxLines(1))
	})
}

// p14Type 是本页的文字样式：套件字体、字号、字重、颜色和定稿 body 的 1.5 行高，
// 数字用等宽数字（.tnum）让版本号、时间和计数对齐。
func p14Type(size float32, weight s.Weight, col s.Color) s.Attr {
	return s.Of(
		s.Font(kitFontSans), s.FontSize(kitFont(size)), s.FontWeight(weight), s.TextColor(col),
		s.LineHeight(p14LineHeight), s.FontFeatures("tnum"),
	)
}

// p14SectionTitle 是定稿的 .st-sec-title：12px 中等字重的弱文字，下方 8px 留白
// 和一条细分隔线，行高沿用 body 的 1.5。
func p14SectionTitle(light bool, label string) ui.Element {
	return kitSectionTitle(light, label).Style(s.LineHeight(p14LineHeight))
}
