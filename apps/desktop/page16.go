package main

// 第 16 页「服务器、节点与渠道」设置。
//
// 定稿：design/mio-ui v12 的 16-Settings-Nodes-Channels.html 与 16.webp
// （1440×900，深色）。#61 提供设置侧栏和「返回工作台 / 设置」顶栏，本页只画
// 主体：可用区域约 1140×832，内宽 720 居中，头距对齐 07 页（上 36、左右 40、
// 下 160，标题区下内边距 18）。
//
// 运行节点、终端主机、外部渠道、诊断、连接/断开/重试、编辑、开关与模拟事件
// 全部是本页与节点服务（nodes.go）的本地模拟状态：不连接任何服务、不发起网络
// 请求、不建立真实 SSH/PTY，也不保存真实密码、凭据或终端输入。

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func init() {
	registerPage(16, "服务器、节点与渠道", p16Draw)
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

// p16RowStyle 是设置行的公共样式：上下 15、底部分隔线。窄窗改为纵排，
// 让标题与说明占满可用宽度，操作组折到下方，避免挤压文案或横向溢出。
func p16RowStyle(c Colors, narrow bool) s.Attr {
	if narrow {
		return s.Of(
			s.Width(s.Fill), s.Direction(s.Vertical), s.Align(s.Stretch), s.Gap(10),
			s.Padding(15, 0), s.BorderWidth(0, 0, 1, 0), s.BorderColor(c.Line),
		)
	}
	return s.Of(
		s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(20),
		s.Padding(15, 0), s.BorderWidth(0, 0, 1, 0), s.BorderColor(c.Line),
	)
}

// p16ActionStyle 把窄窗操作按钮提升到 44px 触控高度并占满一行。
func p16ActionStyle(el ui.Element, narrow bool) ui.Element {
	if !narrow {
		return el
	}
	return el.Style(s.Width(s.Fill), s.Height(kitTouchHeight))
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
	ui.Dynamic(func() {
		narrow := ui.Current().Size().Get().Width <= shellNarrowMax
		ui.ScrollView().Style(
			s.Width(s.Fill), s.Height(s.Fill),
			s.Padding(36, 40, 160),
			s.Background(c.Card), s.Font(kitFontSans),
		).Children(func() {
			ui.Column().Style(
				s.Width(s.Fill), s.MaxWidth(720), s.AlignSelf(s.Center), s.Gap(24),
			).Children(func() {
				p16Head(st, c, narrow)
				p16Nodes(st, c, narrow)
				p16Hosts(st, c, narrow)
				p16Channels(st, c, narrow)
				p16Events(st, c, narrow)
			})
		})
		p16HostDialog(st, c, narrow)
		p16CloudDialog(st, c, narrow)
	})
}

// p16Head 是标题区和「添加节点」主按钮。窄窗按钮独占一行、44px 高。
func p16Head(st *p16State, c Colors, narrow bool) {
	title := func() {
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
	}
	if narrow {
		ui.Column().Style(
			s.Width(s.Fill), s.Direction(s.Vertical), s.Align(s.Stretch), s.Gap(12),
			s.PaddingBottom(18), s.BorderWidth(0, 0, 1, 0), s.BorderColor(c.Line),
		).Children(func() {
			title()
			kitButtonWith(false, kitBtnPrimary, "添加节点", func() { st.openAdd() }, func() {
				icon("plus", 13, c.OnAccent())
				ui.Text("添加节点")
			}).Style(s.Width(s.Fill), s.Height(kitTouchHeight))
		})
		return
	}
	ui.Row().Style(
		s.Width(s.Fill), s.Align(s.End), s.Justify(s.SpaceBetween), s.Gap(16),
		s.PaddingBottom(18), s.BorderWidth(0, 0, 1, 0), s.BorderColor(c.Line),
	).Children(func() {
		title()
		kitButtonWith(false, kitBtnPrimary, "添加节点", func() { st.openAdd() }, func() {
			icon("plus", 13, c.OnAccent())
			ui.Text("添加节点")
		}).Style(s.Height(30), s.Padding(0, 12))
	})
}

// p16Nodes 是「运行节点与桥接」分区：本机运行节点与云端常驻节点。
func p16Nodes(st *p16State, c Colors, narrow bool) {
	ui.Column().Style(s.Width(s.Fill)).Children(func() {
		kitSectionTitle(false, "运行节点与桥接")
		// 本机运行节点
		ui.Row().Style(p16RowStyle(c, narrow)).Children(func() {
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
			p16ActionStyle(kitButton(false, kitBtnSecondary, "诊断", func() { st.diagnose() }), narrow)
		})
		// 云端常驻节点
		ui.Row().Style(p16RowStyle(c, narrow)).Children(func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
				p16RowHeading(c, func() { kitDot(false, kitToneNeutral) }, "云端常驻节点")
				ui.Dynamic(func() {
					_ = st.version.Get()
					ui.Text(st.cloudDesc()).Style(p16DescStyle(c))
				})
			})
			p16ActionStyle(kitButton(false, kitBtnSecondary, "配置", func() { st.openCloud() }), narrow)
		})
	})
}

// p16Hosts 是「独立终端主机（PTY）」分区，按版本重画主机行。
func p16Hosts(st *p16State, c Colors, narrow bool) {
	ui.Column().Style(s.Width(s.Fill)).Children(func() {
		kitSectionTitle(false, "独立终端主机（PTY）")
		ui.Dynamic(func() {
			_ = st.version.Get()
			for i := range st.hosts {
				p16HostRow(st, i, c, narrow)
			}
		})
	})
}

func p16HostDot(h p16Host, c Colors) {
	switch h.ConnState {
	case NodeConnConnected:
		kitBeacon(false, kitToneOK)
	case NodeConnDisconnected:
		kitDot(false, kitToneWarn)
	default:
		kitDot(false, kitToneNeutral)
	}
}

func p16HostRow(st *p16State, i int, c Colors, narrow bool) {
	h := st.hosts[i]
	ui.Row().Style(p16RowStyle(c, narrow)).Children(func() {
		ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
			ui.Row().Style(
				s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.MinWidth(0),
			).Children(func() {
				icon("terminal", 14, c.Ink)
				p16Title(h.Name, c)
				kitTag(false, nodeConnLabel(h.ConnState))
			})
			ui.Text(h.Desc).Style(p16DescStyle(c))
			if h.TestResult != "" {
				ui.Text(h.TestResult).Style(
					s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5),
					s.TextColor(kitToneText(false, kitToneOK)), s.MarginTop(3),
				)
			}
		})
		actions := func() {
			idx := i
			if h.CanTest {
				p16ActionStyle(kitButtonWith(false, kitBtnGhost, "测试连接 "+h.Name, func() {
					st.testHost(idx)
				}, func() {
					ui.Text("测试连接")
				}), narrow)
			}
			if h.ConnState == NodeConnConnected {
				p16ActionStyle(kitButtonWith(false, kitBtnGhost, "断开 "+h.Name, func() {
					st.disconnectHost(idx)
				}, func() {
					ui.Text("断开")
				}), narrow)
			} else if h.ConnState == NodeConnDisconnected {
				p16ActionStyle(kitButtonWith(false, kitBtnGhost, "重试 "+h.Name, func() {
					st.retryHost(idx)
				}, func() {
					ui.Text("重试")
				}), narrow)
			} else {
				p16ActionStyle(kitButtonWith(false, kitBtnGhost, "连接 "+h.Name, func() {
					st.connectHost(idx)
				}, func() {
					ui.Text("连接")
				}), narrow)
			}
			p16ActionStyle(kitButtonWith(false, kitBtnSecondary, "编辑 "+h.Name, func() {
				st.openEdit(idx)
			}, func() {
				ui.Text("编辑")
			}), narrow)
		}
		if narrow {
			ui.Column().Style(s.Width(s.Fill), s.Direction(s.Vertical), s.Gap(8)).Children(actions)
			return
		}
		ui.Row().Style(
			s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.NoShrink(true),
		).Children(actions)
	})
}

// p16Channels 是「外部渠道与事件监听」分区：三个本地示例开关。
func p16Channels(st *p16State, c Colors, narrow bool) {
	ui.Column().Style(s.Width(s.Fill)).Children(func() {
		kitSectionTitle(false, "外部渠道与事件监听")
		p16ChannelRow(st, c, narrow, "git-branch", "GitHub Issues / PR",
			func() string { return p16GithubDesc(st.githubOn.Get()) }, st.githubOn, "GitHub 监听")
		p16ChannelRow(st, c, narrow, "globe", "项目网站反馈入口",
			func() string { return p16SiteDesc(st.siteOn.Get()) }, st.siteOn, "网站反馈入口")
		p16ChannelRow(st, c, narrow, "app-window", "桌面系统通知",
			func() string { return p16NotifyDesc(st.notifyOn.Get()) }, st.notifyOn, "桌面系统通知")
	})
}

func p16ChannelRow(st *p16State, c Colors, narrow bool, iconName, title string, desc func() string, on *ui.Signal[bool], label string) {
	ui.Row().Style(p16RowStyle(c, narrow)).Children(func() {
		ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
			p16RowHeading(c, func() { icon(iconName, 14, c.Ink) }, title)
			ui.Text(desc).Style(p16DescStyle(c))
		})
		kitSwitch(false, on).Label(label).OnChange(func() { st.changed() })
	})
}

// p16Events 是「监听与模拟事件」分区：选择目标项目、暂停/恢复监听、触发
// 或重放本地合成事件，并显示接收与派发结果（区分监听与执行状态）。
func p16Events(st *p16State, c Colors, narrow bool) {
	ui.Column().Style(s.Width(s.Fill)).Children(func() {
		kitSectionTitle(false, "监听与模拟事件")
		ui.Dynamic(func() {
			_ = st.version.Get()
			var d *Demo
			if st.app != nil {
				_ = st.app.DemoVersion().Get()
				d = st.app.Demo()
			}
			project := st.selectedEventProject()
			name := "未选择项目"
			statusText := "无项目 Bot"
			tone := kitToneNeutral
			if project != nil {
				name = project.Name
				if project.Profile != nil && project.Profile.Archived {
					statusText = "已归档"
					tone = kitToneErr
				} else if project.Profile != nil && project.Profile.ListenerPaused {
					statusText = "已暂停"
					tone = kitToneWarn
				} else if !st.app.Demo().ProjectCanEditSource(project.ID) {
					statusText = "监听中 · 仅只读"
					tone = kitToneWarn
				} else {
					statusText = "监听中"
					tone = kitToneOK
				}
			}
			// 目标项目与监听状态
			ui.Row().Style(p16RowStyle(c, narrow)).Children(func() {
				ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
					ui.Row().Style(
						s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.MinWidth(0), s.Wrap(true),
					).Children(func() {
						kitDot(false, tone)
						p16Title("项目监听 · "+name, c)
						kitTag(false, statusText)
					})
					ui.Text("模拟事件只派发给选中的项目 Bot；暂停不派单，同事件重放去重，已归档与只读项目不派单。").Style(p16DescStyle(c))
				})
				actions := func() {
					p16ActionStyle(kitButton(false, kitBtnGhost, "切换项目", func() { st.cycleEventProject() }), narrow)
					if project != nil && !project.Profile.Archived {
						pauseLabel := "暂停监听"
						if project.Profile.ListenerPaused {
							pauseLabel = "恢复监听"
						}
						p16ActionStyle(kitButton(false, kitBtnSecondary, pauseLabel, func() { st.toggleEventListenerPause() }), narrow)
					}
				}
				if narrow {
					ui.Column().Style(s.Width(s.Fill), s.Direction(s.Vertical), s.Gap(8)).Children(actions)
				} else {
					ui.Row().Style(
						s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.NoShrink(true),
					).Children(actions)
				}
			})
			// 触发模拟事件
			ui.Row().Style(p16RowStyle(c, narrow)).Children(func() {
				ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
					p16RowHeading(c, func() { icon("activity", 14, c.Ink) }, "模拟渠道事件")
					ui.Text("在当前渠道开关下生成本地合成事件；不访问 GitHub、网站或任何网络。").Style(p16DescStyle(c))
				})
				actions := func() {
					p16ActionStyle(kitButton(false, kitBtnGhost, "模拟 GitHub 事件", func() { st.simulateEvent(NodeEventGitHub) }), narrow)
					p16ActionStyle(kitButton(false, kitBtnGhost, "模拟网站反馈", func() { st.simulateEvent(NodeEventSite) }), narrow)
					p16ActionStyle(kitButton(false, kitBtnSecondary, "重放上一条", func() { st.replayLastEvent() }), narrow)
				}
				if narrow {
					ui.Column().Style(s.Width(s.Fill), s.Direction(s.Vertical), s.Gap(8)).Children(actions)
				} else {
					ui.Row().Style(
						s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.NoShrink(true),
					).Children(actions)
				}
			})
			if len(st.events) == 0 {
				ui.Row().Style(p16RowStyle(c, narrow)).Children(func() {
					ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
						ui.Text("暂无模拟事件").Style(p16DescStyle(c))
						ui.Text("开启渠道后点击「模拟 GitHub 事件」或「模拟网站反馈」查看接收与派发结果。").Style(p16DescStyle(c))
					})
				})
				return
			}
			visible := st.events
			if len(visible) > nodesEventVisibleMax {
				visible = visible[:nodesEventVisibleMax]
			}
			for _, ev := range visible {
				ev := ev
				projName := ev.ProjectID
				if d != nil {
					if pc := d.Contact(ev.ProjectID); pc != nil && strings.TrimSpace(pc.Name) != "" {
						projName = pc.Name
					}
				}
				ui.Row().Style(p16RowStyle(c, narrow)).Children(func() {
					ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
						ui.Row().Style(
							s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.MinWidth(0), s.Wrap(true),
						).Children(func() {
							kitDot(false, nodeEventStatusTone(ev.Status))
							p16Title(ev.Title, c)
							if ev.Replay {
								kitTag(false, "重放")
							}
						})
						line := nodeEventStatusLabel(ev.Status) + " · 目标 " + projName + " · " + ev.Key
						if ev.TaskID != "" {
							line += " · 任务 " + ev.TaskID
						}
						ui.Text(line).Style(p16DescStyle(c))
						if ev.Reason != "" {
							ui.Text(ev.Reason).Style(p16DescStyle(c))
						}
					})
				})
			}
			if len(st.events) > nodesEventVisibleMax {
				ui.Row().Style(p16RowStyle(c, narrow)).Children(func() {
					ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
						ui.Text(fmt.Sprintf("仅显示最近 %d 条 · 共保留 %d 条本地记录（更早记录已截断）", nodesEventVisibleMax, len(st.events))).Style(p16DescStyle(c))
					})
				})
			}
		})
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

// p16DialogFooter 画固定底栏按钮；窄窗按钮纵向占满一行并保持 44px 触控高度。
func p16DialogFooter(narrow bool, children func()) {
	if narrow {
		ui.Column().Style(s.Of(
			s.Width(s.Fill), s.NoShrink(true), s.Direction(s.Vertical), s.Gap(8),
			s.Padding(0, 18, 18, 18),
		)).Children(children)
		return
	}
	ui.Row().Style(s.Of(
		s.Width(s.Fill), s.NoShrink(true), s.Align(s.Center), s.Justify(s.End), s.Gap(8),
		s.Padding(0, 18, 18, 18),
	)).Children(children)
}

func p16DialogButtons(narrow bool, buttons ...ui.Element) {
	for _, btn := range buttons {
		p16ActionStyle(btn, narrow)
	}
}

// p16HostDialog 是添加 / 编辑终端主机的本地示例弹层。宽度与高度限制在
// 当前客户区内，表单在中间滚动、底栏固定，390×480 与更小窗口也完整可达。
func p16HostDialog(st *p16State, c Colors, narrow bool) {
	ui.Dialog(st.edOpen, func(panel ui.Element) {
		editing := st.edIndex >= 0 && st.edIndex < len(st.hosts)
		title := "添加节点"
		primary := "添加"
		if editing {
			title = "编辑终端主机"
			primary = "保存"
		}
		panel.Label(title).Style(
			s.Width(s.Fill), s.MaxWidth(440), s.MaxHeight(s.Percent(92)),
			s.Direction(s.Vertical), s.Radius(16),
			s.Background(c.Card), s.BorderWidth(1), s.BorderColor(c.Strong), s.Font(kitFontSans),
		)
		ui.Column().Style(
			s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Overflow(s.Scroll),
			s.Padding(18, 18, 12, 18), s.Gap(12),
		).Children(func() {
			ui.Text(title).Style(
				s.Font(kitFontSans), s.FontSize(kitFont(15)), s.FontWeight(s.Semibold),
				s.LineHeight(1.5), s.TextColor(c.Ink),
			)
			ui.Text("仅保存本地示例配置，不连接任何服务，也不保存真实密码、凭据或终端输入。").Style(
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
					if msg := nodesHostNameProblem(st.edName.Get()); msg != "" {
						p16ErrorLine(msg, c)
					}
				})
				ui.Text(fmt.Sprintf("最多 %d 个字符；终端标签会追加「 · zsh」，标识不得包含密码、令牌或私钥。", nodesHostNameMax)).Style(
					s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5),
					s.TextColor(c.Subtle),
				)
			})

			ui.Column().Style(s.Width(s.Fill), s.Gap(5)).Children(func() {
				p16FieldLabel("连接说明", c)
				in := kitInput(false, st.edDesc, "例如：SSH 直连 · 本地示例节点")
				in.Label("连接说明")
				in.Style(s.Width(s.Fill))
				in.OnSubmit(func() { st.submitHost() })
				ui.Dynamic(func() {
					if !st.edTried.Get() {
						return
					}
					if msg := nodesHostDescProblem(st.edDesc.Get()); msg != "" {
						p16ErrorLine(msg, c)
					}
				})
				ui.Text(fmt.Sprintf("显示在终端主机列表中的说明文字，最多 %d 个字符；不得包含密码、令牌、私钥或带凭据的链接。", nodesHostDescMax)).Style(
					s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5),
					s.TextColor(c.Subtle),
				)
			})
		})

		p16DialogFooter(narrow, func() {
			cancel := kitButton(false, kitBtnSecondary, "取消", func() { st.edOpen.Set(false) })
			submit := kitButton(false, kitBtnPrimary, primary, func() { st.submitHost() })
			p16DialogButtons(narrow, cancel, submit)
		})
	})
}

// p16CloudDialog 是云端常驻节点的本地示例配置弹层。
func p16CloudDialog(st *p16State, c Colors, narrow bool) {
	ui.Dialog(st.cloudOpen, func(panel ui.Element) {
		panel.Label("配置云端常驻节点").Style(
			s.Width(s.Fill), s.MaxWidth(420), s.MaxHeight(s.Percent(92)),
			s.Direction(s.Vertical), s.Radius(16),
			s.Background(c.Card), s.BorderWidth(1), s.BorderColor(c.Strong), s.Font(kitFontSans),
		)
		ui.Column().Style(
			s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Overflow(s.Scroll),
			s.Padding(18, 18, 12, 18), s.Gap(12),
		).Children(func() {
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
					if msg := nodesCloudAddrProblem(st.cloudDraft.Get()); msg != "" {
						p16ErrorLine(msg, c)
					}
				})
				ui.Text(fmt.Sprintf("仅作为本地示例文本显示在列表中，最多 %d 个字符；不得包含密码、令牌、私钥或带凭据的链接与参数。", nodesCloudAddrMax)).Style(
					s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5),
					s.TextColor(c.Subtle),
				)
			})
		})

		p16DialogFooter(narrow, func() {
			cancel := kitButton(false, kitBtnSecondary, "取消", func() { st.cloudOpen.Set(false) })
			save := kitButton(false, kitBtnPrimary, "保存", func() { st.submitCloud() })
			p16DialogButtons(narrow, cancel, save)
		})
	})
}
