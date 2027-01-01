package main

import (
	"path/filepath"
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func liveProjectsPageDraw(a *App) {
	st := liveProjectsStateOf(a, liveFor(a))
	if st == nil {
		return
	}
	p := palette(false)
	size := ui.Current().Size()
	ui.Dynamic(func() {
		narrow := size.Get().Width <= shellNarrowMax
		pad := s.Padding(32, 40, 48)
		if narrow {
			pad = s.Padding(24, 16, 48)
		}
		ui.ScrollView().Label("项目 Bots 设置").Style(
			s.Width(s.Fill), s.Height(s.Fill), pad, s.Background(p.Card), s.Font(kitFontSans),
		).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.MaxWidth(p12InnerWidth), s.AlignSelf(s.Center), s.Gap(16)).Children(func() {
				ui.DynamicOn(func() *liveProjectForm {
					_ = st.watch()
					st.mu.Lock()
					defer st.mu.Unlock()
					return st.form
				}, func(f *liveProjectForm) {
					if f != nil {
						liveProjectFormDraw(st, f, p, narrow)
					} else {
						liveProjectsListDraw(st, p)
					}
				})
			})
		})
	})
}

func liveProjectsListDraw(st *liveProjectsState, p Colors) {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8)).Children(func() {
		kitHeading(false, "项目 Bots")
		kitButtonWith(false, kitBtnPrimary, "新建 Bot", func() { st.startProjectForm("") }, func() {
			icon("plus", 13, p.OnAccent())
			ui.Text("新建 Bot")
		})
	})
	liveProjectsError(st)
	ui.Dynamic(func() {
		_ = st.watch()
		st.mu.Lock()
		projects, selected := slices.Clone(st.projects), st.selectedProjID
		sessions := slices.Clone(st.projectSessions[selected])
		busy, loaded, failed := st.submitting, st.loaded, st.errMsg != ""
		st.mu.Unlock()
		switch {
		case len(projects) > 0:
			for _, proj := range projects {
				liveProjectRow(st, p, proj, selected, busy)
				if proj.ID == selected {
					liveProjectSessions(st, p, proj, sessions)
				}
			}
		case !loaded:
			kitMuted(false, "正在加载项目…")
		case !failed:
			kitMuted(false, "还没有项目 Bot")
		default:
			kitButton(false, kitBtnSecondary, "重试", st.refreshAll)
		}
	})
	liveProjectsPrivateTopics(st, p)
}

func liveProjectsError(st *liveProjectsState) {
	ui.Dynamic(func() {
		_ = st.watch()
		st.mu.Lock()
		msg := st.errMsg
		st.mu.Unlock()
		if msg != "" {
			liveProjectsErrorText(msg)
		}
	})
}

func liveProjectsErrorText(msg string) {
	ui.Text(msg).Role(ui.RoleAlert).Style(s.FontSize(kitFont(kitSizeCaption)), s.TextColor(kitToneText(false, kitToneErr)))
}

func liveProjectRow(st *liveProjectsState, p Colors, proj liveProject, selected string, busy bool) {
	expanded := selected == proj.ID
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Padding(6, 0), s.BorderWidth(0, 0, 1, 0), s.BorderColor(p.Line)).Children(func() {
		kitButtonWith(false, kitBtnGhost, proj.BotName, func() {
			if expanded {
				st.selectProject("")
			} else {
				st.selectProject(proj.ID)
			}
		}, func() {
			p12Avatar(proj.Avatar, 26)
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Align(s.Start)).Children(func() {
				kitBody(false, proj.BotName).Style(s.MaxLines(1))
				kitMuted(false, proj.Name).Style(s.MaxLines(1))
			})
			if proj.State != "active" {
				kitTag(false, liveProjectStateLabel(proj.State))
			}
			chevron := "chevron-down"
			if !expanded {
				chevron = "chevron-right"
			}
			icon(chevron, 14, p.Muted)
		}).Style(s.Grow(1), s.MinWidth(0), s.MinHeight(46), s.Justify(s.Start)).Disabled(busy).
			PopoverMenu(func(m *ui.Menu) {
				m.Item("编辑 Bot").OnClick(func() { st.startProjectForm(proj.ID) })
			})
		kitButton(false, kitBtnSecondary, "编辑", func() { st.startProjectForm(proj.ID) }).Disabled(busy)
	})
}

func liveProjectSessions(st *liveProjectsState, p Colors, proj liveProject, sessions []liveSession) {
	stateLabel, nextState := "暂停项目", "paused"
	if proj.State != "active" {
		stateLabel, nextState = "恢复项目", "active"
	}
	st.mu.Lock()
	busy, loading := st.submitting, st.sessionLoads[proj.ID]
	st.mu.Unlock()
	ui.Column().Style(s.Width(s.Fill), s.Gap(4), s.Padding(0, 0, 10, 12), s.Align(s.Start)).Children(func() {
		for _, sess := range sessions {
			label := liveSessionRoleLabel(sess.Role)
			if sess.Role == "executor" && sess.Title != "" {
				label = sess.Title
			}
			if sess.Archived {
				continue
			}
			liveProjectSessionButton(p, label, func() { st.openVerifiedSession(proj.ID, sess.ID) })
		}
		if len(sessions) == 0 {
			if loading {
				kitMuted(false, "正在加载会话…")
			} else {
				kitMuted(false, "还没有项目会话")
			}
		}
		kitButton(false, kitBtnSecondary, stateLabel, func() { st.changeProjectState(proj, nextState) }).Disabled(busy)
	})
}

func liveProjectSessionButton(p Colors, title string, open func()) ui.Element {
	return kitButtonWith(false, kitBtnGhost, title, open, func() {
		icon("message-square", 14, p.Muted)
		kitBody(false, title).Style(s.MinWidth(0), s.MaxLines(1))
	}).Style(s.MinWidth(0), s.MinHeight(34), s.Justify(s.Start))
}

func liveProjectsPrivateTopics(st *liveProjectsState, p Colors) {
	kitDivider(false)
	ui.Dynamic(func() {
		show := st.showTopics.Get()
		ch := "chevron-right"
		if show {
			ch = "chevron-down"
		}
		kitButtonWith(false, kitBtnGhost, "私人专题", func() {
			st.showTopics.Set(!show)
		}, func() {
			icon(ch, 14, p.Muted)
			ui.Text("私人专题")
		}).Style(s.AlignSelf(s.Start))
		if !show {
			return
		}
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
			kitInput(false, st.newTopicTitle, "专题标题").Label("新专题标题").Style(s.Grow(1), s.MinWidth(0))
			kitButton(false, kitBtnSecondary, "新建专题", st.createTopic).Disabled(func() bool {
				_ = st.watch()
				st.mu.Lock()
				defer st.mu.Unlock()
				return st.topicSubmitting
			})
		})
		type topicRows struct {
			sessions      []liveSession
			showArchived  bool
			renaming, err string
		}
		ui.DynamicOnFunc(func() topicRows {
			_ = st.watch()
			showArchived := st.showArchTopics.Get()
			renaming := st.renamingID.Get()
			st.mu.Lock()
			defer st.mu.Unlock()
			return topicRows{slices.Clone(st.privateSessions), showArchived, renaming, st.topicErr}
		}, func(rows topicRows) {
			if rows.err != "" {
				liveProjectsErrorText(rows.err)
			}
			archived, visible := false, false
			for _, sess := range rows.sessions {
				if sess.Role != "topic" {
					continue
				}
				archived = archived || sess.Archived
				if sess.Archived && !rows.showArchived {
					continue
				}
				visible = true
				liveProjectTopicRow(st, p, sess, rows.renaming == sess.ID)
			}
			if !visible {
				kitMuted(false, "还没有私人专题")
			}
			if archived {
				label := "显示已归档"
				if rows.showArchived {
					label = "隐藏已归档"
				}
				kitButton(false, kitBtnGhost, label, func() { st.showArchTopics.Set(!rows.showArchived) }).Style(s.AlignSelf(s.Start))
			}
		}, func(a, b topicRows) bool {
			return a.showArchived == b.showArchived && a.renaming == b.renaming && a.err == b.err &&
				slices.EqualFunc(a.sessions, b.sessions, func(a, b liveSession) bool { return a.ID == b.ID && a.Revision == b.Revision })
		})
	})
}

func liveProjectTopicRow(st *liveProjectsState, p Colors, sess liveSession, renaming bool) {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
		if renaming {
			kitInput(false, st.renameTitle, "专题标题").Label("专题标题").Style(s.Grow(1), s.MinWidth(0))
			kitButton(false, kitBtnSecondary, "保存标题", func() { st.commitRenameTopic(sess) })
			kitButton(false, kitBtnGhost, "取消", func() { st.renamingID.Set("") })
			return
		}
		liveProjectSessionButton(p, sess.Title, func() { st.openVerifiedSession("", sess.ID) }).Style(s.Grow(1), s.MinWidth(0))
		kitButtonWith(false, kitBtnGhost, "专题操作", nil, func() { icon("more-horizontal", 16, p.Muted) }).
			PopoverMenuButton(func(m *ui.Menu) {
				m.Item("改名").OnClick(func() { st.startRenameTopic(sess) })
				label := "归档专题"
				if sess.Archived {
					label = "恢复专题"
				}
				m.Item(label).OnClick(func() { st.toggleArchiveTopic(sess) })
			})
	})
}

func liveProjectFormDraw(st *liveProjectsState, f *liveProjectForm, p Colors, narrow bool) {
	kitHeading(false, func() string {
		_ = st.watch()
		if f.project.ID == "" {
			return "新建 Bot"
		}
		return "编辑 Bot"
	})
	liveProjectsError(st)
	ui.DynamicOn(func() bool {
		_ = st.watch()
		return !f.loading && (f.project.ID == "" || f.project.Revision > 0)
	}, func(ready bool) {
		if !ready {
			ui.Dynamic(func() {
				_ = st.watch()
				if f.loading {
					kitMuted(false, "正在加载项目…")
				}
			})
			return
		}
		frozen := func() bool {
			_ = st.watch()
			st.mu.Lock()
			defer st.mu.Unlock()
			return st.submitting
		}
		ui.Column().Style(s.Width(s.Fill)).Children(func() {
			liveProjectField(p, "头像", narrow, func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(6)).Role(ui.RoleRadioGroup).Label("选择 Bot 头像").Children(func() {
					for _, opt := range p12AvatarChoices {
						kitButtonWith(false, kitBtnGhost, opt.Label, func() { f.avatar.Set(opt.ID) }, func() {
							p12Avatar(opt.ID, 30)
						}).Role(ui.RoleRadio).Checked(func() bool { return f.avatar.Get() == opt.ID }).Disabled(frozen).
							Style(s.Width(42), s.Height(42), s.Padding(2), s.Radius(kitRadiusPill), s.BorderWidth(1), s.BorderColor(func() s.Color {
								if f.avatar.Get() == opt.ID {
									return p.Muted
								}
								return s.Transparent
							}))
					}
				})
			})
			for _, spec := range []struct {
				label       string
				placeholder string
				value       *ui.Signal[string]
			}{
				{"Bot 名称", "", f.botName},
				{"项目名称", "", f.name},
			} {
				liveProjectField(p, spec.label, narrow, func() {
					kitInput(false, spec.value, spec.placeholder).Label(spec.label).ReadOnly(frozen).Style(liveProjectControlWidth(narrow))
				})
			}
			liveProjectField(p, "项目目录", narrow, func() {
				ui.Dynamic(func() {
					_ = st.watch()
					st.mu.Lock()
					busy := st.submitting || st.pickingRoot
					st.mu.Unlock()
					ui.Row().Style(liveProjectControlWidth(narrow), s.MinWidth(0), s.Gap(8), s.Align(s.Center)).Children(func() {
						root, action := f.root, "更换目录"
						if root == "" {
							root, action = "未选择", "选择目录"
						}
						if f.picking {
							action = "选择中…"
						}
						dirLabel := root
						if f.root != "" {
							dirLabel = filepath.Base(root)
						}
						kitMuted(false, dirLabel).Tooltip(root).Style(s.Grow(1), s.MinWidth(0), s.MaxLines(2))
						kitButton(false, kitBtnSecondary, action, func() { st.pickFormRoot(f) }).Disabled(busy)
					})
				})
			})
			liveProjectField(p, "简介", narrow, func() {
				kitInput(false, f.desc, "可选").Label("简介").ReadOnly(frozen).Style(liveProjectControlWidth(narrow))
			})
			liveProjectModelFields(st, f, p, narrow)
		})
	})
	ui.Dynamic(func() {
		_ = st.watch()
		st.mu.Lock()
		busy := st.submitting
		st.mu.Unlock()
		ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Gap(8)).Children(func() {
			kitButton(false, kitBtnGhost, "取消", st.cancelForm).Disabled(busy)
			if f.loading || (f.project.ID != "" && f.project.Revision < 1) {
				return
			}
			label := "保存"
			if busy {
				label = "保存中…"
			} else if f.project.ID == "" {
				label = "创建 Bot"
			}
			kitButton(false, kitBtnPrimary, label, st.submitForm).Disabled(busy || f.picking)
		})
	})
}

func liveProjectField(p Colors, label string, narrow bool, control func()) {
	layout := s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween))
	if narrow {
		layout = s.Of(s.Direction(s.Vertical), s.Align(s.Stretch))
	}
	ui.Box().Style(s.Width(s.Fill), layout, s.Padding(12, 0), s.Gap(8), s.BorderWidth(0, 0, 1, 0), s.BorderColor(p.Line)).Children(func() {
		kitLabel(false, label)
		control()
	})
}

func liveProjectControlWidth(narrow bool) s.Attr {
	if narrow {
		return s.Width(s.Fill)
	}
	return s.Width(300)
}

func liveProjectModelFields(st *liveProjectsState, f *liveProjectForm, p Colors, narrow bool) {
	const inherit = "继承默认"
	ui.Watch(f.model.Get, func(key, _ string) {
		if base := f.modelBase; base != nil && key == liveProjectModelKey(base.Provider, base.Model) {
			f.thinking.Set(base.Thinking)
		} else {
			f.thinking.Set("")
		}
	})
	ui.Dynamic(func() {
		_ = st.watch()
		st.mu.Lock()
		busy := st.submitting
		st.mu.Unlock()
		options := []p12Choice{{Value: "", Label: inherit}}
		if f.modelBase != nil {
			b := f.modelBase
			if !slices.ContainsFunc(f.catalog, func(o liveProjectModelOffer) bool { return o.Provider == b.Provider && o.Model == b.Model }) {
				options = append(options, p12Choice{Value: liveProjectModelKey(b.Provider, b.Model), Label: b.Provider + " / " + b.Model})
			}
		}
		for _, o := range f.catalog {
			options = append(options, p12Choice{Value: liveProjectModelKey(o.Provider, o.Model), Label: o.Provider + " / " + o.Model})
		}
		key := f.model.Get()
		liveProjectField(p, "默认模型（主聊）", narrow, func() {
			switch {
			case !f.modelReady:
				kitMuted(false, "未读取到模型设置")
			case busy || len(options) == 1:
				kitMuted(false, p12OptionLabel(options, key))
			default:
				ui.Box().Style(liveProjectControlWidth(narrow)).Children(func() {
					p12Select(f.model, "默认模型（主聊）", options, 0, p, true)
				})
			}
		})
		levels := []p12Choice{{Value: "", Label: inherit}}
		for _, o := range f.catalog {
			if key == liveProjectModelKey(o.Provider, o.Model) {
				for _, level := range o.Thinking {
					levels = append(levels, p12Choice{Value: level, Label: liveProjectThinkingLabel(level)})
				}
				break
			}
		}
		liveProjectField(p, "推理强度", narrow, func() {
			if busy || len(levels) == 1 {
				label := inherit
				if level := f.thinking.Get(); level != "" {
					label = liveProjectThinkingLabel(level)
				}
				kitMuted(false, label)
				return
			}
			ui.Box().Style(liveProjectControlWidth(narrow)).Children(func() {
				p12Select(f.thinking, "推理强度", levels, 0, p, true)
			})
		})
	})
}

func liveProjectThinkingLabel(level string) string {
	switch level {
	case "off":
		return "关闭"
	case "minimal":
		return "最低"
	case "low":
		return "低"
	case "medium":
		return "中"
	case "high":
		return "高"
	case "xhigh":
		return "很高"
	case "max":
		return "最高"
	default:
		return level
	}
}
