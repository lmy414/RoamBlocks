package main

// 聊天交办界面入口（#140）。
//
// 本文件把交办场景服务接到 Mio 主聊（01 页）与共享输入器：
//   - 输入器左侧提供显式可见的「交办任务」按钮，点击后在就地弹层里明确选择
//     目标项目、确认交办标题，再确认创建任务；不依赖斜杠命令或自然语言猜测；
//   - 交办成功后弹层显示任务编号、项目、状态、轮次、执行会话和验收进度，可
//     直接打开任务详情，也可关闭后继续主聊；
//   - 01 页右栏在有交办任务时显示「最近交办」列表，追溯同一任务的状态、轮次、
//     验收与检查进度，点击打开任务详情；
//   - 任务详情和窄窗详情的合法流程操作完成后同步任务回报，让 Mio 主聊与项目
//     Bot 会话看到相同进度；
//   - 全部只操作本地模拟状态，不连接真实模型、终端、文件、后端或会话。

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const delegateUIStateKey = "delegate.ui.store"

type delegateUIState struct {
	open          *ui.Signal[bool]
	project       *ui.Signal[string]
	title         *ui.Signal[string]
	errorMsg      *ui.Signal[string]
	confirmed     *ui.Signal[string] // 已交办的任务编号；非空显示确认态
	sourceSession string
	requestKey    string
}

func delegateUIFor(a *App) *delegateUIState {
	st, _ := a.Local(delegateUIStateKey, func() any {
		return &delegateUIState{
			open:      ui.NewSignal(false),
			project:   ui.NewSignal(""),
			title:     ui.NewSignal(""),
			errorMsg:  ui.NewSignal(""),
			confirmed: ui.NewSignal(""),
		}
	}).(*delegateUIState)
	return st
}

// delegateSceneIfInitialized 只读取已登记的交办场景，不触发扩展注册，供任务
// 操作后的可选同步和 01 页右栏绘制使用。
func delegateSceneIfInitialized(a *App) *DelegateScene {
	if a == nil {
		return nil
	}
	st, _ := a.locals[delegateLocalKey].(*DelegateScene)
	return st
}

// delegateSyncAfterTask 在任务操作后按任务台账补齐进度回报；首次调用时
// 若交办场景尚未注册会先恢复或建立场景扩展（只读存档，不重放事件），保证
// 重启后直接从任务页推进也能把同一进度写回会话。对普通非交办任务不发消息。
func delegateSyncAfterTask(a *App, taskID string) {
	if a == nil {
		return
	}
	if st := delegateSceneFor(a); st != nil {
		st.SyncTaskProgress(taskID)
	}
}

func delegateDraftTitle(text string) string {
	raw := strings.TrimSpace(text)
	if raw == "" {
		return ""
	}
	if intent, ok := ParseDelegateText(raw); ok {
		return intent.Title
	}
	return raw
}

func delegateFixedProjectID(d *Demo, sessionID string) string {
	if d == nil {
		return ""
	}
	sess := d.Session(strings.TrimSpace(sessionID))
	if sess == nil {
		return ""
	}
	c := d.Contact(sess.ContactID)
	if c == nil || c.Kind != ContactKindBot || c.Profile == nil {
		return ""
	}
	if c.Profile.Archived {
		return ""
	}
	return c.ID
}

func delegateOpenDialog(a *App, st *delegateUIState, sessionID string) {
	d := a.Demo()
	st.sourceSession = strings.TrimSpace(sessionID)
	st.requestKey = delegateSceneFor(a).NextUIRequestKey()
	st.project.Set(delegateFixedProjectID(d, st.sourceSession))
	title := ""
	if d != nil {
		if draft := strings.TrimSpace(d.Draft(st.sourceSession)); draft != "" {
			title = delegateDraftTitle(draft)
		} else if sess := d.Session(st.sourceSession); sess != nil {
			for i := len(sess.Messages) - 1; i >= 0; i-- {
				m := sess.Messages[i]
				if m == nil || (!m.FromUser && m.Origin != OriginUser) {
					continue
				}
				title = strings.TrimSpace(composerMessageText(m))
				break
			}
		}
	}
	st.title.Set(title)
	st.errorMsg.Set("")
	st.confirmed.Set("")
	st.open.Set(true)
}

func delegateConfirm(a *App, st *delegateUIState, light bool) {
	sessionID := strings.TrimSpace(st.sourceSession)
	if sessionID == "" {
		st.errorMsg.Set("当前会话不可交办")
		return
	}
	projectID := strings.TrimSpace(st.project.Peek())
	title := strings.TrimSpace(st.title.Peek())
	if projectID == "" {
		st.errorMsg.Set("请先选择目标项目")
		return
	}
	if title == "" {
		st.errorMsg.Set("请填写交办标题")
		return
	}
	d := a.Demo()
	res, err := delegateSceneFor(a).DelegateChat(DelegateChatRequest{
		SessionID:  sessionID,
		ProjectID:  projectID,
		Title:      title,
		RequestKey: st.requestKey,
	})
	if err != nil {
		st.errorMsg.Set(err.Error())
		return
	}
	if draft := strings.TrimSpace(d.Draft(sessionID)); draft != "" && delegateDraftTitle(draft) == title {
		_ = d.SetDraft(sessionID, "")
	}
	st.errorMsg.Set("")
	st.confirmed.Set(res.Task.ID)
	st.open.Set(true)
}

// delegateComposerButton 是输入器左侧的显式「交办任务」入口，在 Mio 对话与项目
// Bot 会话显示；窄窗只显示图标但保留「交办任务」可访问标签。点击打开项目选择与
// 交办确认弹层。page 由输入器传入，避免在非绑定渲染中读取页码信号。
// 共享断线状态（#138）下不显示入口，避免绕过离线禁止发送的限制。
func delegateComposerButton(a *App, conv *composerConv, page int, light bool) {
	if a == nil || page == 8 || conv == nil || conv.session == "" {
		return
	}
	d := a.Demo()
	if d == nil {
		return
	}
	sess := d.Session(conv.session)
	if sess == nil || sess.Archived || sessionProjectArchived(d, sess) {
		return
	}
	ct := d.Contact(sess.ContactID)
	if ct == nil || (ct.Kind != ContactKindMio && ct.Kind != ContactKindBot) {
		return
	}
	if ct.Kind == ContactKindBot && ct.Profile != nil && ct.Profile.Archived {
		return
	}
	st := delegateUIFor(a)
	if st == nil {
		return
	}
	ui.Show(func() bool {
		return !composerOfflineFor(a, page).Get()
	}, func() {
		delegateComposerButtonBody(a, conv, page, light, st)
	}, func() {})
}

func delegateComposerButtonBody(a *App, conv *composerConv, page int, light bool, st *delegateUIState) {
	p := palette(light)
	size := ui.Current().Size()
	narrow := func() bool { return size.Get().Width <= 560 }
	btn := ui.ButtonBase().Label("交办任务").Tooltip("把当前对话交办给工程 Bot（本地模拟）").OnClick(func() {
		if st.open.Peek() {
			st.open.Set(false)
			return
		}
		delegateOpenDialog(a, st, conv.session)
	})
	btn.Style(
		s.Height(28), s.MinWidth(28), s.NoShrink(true),
		s.PaddingLeft(func() float32 {
			if narrow() {
				return 6
			}
			return 8
		}),
		s.PaddingRight(func() float32 {
			if narrow() {
				return 6
			}
			return 8
		}),
		s.Radius(kitRadiusSmall), s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center), s.Gap(4),
		s.Background(s.Transparent), s.BorderWidth(0), s.BorderColor(s.Transparent),
		s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Medium),
		s.TextColor(p.Muted), s.Cursor(s.CursorPointer), kitButtonMotion,
		s.Hover(s.Background(p.Hover()), s.TextColor(p.Ink)),
		s.Pressed(s.Background(p.Active()), s.TextColor(p.Ink), s.Scale(0.96)),
	).Children(func() {
		icon("git-branch", 14, p.Muted)
		ui.Show(func() bool { return !narrow() }, func() {
			ui.Text("交办任务").Style(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Medium),
				s.LineHeight(1.5), s.TextColor(p.Muted), s.NoWrap(true),
			)
		}, func() {})
	})
	ui.Popover(btn, st.open, func(panel ui.Element) {
		delegateDialogBody(a, st, light, panel)
	}, ui.Placement{Side: ui.SideTop, Offset: 8})
}

func delegateDialogBody(a *App, st *delegateUIState, light bool, panel ui.Element) {
	p := palette(light)
	d := a.Demo()
	size := ui.Current().Size()
	panel.Role(ui.RoleDialog).Label("交办任务")
	panel.Style(
		s.Width(340), s.MaxWidth(s.Percent(94)),
		s.MaxHeight(func() float32 {
			h := size.Get().Height - 16
			if h < 160 {
				h = 160
			}
			return h
		}),
		s.Padding(14), s.Radius(10),
		s.Gap(8), s.Direction(s.Vertical), s.Background(p.Elevated),
		s.BorderWidth(1), s.BorderColor(p.Strong),
		s.Shadow(s.BoxShadow{Y: 14, Blur: 36, Color: s.RGBA(0, 0, 0, 0.35)}),
		s.Overflow(s.Clip),
	)
	ui.Show(func() bool { return strings.TrimSpace(st.confirmed.Get()) != "" }, func() {
		delegateConfirmView(a, st, light)
	}, func() {
		delegateFormView(a, st, d, light, p)
	})
}

func delegateFormView(a *App, st *delegateUIState, d *Demo, light bool, p Colors) {
	// 弹层高度由 Popover 按窗口与锚点可用空间约束；表单内容区可滚动，
	// 底部错误提示与取消、确认交办按钮固定在弹层内，窄窗放大后仍可点击。
	ui.ScrollView().Label("交办任务表单").Style(
		s.Width(s.Fill), s.Grow(1), s.MinHeight(0),
	).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Direction(s.Vertical), s.Gap(8)).Children(func() {
			ui.Text("交办任务").Style(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeBody)), s.FontWeight(s.Medium),
				s.LineHeight(1.5), s.TextColor(p.Ink),
			)
			ui.Text("基于当前对话创建本地模拟任务，由项目统筹安排独立执行会话。").Style(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5), s.TextColor(p.Subtle),
			)

			ui.Text("项目").Style(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Medium),
				s.LineHeight(1.5), s.TextColor(p.Subtle),
			)
			fixedProject := delegateFixedProjectID(d, st.sourceSession)
			if fixedProject != "" {
				name := fixedProject
				if c := d.Contact(fixedProject); c != nil && strings.TrimSpace(c.Name) != "" {
					name = c.Name
				}
				ui.Row().Style(
					s.Width(s.Fill), s.Height(30), s.Padding(4, 8), s.Radius(7),
					s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(7), s.Background(p.Veil(0.08)),
				).Children(func() {
					icon("git-branch", 14, p.Muted)
					ui.Text(name).Style(
						s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5),
						s.TextColor(p.Ink), s.Grow(1), s.MinWidth(0), s.SingleLine(true),
					)
					icon("check", 13, p.Ink)
				})
				ui.Text("当前项目会话只能交办到 "+name+"，不会跨项目。").Style(
					s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5), s.TextColor(p.Muted),
				)
			} else {
				projects := d.ProjectBots()
				if len(projects) == 0 {
					ui.Text("没有可用项目 Bot，请先创建或恢复项目。").Style(
						s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5), s.TextColor(p.Subtle),
					)
				} else {
					ui.ScrollView().Label("交办项目列表").Style(
						s.Width(s.Fill), s.MaxHeight(132), s.NoShrink(true),
					).Children(func() {
						ui.Column().Style(s.Width(s.Fill), s.Direction(s.Vertical), s.Gap(2)).Children(func() {
							for _, c := range projects {
								c := c
								row := ui.ButtonBase().Label("选择项目 " + c.Name).OnClick(func() {
									st.project.Set(c.ID)
									st.errorMsg.Set("")
								})
								row.Style(
									s.Width(s.Fill), s.MinHeight(30), s.Padding(4, 8), s.Radius(7),
									s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Start), s.Gap(7),
									s.Background(s.Transparent), s.BorderWidth(0), s.BorderColor(s.Transparent),
									s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(p.Ink),
									s.Cursor(s.CursorPointer), kitButtonMotion,
									s.Hover(s.Background(p.Hover()), s.TextColor(p.Ink)),
									s.Pressed(s.Background(p.Active()), s.TextColor(p.Ink)),
									s.Checked(s.Background(p.Veil(0.08)), s.TextColor(p.Ink)),
								).Checked(func() bool { return st.project.Get() == c.ID })
								row.Children(func() {
									icon("git-branch", 14, p.Muted)
									ui.Text(c.Name).Style(
										s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5),
										s.TextColor(p.Ink), s.Grow(1), s.MinWidth(0), s.SingleLine(true),
									)
									ui.Show(func() bool { return st.project.Get() == c.ID }, func() {
										icon("check", 13, p.Ink)
									}, func() {
										ui.Box().Style(s.Width(13), s.Height(13))
									})
								})
							}
						})
					})
				}
				ui.Dynamic(func() {
					pid := strings.TrimSpace(st.project.Get())
					if pid == "" {
						ui.Text("请明确选择目标项目，不会自动选首个项目。").Style(
							s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5),
							s.TextColor(kitToneText(light, kitToneWarn)),
						)
						return
					}
					name := pid
					if c := d.Contact(pid); c != nil && strings.TrimSpace(c.Name) != "" {
						name = c.Name
					}
					ui.Text("将交办给 "+name+"（本地模拟，不连接真实模型）。").Style(
						s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5), s.TextColor(p.Muted),
					)
				})
			}

			ui.Text("标题").Style(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Medium),
				s.LineHeight(1.5), s.TextColor(p.Subtle),
			)
			in := kitInput(light, st.title, "交办标题")
			in.Label("交办标题")
			in.Style(s.Width(s.Fill), s.NoShrink(true))
			in.OnSubmit(func() { delegateConfirm(a, st, light) })
			ui.Text("默认生成两条本地模拟验收标准，可在任务详情调整；交办后进度会回报到 Mio 与项目 Bot。").Style(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5), s.TextColor(p.Subtle),
			)
		})
	})

	ui.Column().Style(s.Width(s.Fill), s.NoShrink(true), s.Gap(6)).Children(func() {
		ui.Dynamic(func() {
			if msg := st.errorMsg.Get(); msg != "" {
				ui.Text(msg).Style(
					s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5),
					s.TextColor(kitToneText(light, kitToneErr)),
				)
			}
		})
		ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Align(s.Center), s.Wrap(true), s.Gap(6)).Children(func() {
			kitButton(light, kitBtnSecondary, "取消", func() {
				st.open.Set(false)
				st.errorMsg.Set("")
				st.confirmed.Set("")
			})
			confirmBtn := kitButton(light, kitBtnPrimary, "确认交办", func() {
				delegateConfirm(a, st, light)
			})
			confirmBtn.Style(s.Disabled(s.Opacity(0.45)))
			confirmBtn.Disabled(func() bool {
				return strings.TrimSpace(st.project.Get()) == "" || strings.TrimSpace(st.title.Get()) == ""
			})
		})
	})
}

func delegateConfirmView(a *App, st *delegateUIState, light bool) {
	p := palette(light)
	ui.Dynamic(func() {
		_ = a.DemoVersion().Get()
		tid := strings.TrimSpace(st.confirmed.Get())
		d := a.Demo()
		t := d.Task(tid)
		if t == nil {
			ui.Text("交办任务不存在。").Style(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5), s.TextColor(p.Subtle),
			)
			return
		}
		prog, _ := delegateSceneFor(a).Progress(t.ID)
		ui.ScrollView().Label("交办结果").Style(
			s.Width(s.Fill), s.Grow(1), s.MinHeight(0),
		).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Direction(s.Vertical), s.Gap(8)).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(7)).Children(func() {
					icon("check", 14, p.Ink)
					ui.Text("已交办任务 "+t.ID).Style(
						s.Font(kitFontSans), s.FontSize(kitFont(kitSizeBody)), s.FontWeight(s.Medium),
						s.LineHeight(1.5), s.TextColor(p.Ink),
					)
				})
				ui.Text(t.Title).Style(
					s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5), s.TextColor(p.Muted),
				)
				if prog.SourceSessionTitle != "" {
					ui.Text("来源会话："+prog.SourceSessionTitle).Style(
						s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5), s.TextColor(p.Subtle),
					)
				}
				projectName := prog.ProjectName
				if projectName == "" {
					projectName = prog.ProjectID
				}
				ui.Text(fmt.Sprintf("项目：%s · 负责人：%s", projectName, p01Or(prog.OwnerName, t.Owner))).Style(
					s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5), s.TextColor(p.Muted),
				)
				ui.Text(fmt.Sprintf("%s · 第 %d 轮 · 验收 %d/%d · 检查 %d/%d",
					prog.Status, prog.Round, prog.CriteriaDone, prog.CriteriaTotal, prog.ChecksPassed, prog.ChecksTotal)).Style(
					s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5), s.TextColor(p.Ink),
					s.FontFeatures("tnum"),
				)
				if prog.ExecSessionTitle != "" || prog.ExecSessionID != "" {
					ui.Text("独立执行会话："+p01Or(prog.ExecSessionTitle, prog.ExecSessionID)).Style(
						s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5), s.TextColor(p.Subtle),
					)
				}
				ui.Text("进度会回报到当前会话与项目 Bot 主会话；退回沿用原执行会话，未验收不结案。").Style(
					s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5), s.TextColor(p.Subtle),
				)
				if t.Status == TaskReviewing || t.Status == TaskAwaitingAcceptance || t.Status == TaskDone {
					ui.Text("后台模拟已推进到本轮结果，可在任务详情继续独立审查或验收。").Style(
						s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5), s.TextColor(p.Subtle),
					)
				}
				// #143：后台推进或审查被预算/模型阻止时显示原因和解除路径。
				if t.Status == TaskQueued || t.Status == TaskDoing || t.Status == TaskReviewing {
					usageBlockedNotice(a, t.ID, light, p)
				}
			})
		})
		ui.Row().Style(
			s.Width(s.Fill), s.Justify(s.End), s.Align(s.Center), s.Wrap(true),
			s.Gap(6), s.MarginTop(2), s.NoShrink(true),
		).Children(func() {
			if t.Status == TaskQueued || t.Status == TaskDoing {
				kitButton(light, kitBtnSecondary, "后台推进一轮", func() {
					delegateSceneFor(a).AdvanceDelegatedTask(t.ID)
				})
			}
			kitButton(light, kitBtnSecondary, "关闭", func() {
				st.open.Set(false)
				st.confirmed.Set("")
			})
			kitButton(light, kitBtnPrimary, "打开交办任务 "+t.ID, func() {
				d.OpenTask(t.ID)
				a.GoTo(11)
				st.open.Set(false)
				st.confirmed.Set("")
			})
		})
	})
}

// delegateExecSessionBar 在独立执行会话（#133 动态会话壳体）顶部显示本任务的
// 绑定摘要：任务号、标题、状态、轮次、验收与检查进度，以及打开详情入口。
// 只读取交办绑定与统一 Progress 快照，不另存状态，也不改变验收与结案规则。
func delegateExecSessionBar(a *App, sess *Session, c Colors) {
	if a == nil || sess == nil {
		return
	}
	scene := delegateSceneIfInitialized(a)
	if scene == nil {
		return
	}
	ui.Dynamic(func() {
		_ = a.DemoVersion().Get()
		d := a.Demo()
		if d == nil {
			return
		}
		taskID := ""
		for _, b := range scene.Bindings {
			if b != nil && b.ExecSessionID == sess.ID {
				taskID = b.TaskID
				break
			}
		}
		if taskID == "" {
			return
		}
		t := d.Task(taskID)
		if t == nil {
			return
		}
		prog, _ := scene.Progress(t.ID)
		ui.Row().Style(
			s.Width(s.Fill), s.NoShrink(true), s.MinHeight(44),
			s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(10),
			s.Padding(6, 24), s.Background(c.Well),
			s.BorderWidth(0, 0, 1, 0), s.BorderColor(c.Line),
		).Children(func() {
			icon("git-branch", 14, c.Muted)
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Direction(s.Vertical), s.Gap(1)).Children(func() {
				ui.Text(fmt.Sprintf("任务 %s · %s", t.ID, t.Title)).Style(
					s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Medium),
					s.LineHeight(1.5), s.TextColor(c.Ink), s.SingleLine(true),
				)
				ui.Text(fmt.Sprintf("%s · 第 %d 轮 · 验收 %d/%d · 检查 %d/%d",
					prog.Status, prog.Round, prog.CriteriaDone, prog.CriteriaTotal, prog.ChecksPassed, prog.ChecksTotal)).Style(
					s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5),
					s.TextColor(c.Muted), s.FontFeatures("tnum"), s.SingleLine(true),
				)
			})
			btn := kitButton(false, kitBtnSecondary, "打开任务 "+t.ID, func() {
				d.OpenTask(t.ID)
				a.GoTo(11)
			})
			btn.Style(s.Height(28), s.Padding(0, 9), s.NoShrink(true))
		})
	})
}

func p01MioDelegateBindings(a *App) []*DelegateBinding {
	st := delegateSceneIfInitialized(a)
	if st == nil {
		return nil
	}
	var out []*DelegateBinding
	for _, b := range st.Bindings {
		if b != nil && b.SourceSessionID == SessionMioMain {
			out = append(out, b)
		}
	}
	return out
}

// p01DelegateSection 是 01 页右栏的「最近交办」列表：显示 Mio 主聊交办任务的
// 状态、轮次、验收与检查进度，点击打开同一任务详情。没有交办时不渲染。
func p01DelegateSection(a *App, d *Demo, light bool, p Colors) {
	bindings := p01MioDelegateBindings(a)
	scene := delegateSceneIfInitialized(a)
	if len(bindings) == 0 || scene == nil {
		return
	}
	ui.Column().Style(
		s.Width(s.Fill), s.Direction(s.Vertical), s.Gap(10), s.PaddingTop(14),
		s.BorderWidth(1, 0, 0, 0), s.BorderColor(p.Line),
	).Children(func() {
		ui.Text("最近交办").Style(
			s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Medium),
			s.LineHeight(1.5), s.TextColor(p.Subtle),
		)
		for i := len(bindings) - 1; i >= 0; i-- {
			b := bindings[i]
			t := d.Task(b.TaskID)
			if t == nil {
				continue
			}
			prog, _ := scene.Progress(t.ID)
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(4)).Children(func() {
				btn := ui.ButtonBase().Label("打开交办任务 " + t.ID).OnClick(func() {
					d.OpenTask(t.ID)
					a.GoTo(11)
				})
				btn.Style(
					s.Grow(1), s.MinWidth(0), s.Padding(6, 8), s.Radius(7), s.Direction(s.Vertical),
					s.Align(s.Start), s.Gap(3), s.Background(s.Transparent),
					s.BorderWidth(0), s.BorderColor(s.Transparent), s.Cursor(s.CursorPointer),
					kitButtonMotion,
					s.Hover(s.Background(p.Hover())),
					s.Pressed(s.Background(p.Active())),
				).Children(func() {
					ui.Row().Style(
						s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6),
					).Children(func() {
						icon("git-branch", 14, p.Muted)
						ui.Text(t.ID+" "+t.Title).Style(
							s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Medium),
							s.LineHeight(1.5), s.TextColor(p.Ink), s.Grow(1), s.MinWidth(0), s.SingleLine(true),
						)
						icon("arrow-up-right", 13, p.Subtle)
					})
					ui.Text(fmt.Sprintf("%s · 第 %d 轮 · 验收 %d/%d · 检查 %d/%d",
						prog.Status, prog.Round, prog.CriteriaDone, prog.CriteriaTotal, prog.ChecksPassed, prog.ChecksTotal)).Style(
						s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5),
						s.TextColor(p.Muted), s.FontFeatures("tnum"),
					)
					projectName := prog.ProjectName
					if projectName == "" {
						projectName = prog.ProjectID
					}
					ui.Text(fmt.Sprintf("交给 %s · 执行会话 %s",
						projectName, p01Or(prog.ExecSessionTitle, prog.ExecSessionID))).Style(
						s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5),
						s.TextColor(p.Subtle), s.SingleLine(true),
					)
				})
				if t.Status == TaskQueued || t.Status == TaskDoing {
					adv := kitButton(light, kitBtnGhost, "后台推进 "+t.ID, func() {
						scene.AdvanceDelegatedTask(t.ID)
					})
					adv.Style(s.NoShrink(true))
				}
			})
			// #143：后台推进受限时在最近交办行下方给出原因与解除路径。
			if t.Status == TaskQueued || t.Status == TaskDoing || t.Status == TaskReviewing {
				ui.Dynamic(func() {
					_ = a.DemoVersion().Get()
					usageBlockedNotice(a, t.ID, light, p)
				})
			}
		}
	})
}
