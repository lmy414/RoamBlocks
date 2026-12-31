package main

// 第 19 页「站长」：关于 Mio、工作台偏好入口、本地演示存储状态与安全重置。
//
// 定稿 v12 的左侧工作台栏有站长头像入口，但没有单独的站长页定稿。本页沿用
// 07/15/16 设置页的内宽 720 居中、标题层级和细线分隔，只使用本地模拟数据。
// 本地演示存储的状态与安全重置来自 #130 的 WorkspaceStore：异常时显示原因
// 和可恢复操作，重置必须二次确认，先备份旧文件再恢复初始数据并清理关联缓存。

import (
	"path/filepath"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func init() {
	registerPage(ownerPage, "站长", p19Draw)
}

func p19Draw(a *App) {
	st := adminStateFor(a)
	c := palette(false)
	ui.Column().Style(
		s.Width(s.Fill), s.Height(s.Fill), s.Direction(s.Vertical),
		s.Background(c.Card), s.Font(kitFontSans),
	).Children(func() {
		p19Notice(st, c)
		ui.ScrollView().Style(
			s.Width(s.Fill), s.Grow(1), s.MinHeight(0),
			s.Padding(28, 40, 48),
		).Children(func() {
			ui.Column().Style(
				s.Width(s.Fill), s.MaxWidth(720), s.AlignSelf(s.Center), s.Gap(20),
			).Children(func() {
				p19Header(c)
				p19About(c)
				p19PrefsEntry(a, c)
				p19Storage(a, st, c)
				p19ResetSection(a, st, c)
			})
		})
	})
	p19ConfirmDialog(a, st, c)
}

func p19Header(c Colors) {
	ui.Column().Style(
		s.Width(s.Fill), s.PaddingBottom(18),
		s.BorderWidth(0, 0, 1, 0), s.BorderColor(c.Line),
	).Children(func() {
		ui.Text("站长").Style(
			s.FontSize(kitFont(20)), s.FontWeight(s.Semibold), s.LetterSpacing(-0.4),
			s.LineHeight(1.5), s.TextColor(c.Ink),
		)
		ui.Text("关于 Mio、工作台偏好与本地演示数据管理。").Style(
			s.FontSize(kitFont(13)), s.LineHeight(1.5), s.TextColor(c.Subtle), s.MarginTop(4),
		)
	})
}

// p19Notice 在页面顶部固定显示最近一次操作的提示，滚动到页面底部执行重置后
// 也能直接看到成功或失败反馈；成功时给出备份文件名，不显示本机路径。
func p19Notice(st *adminState, c Colors) {
	ui.Dynamic(func() {
		msg := strings.TrimSpace(st.notice.Get())
		if msg == "" {
			return
		}
		tone := st.noticeTone.Get()
		ui.Row().Style(s.Of(
			s.Width(s.Fill), s.NoShrink(true), s.Direction(s.Horizontal),
			s.Align(s.Center), s.Justify(s.Center),
			s.Padding(10, 16), s.Background(c.Well),
			s.BorderWidth(0, 0, 1, 0), s.BorderColor(c.Strong),
		)).Children(func() {
			ui.Row().Style(s.Of(
				s.Width(s.Fill), s.MaxWidth(720), s.Direction(s.Horizontal),
				s.Align(s.Center), s.Gap(8),
			)).Children(func() {
				kitDot(false, tone)
				ui.Text(msg).Style(
					s.Grow(1), s.MinWidth(0), s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)),
					s.LineHeight(1.5), s.TextColor(kitToneText(false, tone)),
				)
			})
		})
	})
}

func p19KVRow(label, value string, c Colors) {
	ui.Row().Style(s.Of(
		s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Start), s.Gap(12),
		s.Padding(7, 0),
	)).Children(func() {
		ui.Text(label).Style(
			s.Width(84), s.NoShrink(true), s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)),
			s.LineHeight(1.5), s.TextColor(c.Subtle),
		)
		ui.Text(value).Style(
			s.Grow(1), s.MinWidth(0), s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)),
			s.LineHeight(1.5), s.TextColor(c.Ink), s.FontFeatures("tnum"),
		)
	})
}

func p19About(c Colors) {
	ui.Column().Style(s.Width(s.Fill)).Children(func() {
		kitSectionTitle(false, "关于 Mio").Style(s.LineHeight(1.5))
		ui.Column().Style(s.Of(
			s.Width(s.Fill), s.Padding(14, 16), s.Radius(10),
			s.Background(c.Well), s.BorderWidth(1), s.BorderColor(c.Strong),
		)).Children(func() {
			p19KVRow("应用", "Mio 桌面端", c)
			p19KVRow("版本", "本地交互演示 · 第二阶段", c)
			p19KVRow("界面", "Windows 原生界面（MyGo）", c)
			p19KVRow("数据范围", "仅本地模拟数据", c)
			ui.Text("不连接真实模型、终端、文件、后端或会话，不嵌入 WebView，也不修改 Pi Roam 基座与正式版本。").Style(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5),
				s.TextColor(c.Subtle), s.MarginTop(8),
			)
		})
	})
}

func p19PrefsEntry(a *App, c Colors) {
	ui.Column().Style(s.Width(s.Fill)).Children(func() {
		kitSectionTitle(false, "工作台偏好").Style(s.LineHeight(1.5))
		ui.Row().Style(s.Of(
			s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center),
			s.Justify(s.SpaceBetween), s.Gap(16), s.Padding(6, 0),
		)).Children(func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
				ui.Text("外观与快捷键").Style(
					s.Font(kitFontSans), s.FontSize(kitFont(kitSizeBody)), s.FontWeight(s.Medium),
					s.LineHeight(1.5), s.TextColor(c.Ink),
				)
				ui.Text("主题、显示与 Windows 快捷键的共享设置入口。").Style(
					s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5),
					s.TextColor(c.Subtle), s.MarginTop(3),
				)
			})
			kitButtonWith(false, kitBtnSecondary, "打开工作台偏好", func() { a.GoTo(prefsPage) }, func() {
				ui.Text("打开工作台偏好")
			})
		})
	})
}

func p19StorageTone(st WorkspaceStatus) (string, kitTone) {
	if st.Memory {
		return "仅内存（不写入文件）", kitToneNeutral
	}
	if st.ReadOnly {
		return "只读诊断，等待重置", kitToneErr
	}
	if strings.TrimSpace(st.LastError) != "" {
		return "写入异常", kitToneErr
	}
	if st.Loaded {
		return "正常 · 已恢复上次演示数据", kitToneOK
	}
	return "正常 · 首次保存初始数据", kitToneOK
}

func p19Storage(a *App, admin *adminState, c Colors) {
	ui.Column().Style(s.Width(s.Fill)).Children(func() {
		kitSectionTitle(false, "本地演示存储").Style(s.LineHeight(1.5))
		ui.Dynamic(func() {
			_ = admin.rev.Get()
			ws := a.WorkspaceStore()
			status := ws.Status()
			stateText, tone := p19StorageTone(status)
			ui.Column().Style(s.Of(
				s.Width(s.Fill), s.Padding(14, 16), s.Radius(10),
				s.Background(c.Well), s.BorderWidth(1), s.BorderColor(c.Strong), s.Gap(8),
			)).Children(func() {
				ui.Row().Style(s.Of(
					s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center),
					s.Justify(s.SpaceBetween), s.Gap(12),
				)).Children(func() {
					ui.Text("演示数据").Style(
						s.Font(kitFontSans), s.FontSize(kitFont(kitSizeBody)), s.FontWeight(s.Medium),
						s.LineHeight(1.5), s.TextColor(c.Ink),
					)
					kitStatus(false, tone, stateText)
				})
				p19KVRow("存储位置", adminStorageFileLabel(status.Path), c)
				p19KVRow("写入次数", adminStorageWrites(status.Writes)+" 次", c)
				if status.BackupPath != "" {
					p19KVRow("最近备份", filepath.Base(status.BackupPath), c)
				} else {
					p19KVRow("最近备份", "暂无", c)
				}
				if status.Memory {
					ui.Text("当前为隔离运行或截图模式，修改只在本次会话内保留，不写入用户文件。").Style(
						s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5),
						s.TextColor(c.Subtle),
					)
				} else {
					ui.Text("普通启动只读写独立的本地演示文件，与折叠偏好、Pi Roam 数据和正式版本分开。").Style(
						s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5),
						s.TextColor(c.Subtle),
					)
				}
			})
			if !adminStorageAbnormal(status) {
				return
			}
			reason := adminFriendlyStorageError(status.LastError)
			ui.Column().Style(s.Of(
				s.Width(s.Fill), s.Padding(12, 14), s.Radius(10),
				s.Background(c.Well), s.BorderWidth(1),
				s.BorderColor(kitToneColor(false, kitToneErr)), s.Gap(8),
			)).Children(func() {
				ui.Row().Style(s.Of(
					s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8),
				)).Children(func() {
					kitDot(false, kitToneErr)
					ui.Text("存储异常").Style(
						s.Font(kitFontSans), s.FontSize(kitFont(kitSizeBody)), s.FontWeight(s.Medium),
						s.LineHeight(1.5), s.TextColor(kitToneText(false, kitToneErr)),
					)
				})
				ui.Text("本地演示存储暂时无法覆盖写入，当前修改只在内存中保留，原文件不会被破坏。可以先备份并重置恢复初始数据。").Style(
					s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5),
					s.TextColor(c.Muted),
				)
				if reason != "" {
					ui.Text("原因："+reason).Style(
						s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5),
						s.TextColor(c.Subtle), s.FontFeatures("tnum"),
					)
				}
				ui.Row().Style(s.Of(
					s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.Wrap(true),
				)).Children(func() {
					if !status.ReadOnly {
						kitButton(false, kitBtnSecondary, "重试保存", func() {
							adminRetryFlush(a, admin)
						})
					}
					kitButtonWith(false, kitBtnSecondary, "备份并重置", func() {
						admin.confirmOpen.Set(true)
					}, func() {
						icon("rotate-ccw", 13, c.Muted)
						ui.Text("备份并重置")
					})
				})
			})
		})
	})
}

func p19ResetSection(a *App, admin *adminState, c Colors) {
	ui.Column().Style(s.Width(s.Fill)).Children(func() {
		kitSectionTitle(false, "重置本地演示数据").Style(s.LineHeight(1.5))
		ui.Column().Style(s.Of(
			s.Width(s.Fill), s.Padding(14, 16), s.Radius(10),
			s.Background(c.Well), s.BorderWidth(1), s.BorderColor(c.Strong), s.Gap(10),
		)).Children(func() {
			ui.Text("恢复初始数据会清除本地演示的任务、审批、Bot、会话、草稿、运行状态、工具选择和已注册扩展数据。重置前先保留可恢复备份，只影响本地演示存储，不改动正式版本、Pi Roam 数据或窗口偏好。").Style(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5),
				s.TextColor(c.Muted),
			)
			ui.Row().Style(s.Of(
				s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center),
				s.Justify(s.SpaceBetween), s.Gap(12), s.Wrap(true),
			)).Children(func() {
				ui.Text("需要二次确认后才会执行。").Style(
					s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5),
					s.TextColor(c.Subtle),
				)
				kitButtonWith(false, kitBtnDanger, "重置演示数据", func() {
					admin.confirmOpen.Set(true)
				}, func() {
					icon("rotate-ccw", 14, kitToneText(false, kitToneErr))
					ui.Text("重置演示数据").Style(s.TextColor(kitToneText(false, kitToneErr)))
				}).Style(s.TextColor(kitToneText(false, kitToneErr)))
			})
		})
	})
}

func p19ConfirmItem(text string, c Colors) {
	ui.Row().Style(s.Of(
		s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Start), s.Gap(8),
	)).Children(func() {
		ui.Box().Style(s.Of(
			s.Width(5), s.Height(5), s.MarginTop(6), s.Radius(kitRadiusPill),
			s.NoShrink(true), s.Background(kitToneColor(false, kitToneWarn)),
		))
		ui.Text(text).Style(
			s.Grow(1), s.MinWidth(0), s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)),
			s.LineHeight(1.5), s.TextColor(c.Muted),
		)
	})
}

// p19ConfirmDialog 是重置的二次确认弹层。内容区可滚动，底部按钮固定在
// 弹层内，390×480 下确认按钮也保持在窗口内并按 Tab 可达。
func p19ConfirmDialog(a *App, admin *adminState, c Colors) {
	ui.DialogBase(admin.confirmOpen, func(backdrop, panel ui.Element) {
		size := ui.Current().Size()
		backdrop.Style(s.Of(
			s.Width(s.Fill), s.Height(s.Fill), s.Padding(8),
			s.Direction(s.Vertical), s.Align(s.Center), s.Justify(s.Center),
			s.Background(s.RGBA(0, 0, 0, 0.52)),
		))
		panel.Role(ui.RoleAlertDialog).Label("确认重置演示数据").Style(s.Of(
			s.Width(func() float32 {
				w := size.Get().Width - 16
				if w > 420 {
					w = 420
				}
				if w < 0 {
					w = 0
				}
				return w
			}),
			s.MaxHeight(func() float32 {
				h := size.Get().Height - 16
				if h < 160 {
					h = 160
				}
				return h
			}),
			s.Direction(s.Vertical), s.Padding(16), s.Gap(12), s.Radius(16),
			s.Background(c.Card), s.BorderWidth(1), s.BorderColor(c.Strong),
			s.Shadow(s.BoxShadow{Y: 24, Blur: 64, Color: s.RGBA(0, 0, 0, 0.58)}),
			s.Font(kitFontSans), s.Overflow(s.Clip),
		))
		ui.Text("确认重置演示数据？").Style(
			s.Font(kitFontSans), s.FontSize(kitFont(15)), s.FontWeight(s.Semibold),
			s.LineHeight(1.5), s.TextColor(c.Ink),
		)

		memory := a.WorkspaceStore().Status().Memory
		body := ui.ScrollView().Label("重置确认说明").Style(s.Of(
			s.Width(s.Fill),
			s.MaxHeight(func() float32 {
				// 窗口高度减去弹层外边距、内边距、标题、间距和按钮行，保证
				// 底部按钮始终留在窗口内，说明内容在这里纵向滚动。
				h := size.Get().Height - 16 - 134
				if h < 72 {
					h = 72
				}
				return h
			}),
		))
		body.Children(func() {
			ui.Column().Style(s.Of(
				s.Width(s.Fill), s.Direction(s.Vertical), s.Gap(8),
			)).Children(func() {
				ui.Text("将清除以下本地演示数据并恢复初始内容：").Style(
					s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5),
					s.TextColor(c.Muted),
				)
				p19ConfirmItem("本机演示任务、看板、审批队列与版本快照", c)
				p19ConfirmItem("项目 Bot、联系人与会话标签", c)
				p19ConfirmItem("聊天消息、草稿、生成状态与右侧工具选择", c)
				p19ConfirmItem("各页面临时状态与已注册的计划、记忆等扩展数据", c)
				p19ConfirmItem("停止旧窗口仍在等待的定时回调，避免旧内容写回新数据", c)
				ui.Text(func() string {
					if memory {
						return "当前为内存模式或隔离运行，没有文件需要备份。重置只影响本次演示数据，不改动正式版本、Pi Roam 数据、窗口偏好文件或其他路径。"
					}
					return "现有演示文件会先改名为同目录的 .bak 备份保留，可手动恢复。重置只影响本地演示存储，不改动正式版本、Pi Roam 数据、窗口偏好文件或其他路径。"
				}).Style(
					s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5),
					s.TextColor(c.Subtle),
				)
			})
		})

		ui.Row().Style(s.Of(
			s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center),
			s.Justify(s.End), s.Gap(8), s.NoShrink(true),
		)).Children(func() {
			kitButton(false, kitBtnSecondary, "取消", func() {
				admin.confirmOpen.Set(false)
			}).AutoFocus()
			kitButton(false, kitBtnPrimary, "确认重置", func() {
				adminPerformReset(a, admin)
			})
		})
	})
}
