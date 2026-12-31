package main

// 第 16 页「服务器、节点与渠道」设置。
//
// 定稿：design/mio-ui v12 的 16-Settings-Nodes-Channels.html 与 16.webp
// （1440×900，深色）。#61 提供设置侧栏和「返回工作台 / 设置」顶栏，本页只画
// 主体：可用区域约 1140×832，内宽 720 居中，头距对齐 07 页（上 36、左右 40、
// 下 160，标题区下内边距 18）。
//
// 运行节点、终端主机、外部渠道、诊断、连接测试、编辑与开关全部是本页的
// 内存模拟状态：不连接任何服务、不发起网络请求、不读写文件，也不保存真实
// 密码或凭据。

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func init() {
	registerPage(16, "服务器、节点与渠道", p16Draw)
}

// p16Host 是一条本地模拟的独立终端主机（PTY）。
type p16Host struct {
	ID         string
	Name       string
	Desc       string
	CanTest    bool   // 是否显示「测试连接」；本机默认主机没有远程连接可测
	TestResult string // 最近一次本地模拟测试的结论
}

// p16SeedHosts 是定稿 16 页的两条终端主机，文案与顺序保持一致。
func p16SeedHosts() []p16Host {
	return []p16Host{
		{
			ID:      "prod-srv",
			Name:    "prod-srv",
			Desc:    "SSH 直连 · 密码仅输入 PTY，不落盘、不进模型上下文",
			CanTest: true,
		},
		{
			ID:   "local-pwsh",
			Name: "local-pwsh",
			Desc: "本机默认工作目录",
		},
	}
}

// p16State 是本页保存在 App.Local 里的本地模拟状态，切页后保留。
type p16State struct {
	hosts    []p16Host
	nextHost int
	version  *ui.Signal[int] // 主机列表、诊断与云端配置的刷新版本

	// 本机运行节点的诊断结论（空串表示还没点过「诊断」）。
	diag *ui.Signal[string]

	// 云端常驻节点的本地示例配置。
	cloudOpen  *ui.Signal[bool]
	cloudDraft *ui.Signal[string]
	cloudTried *ui.Signal[bool]
	cloudAddr  string
	cloudSaved bool

	// 外部渠道与事件监听开关。
	githubOn *ui.Signal[bool]
	siteOn   *ui.Signal[bool]
	notifyOn *ui.Signal[bool]

	// 终端主机添加 / 编辑弹层。
	edOpen  *ui.Signal[bool]
	edIndex int // -1 表示添加，否则是 hosts 的下标
	edName  *ui.Signal[string]
	edDesc  *ui.Signal[string]
	edTried *ui.Signal[bool]
}

func newP16State() *p16State {
	return &p16State{
		hosts:      p16SeedHosts(),
		version:    ui.NewSignal(0),
		diag:       ui.NewSignal(""),
		cloudOpen:  ui.NewSignal(false),
		cloudDraft: ui.NewSignal("cloud-node.demo.invalid"),
		cloudTried: ui.NewSignal(false),
		cloudAddr:  "cloud-node.demo.invalid",
		githubOn:   ui.NewSignal(true),
		siteOn:     ui.NewSignal(false),
		notifyOn:   ui.NewSignal(true),
		edOpen:     ui.NewSignal(false),
		edIndex:    -1,
		edName:     ui.NewSignal(""),
		edDesc:     ui.NewSignal(""),
		edTried:    ui.NewSignal(false),
	}
}

func p16StateOf(a *App) *p16State {
	if st, ok := a.Local("page16", func() any { return newP16State() }).(*p16State); ok && st != nil {
		return st
	}
	return newP16State()
}

// p16Bump 递增版本，让主机列表、诊断和云端配置在界面里刷新。
func (st *p16State) bump() {
	st.version.Set(st.version.Peek() + 1)
}

// p16Diagnose 只写本地示例诊断结果，不做任何真实探活。
func (st *p16State) diagnose() {
	st.diag.Set("诊断通过 · 本地回环 127.0.0.1:4173 响应正常，桥接插件 v1 可用（本地模拟）")
}

// p16TestHost 只更新该主机的本地示例测试结论，不建立真实连接。
func (st *p16State) testHost(i int) {
	if i < 0 || i >= len(st.hosts) {
		return
	}
	st.hosts[i].TestResult = "连接测试通过 · 本地模拟，未建立真实连接"
	st.bump()
}

// p16OpenAdd 打开添加节点的空弹层。
func (st *p16State) openAdd() {
	st.edIndex = -1
	st.edName.Set("")
	st.edDesc.Set("")
	st.edTried.Set(false)
	st.edOpen.Set(true)
}

// p16OpenEdit 打开终端主机编辑弹层，预填该主机当前的名称与说明。
func (st *p16State) openEdit(i int) {
	if i < 0 || i >= len(st.hosts) {
		return
	}
	h := st.hosts[i]
	st.edIndex = i
	st.edName.Set(h.Name)
	st.edDesc.Set(h.Desc)
	st.edTried.Set(false)
	st.edOpen.Set(true)
}

// p16SubmitHost 校验并保存终端主机。只改本页内存状态。
func (st *p16State) submitHost() {
	st.edTried.Set(true)
	name := strings.TrimSpace(st.edName.Peek())
	if name == "" {
		return
	}
	desc := strings.TrimSpace(st.edDesc.Peek())
	if desc == "" {
		desc = "SSH 直连 · 本地示例节点"
	}
	if st.edIndex >= 0 && st.edIndex < len(st.hosts) {
		h := &st.hosts[st.edIndex]
		h.Name = name
		h.Desc = desc
		h.TestResult = ""
	} else {
		st.nextHost++
		st.hosts = append(st.hosts, p16Host{
			ID:      fmt.Sprintf("host-%d", st.nextHost),
			Name:    name,
			Desc:    desc,
			CanTest: true,
		})
	}
	st.edOpen.Set(false)
	st.bump()
}

// p16OpenCloud 打开云端常驻节点的本地示例配置弹层。
func (st *p16State) openCloud() {
	st.cloudDraft.Set(st.cloudAddr)
	st.cloudTried.Set(false)
	st.cloudOpen.Set(true)
}

// p16SubmitCloud 保存云端节点的示例地址；只改本地状态，不连接云端。
func (st *p16State) submitCloud() {
	st.cloudTried.Set(true)
	addr := strings.TrimSpace(st.cloudDraft.Peek())
	if addr == "" {
		return
	}
	st.cloudAddr = addr
	st.cloudSaved = true
	st.cloudOpen.Set(false)
	st.bump()
}

// p16CloudDesc 返回云端常驻节点的说明；保存过示例地址后追加本地状态。
func (st *p16State) cloudDesc() string {
	base := "电脑关机后继续执行长任务（第二期启用）"
	if st.cloudSaved {
		return base + " · 示例地址 " + st.cloudAddr + "（仅本地保存，未连接）"
	}
	return base
}

// p16GithubDesc / p16SiteDesc / p16NotifyDesc 按开关给出本页的本地说明文案。
func p16GithubDesc(on bool) string {
	if on {
		return "owner/RoamBlocks · 监听新反馈与审查评论"
	}
	return "已停用 · 不再监听新反馈与审查评论（本地示例）"
}

func p16SiteDesc(on bool) string {
	if on {
		return "已启用（本地示例）· 自动去重并分派给项目 Bot，不连接网站"
	}
	return "未接入 · 启用后自动去重并分派给项目 Bot"
}

func p16NotifyDesc(on bool) string {
	if on {
		return "待批事项与审查结果提醒"
	}
	return "已停用 · 不再提醒待批事项与审查结果（本地示例）"
}

// p16RowStyle 是设置行的公共样式：上下 15、底部分隔线。
func p16RowStyle(c Colors) s.Attr {
	return s.Of(
		s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(20),
		s.Padding(15, 0), s.BorderWidth(0, 0, 1, 0), s.BorderColor(c.Line),
	)
}

// p16Title 是设置行的标题文字：13px medium ink（--st-row-title）。
func p16Title(text string, c Colors) ui.Element {
	return ui.Text(text).Style(
		s.Font(kitFontSans), s.FontSize(kitFont(kitSizeBody)), s.FontWeight(s.Medium),
		s.LineHeight(1.5), s.TextColor(c.Ink),
	)
}

// p16DescStyle 是设置行说明文字的样式：12px subtle，行高 1.5。
func p16DescStyle(c Colors) s.Attr {
	return s.Of(
		s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5),
		s.TextColor(c.Subtle), s.MarginTop(3),
	)
}

// p16RowHeading 是行左侧的标题行：可选图标或状态点加标题文字。
func p16RowHeading(c Colors, leading func(), title string) {
	ui.Row().Style(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.MinWidth(0),
	).Children(func() {
		if leading != nil {
			leading()
		}
		p16Title(title, c)
	})
}

func p16Draw(a *App) {
	st := p16StateOf(a)
	c := palette(false)
	ui.ScrollView().Style(
		s.Width(s.Fill), s.Height(s.Fill),
		s.Padding(36, 40, 160),
		s.Background(c.Card), s.Font(kitFontSans),
	).Children(func() {
		ui.Column().Style(
			s.Width(s.Fill), s.MaxWidth(720), s.AlignSelf(s.Center), s.Gap(24),
		).Children(func() {
			p16Head(st, c)
			p16Nodes(st, c)
			p16Hosts(st, c)
			p16Channels(st, c)
		})
	})
	p16HostDialog(st, c)
	p16CloudDialog(st, c)
}

// p16Head 是标题区和「添加节点」主按钮。
func p16Head(st *p16State, c Colors) {
	ui.Row().Style(
		s.Width(s.Fill), s.Align(s.End), s.Justify(s.SpaceBetween), s.Gap(16),
		s.PaddingBottom(18), s.BorderWidth(0, 0, 1, 0), s.BorderColor(c.Line),
	).Children(func() {
		ui.Column().Style(s.MinWidth(0)).Children(func() {
			ui.Text("服务器、节点与渠道").Style(
				s.Font(kitFontSans), s.FontSize(kitFont(20)), s.FontWeight(s.Semibold),
				s.LetterSpacing(-0.4), s.LineHeight(1.5), s.TextColor(c.Ink),
			)
			ui.Text("管理本机桥接、独立安全终端主机与事件监听渠道。").Style(
				s.Font(kitFontSans), s.FontSize(kitFont(13)), s.LineHeight(1.5),
				s.TextColor(c.Subtle), s.MarginTop(4),
			)
		})
		kitButtonWith(false, kitBtnPrimary, "添加节点", func() { st.openAdd() }, func() {
			icon("plus", 13, c.OnAccent())
			ui.Text("添加节点")
		}).Style(s.Height(30), s.Padding(0, 12))
	})
}

// p16Nodes 是「运行节点与桥接」分区：本机运行节点与云端常驻节点。
func p16Nodes(st *p16State, c Colors) {
	ui.Column().Style(s.Width(s.Fill)).Children(func() {
		kitSectionTitle(false, "运行节点与桥接")
		// 本机运行节点
		ui.Row().Style(p16RowStyle(c)).Children(func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
				ui.Row().Style(
					s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.MinWidth(0),
				).Children(func() {
					kitBeacon(false, kitToneOK)
					p16Title("本机运行节点", c)
					kitTag(false, "仅本机监听")
				})
				ui.Text("127.0.0.1:4173 · 桥接插件 v1 已连接 · 禁止远程暴露").Style(
					p16DescStyle(c), s.FontFeatures("tnum"),
				)
				ui.Dynamic(func() {
					if msg := st.diag.Get(); msg != "" {
						ui.Text(msg).Style(
							s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5),
							s.TextColor(kitToneText(false, kitToneOK)), s.MarginTop(3),
						)
					}
				})
			})
			kitButton(false, kitBtnSecondary, "诊断", func() { st.diagnose() })
		})
		// 云端常驻节点
		ui.Row().Style(p16RowStyle(c)).Children(func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
				p16RowHeading(c, func() { kitDot(false, kitToneNeutral) }, "云端常驻节点")
				ui.Dynamic(func() {
					_ = st.version.Get()
					ui.Text(st.cloudDesc()).Style(p16DescStyle(c))
				})
			})
			kitButton(false, kitBtnSecondary, "配置", func() { st.openCloud() })
		})
	})
}

// p16Hosts 是「独立终端主机（PTY）」分区，按版本重画主机行。
func p16Hosts(st *p16State, c Colors) {
	ui.Column().Style(s.Width(s.Fill)).Children(func() {
		kitSectionTitle(false, "独立终端主机（PTY）")
		ui.Dynamic(func() {
			_ = st.version.Get()
			for i := range st.hosts {
				p16HostRow(st, i, c)
			}
		})
	})
}

func p16HostRow(st *p16State, i int, c Colors) {
	h := st.hosts[i]
	ui.Row().Style(p16RowStyle(c)).Children(func() {
		ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
			p16RowHeading(c, func() { icon("terminal", 14, c.Ink) }, h.Name)
			ui.Text(h.Desc).Style(p16DescStyle(c))
			if h.TestResult != "" {
				ui.Text(h.TestResult).Style(
					s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5),
					s.TextColor(kitToneText(false, kitToneOK)), s.MarginTop(3),
				)
			}
		})
		ui.Row().Style(
			s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.NoShrink(true),
		).Children(func() {
			idx := i
			if h.CanTest {
				kitButtonWith(false, kitBtnGhost, "测试连接 "+h.Name, func() {
					st.testHost(idx)
				}, func() {
					ui.Text("测试连接")
				})
			}
			kitButtonWith(false, kitBtnSecondary, "编辑 "+h.Name, func() {
				st.openEdit(idx)
			}, func() {
				ui.Text("编辑")
			})
		})
	})
}

// p16Channels 是「外部渠道与事件监听」分区：三个本地示例开关。
func p16Channels(st *p16State, c Colors) {
	ui.Column().Style(s.Width(s.Fill)).Children(func() {
		kitSectionTitle(false, "外部渠道与事件监听")
		p16ChannelRow(c, "git-branch", "GitHub Issues / PR",
			func() string { return p16GithubDesc(st.githubOn.Get()) }, st.githubOn, "GitHub 监听")
		p16ChannelRow(c, "globe", "项目网站反馈入口",
			func() string { return p16SiteDesc(st.siteOn.Get()) }, st.siteOn, "网站反馈入口")
		p16ChannelRow(c, "app-window", "桌面系统通知",
			func() string { return p16NotifyDesc(st.notifyOn.Get()) }, st.notifyOn, "桌面系统通知")
	})
}

func p16ChannelRow(c Colors, iconName, title string, desc func() string, on *ui.Signal[bool], label string) {
	ui.Row().Style(p16RowStyle(c)).Children(func() {
		ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
			p16RowHeading(c, func() { icon(iconName, 14, c.Ink) }, title)
			ui.Text(desc).Style(p16DescStyle(c))
		})
		kitSwitch(false, on).Label(label)
	})
}

// p16FieldLabel 是弹层里的字段标签。
func p16FieldLabel(text string, c Colors) {
	ui.Text(text).Style(
		s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Medium),
		s.LineHeight(1.5), s.TextColor(c.Muted),
	)
}

// p16ErrorLine 在字段下方显示校验错误。
func p16ErrorLine(text string, c Colors) {
	ui.Text(text).Style(
		s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5),
		s.TextColor(kitToneText(false, kitToneErr)),
	)
}

// p16HostDialog 是添加 / 编辑终端主机的本地示例弹层。
func p16HostDialog(st *p16State, c Colors) {
	ui.Dialog(st.edOpen, func(panel ui.Element) {
		editing := st.edIndex >= 0 && st.edIndex < len(st.hosts)
		title := "添加节点"
		primary := "添加"
		if editing {
			title = "编辑终端主机"
			primary = "保存"
		}
		panel.Label(title).Style(
			s.Width(440), s.Direction(s.Vertical), s.Padding(18), s.Gap(12), s.Radius(16),
			s.Background(c.Card), s.BorderWidth(1), s.BorderColor(c.Strong), s.Font(kitFontSans),
		)
		ui.Text(title).Style(
			s.Font(kitFontSans), s.FontSize(kitFont(15)), s.FontWeight(s.Semibold),
			s.LineHeight(1.5), s.TextColor(c.Ink),
		)
		ui.Text("仅保存本地示例配置，不连接任何服务，也不保存真实密码。").Style(
			s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5),
			s.TextColor(c.Subtle),
		)

		ui.Column().Style(s.Width(s.Fill), s.Gap(5)).Children(func() {
			p16FieldLabel("节点名称", c)
			in := kitInput(false, st.edName, "例如：staging-srv")
			in.Label("节点名称")
			in.Style(s.Width(s.Fill))
			in.AutoFocus()
			in.OnSubmit(func() { st.submitHost() })
			ui.Dynamic(func() {
				if !st.edTried.Get() {
					return
				}
				if strings.TrimSpace(st.edName.Get()) == "" {
					p16ErrorLine("请输入节点名称", c)
				}
			})
		})

		ui.Column().Style(s.Width(s.Fill), s.Gap(5)).Children(func() {
			p16FieldLabel("连接说明", c)
			in := kitInput(false, st.edDesc, "例如：SSH 直连 · 本地示例节点")
			in.Label("连接说明")
			in.Style(s.Width(s.Fill))
			in.OnSubmit(func() { st.submitHost() })
			ui.Text("显示在终端主机列表中的说明文字，仅本地模拟。").Style(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5),
				s.TextColor(c.Subtle),
			)
		})

		ui.Row().Style(
			s.Width(s.Fill), s.Align(s.Center), s.Justify(s.End), s.Gap(8), s.MarginTop(4),
		).Children(func() {
			kitButton(false, kitBtnSecondary, "取消", func() { st.edOpen.Set(false) })
			kitButton(false, kitBtnPrimary, primary, func() { st.submitHost() })
		})
	})
}

// p16CloudDialog 是云端常驻节点的本地示例配置弹层。
func p16CloudDialog(st *p16State, c Colors) {
	ui.Dialog(st.cloudOpen, func(panel ui.Element) {
		panel.Label("配置云端常驻节点").Style(
			s.Width(420), s.Direction(s.Vertical), s.Padding(18), s.Gap(12), s.Radius(16),
			s.Background(c.Card), s.BorderWidth(1), s.BorderColor(c.Strong), s.Font(kitFontSans),
		)
		ui.Text("配置云端常驻节点").Style(
			s.Font(kitFontSans), s.FontSize(kitFont(15)), s.FontWeight(s.Semibold),
			s.LineHeight(1.5), s.TextColor(c.Ink),
		)
		ui.Text("云端常驻节点在第二期启用。这里只保存本地示例配置，不连接云端、不发起网络请求。").Style(
			s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5),
			s.TextColor(c.Subtle),
		)

		ui.Column().Style(s.Width(s.Fill), s.Gap(5)).Children(func() {
			p16FieldLabel("节点地址（示例）", c)
			in := kitInput(false, st.cloudDraft, "例如：cloud-node.demo.invalid")
			in.Label("节点地址（示例）")
			in.Style(s.Width(s.Fill))
			in.AutoFocus()
			in.OnSubmit(func() { st.submitCloud() })
			ui.Dynamic(func() {
				if !st.cloudTried.Get() {
					return
				}
				if strings.TrimSpace(st.cloudDraft.Get()) == "" {
					p16ErrorLine("请输入示例节点地址", c)
				}
			})
			ui.Text("仅作为本地示例文本显示在列表中。").Style(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5),
				s.TextColor(c.Subtle),
			)
		})

		ui.Row().Style(
			s.Width(s.Fill), s.Align(s.Center), s.Justify(s.End), s.Gap(8), s.MarginTop(4),
		).Children(func() {
			kitButton(false, kitBtnSecondary, "取消", func() { st.cloudOpen.Set(false) })
			kitButton(false, kitBtnPrimary, "保存", func() { st.submitCloud() })
		})
	})
}
