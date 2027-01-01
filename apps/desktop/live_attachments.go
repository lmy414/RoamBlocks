package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// liveMessageActionHook allows sibling live modules (e.g. #219 memory candidates)
// to append inline actions to a live chat message row without editing live_chat.go.
type liveMessageActionHook func(a *App, lc *liveClient, light bool, p Colors, m liveMessage)

var liveMessageActionHooks []liveMessageActionHook

func registerLiveMessageAction(hook liveMessageActionHook) {
	if hook != nil {
		liveMessageActionHooks = append(liveMessageActionHooks, hook)
	}
}

// livePickAndSaveHooks can be overridden in tests to avoid blocking on native OS modal dialogs.
var (
	livePickAttachmentFiles = func() ([]string, error) {
		return mygo.Dialog.Open(mygo.OpenDialogOptions{
			Title:    "选择会话附件",
			Multiple: false,
		})
	}
	liveSaveAttachmentPath = func(defaultName string) (string, error) {
		return mygo.Dialog.Save(mygo.SaveDialogOptions{
			Title:       "下载附件",
			DefaultPath: defaultName,
		})
	}
)

func init() {
	// Keep hook slice initialized for sibling modules (#219).
	_ = registerLiveMessageAction
}

func liveUploadLocalFileAsync(lc *liveClient) {
	if lc == nil {
		return
	}
	if !lc.HasMethod("attachment.put") {
		lc.mu.Lock()
		lc.attachmentError = "缺少服务能力：当前服务未提供 attachment.put，已保留当前输入与附件"
		lc.mu.Unlock()
		lc.bumpUI()
		return
	}
	snap := lc.Snapshot()
	scope := liveScopeKey(snap.ProjectID, snap.SessionID)
	limit := int64(4 << 20) // Mio v1 storage limit, also bounds client memory.
	if caps := snap.Status.Attachments; caps != nil && caps.Storage != nil && caps.Storage.MaxFileBytes > 0 {
		limit = min(limit, caps.Storage.MaxFileBytes)
	}
	fail := func(message string) {
		lc.dispatchUI(func() {
			lc.mu.Lock()
			if liveScopeKey(lc.projectID, lc.sessionID) == scope {
				lc.attachmentError = message
			}
			lc.mu.Unlock()
			lc.bumpUI()
		})
	}
	go func() {
		paths, err := livePickAttachmentFiles()
		if err != nil {
			fail("无法选择附件")
			return
		}
		if len(paths) == 0 {
			return
		}
		p := paths[0]
		file, err := os.Open(p)
		if err != nil {
			fail("无法打开所选附件")
			return
		}
		defer file.Close()
		info, err := file.Stat()
		if err != nil || !info.Mode().IsRegular() {
			fail("请选择普通文件作为附件")
			return
		}
		raw, err := io.ReadAll(io.LimitReader(file, limit+1))
		if err != nil {
			fail("无法读取所选附件")
			return
		}
		if int64(len(raw)) > limit {
			fail("附件超过存储上限：" + formatAttachmentBytes(limit))
			return
		}
		lc.dispatchUI(func() { lc.uploadAttachment(scope, filepath.Base(p), "", raw, nil) })
	}()
}

func liveDownloadAttachmentAsync(lc *liveClient, sessionID, attID string) {
	if lc == nil || attID == "" {
		return
	}
	snap := lc.Snapshot()
	scope := liveScopeKey(snap.ProjectID, snap.SessionID)
	feedback := func(notice, failure string) {
		lc.dispatchUI(func() {
			lc.mu.Lock()
			if liveScopeKey(lc.projectID, lc.sessionID) == scope {
				lc.attachmentNotice, lc.attachmentError = notice, failure
			}
			lc.mu.Unlock()
			lc.bumpUI()
		})
	}
	lc.FetchAttachmentBytes(sessionID, attID, func(file liveAttachmentFile, data []byte, err error) {
		if err != nil {
			return
		}
		name := strings.TrimSpace(file.Name)
		if name == "" || strings.ContainsAny(name, `/\:`) || name == "." || name == ".." {
			name = "attachment.bin"
		}
		go func() {
			dest, saveErr := liveSaveAttachmentPath(name)
			if saveErr != nil {
				feedback("", "无法打开附件保存对话框")
				return
			}
			if strings.TrimSpace(dest) == "" {
				return
			}
			if wErr := os.WriteFile(dest, data, 0o600); wErr != nil {
				feedback("", "无法写入所选保存位置")
				return
			}
			feedback("已下载 "+name, "")
		}()
	})
}

func liveAttachmentLabel(snap liveSnapshot, id string) (name, meta, errMsg string) {
	if f, ok := snap.AttachmentsByID[id]; ok {
		name = f.Name
		meta = formatAttachmentBytes(f.Size)
	} else {
		short := id
		if len(short) > 8 {
			short = short[:8]
		}
		name = "附件 " + short
		meta = "加载中…"
	}
	if e := snap.AttachmentErrors[id]; e != "" {
		errMsg = e
		meta = "找回失败"
	}
	return name, meta, errMsg
}

func liveAttachmentLimitSummary(snap liveSnapshot) string {
	caps := snap.Status.Attachments
	if caps == nil {
		return "存储上限：单件 4.0 MB · 最多 20 件"
	}
	if caps.Runtime != nil {
		rt := caps.Runtime
		return fmt.Sprintf("模型限制：文本类 · 单件 %s · 合计 %s · 最多 %d 件",
			formatAttachmentBytes(rt.MaxBytesPerItem),
			formatAttachmentBytes(rt.MaxBytesTotal),
			rt.MaxItems)
	}
	if caps.Storage != nil {
		st := caps.Storage
		return fmt.Sprintf("存储上限：单件 %s · 合计 %s · 最多 %d 件",
			formatAttachmentBytes(st.MaxFileBytes),
			formatAttachmentBytes(st.MaxTotalBytes),
			st.MaxFiles)
	}
	return "存储上限：单件 4.0 MB · 最多 20 件"
}

func liveChatAttachButton(lc *liveClient, light bool, p Colors) {
	ui.Box().Style(s.Of(
		s.Width(28), s.Height(28), s.Radius(kitRadiusInner), s.NoShrink(true),
		s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center),
		s.Cursor(s.CursorPointer), s.TextColor(p.Muted),
		s.Hover(s.Background(p.Hover()), s.TextColor(p.Ink)),
	)).Role(ui.RoleButton).Focusable().Label("添加附件").Tooltip("上传或查看附件限制").
		PopoverMenuButton(func(m *ui.Menu) {
			snap := lc.Snapshot()
			canUpload := snap.Status.Connected && lc.HasMethod("attachment.put")
			up := m.Item("上传本地文件…")
			if !canUpload {
				up.Subtitle("缺少服务能力或未连接").Disabled(true)
			} else if snap.UploadInFlight {
				up.Subtitle("正在上传…").Disabled(true)
			} else {
				up.OnClick(func() { liveUploadLocalFileAsync(lc) })
			}
			m.Separator()
			m.Item(liveAttachmentLimitSummary(snap)).Disabled(true)
		}, ui.PopoverMenuButtonOptions{Placement: ui.Placement{Side: ui.SideTop, Offset: 6}}).Children(func() {
		icon("paperclip", 14, p.Muted)
	})
}

func liveChatDraftAttachmentsBar(lc *liveClient, light bool, p Colors, snap liveSnapshot) {
	if len(snap.DraftAttachments) == 0 && snap.AttachmentError == "" && snap.AttachmentNotice == "" {
		return
	}
	ui.Column().Style(s.Of(
		s.Width(s.Fill), s.MaxWidth(composerMaxWidth), s.AlignSelf(s.Center),
		s.Direction(s.Vertical), s.Gap(6), s.MarginBottom(6),
	)).Children(func() {
		if snap.AttachmentError != "" {
			errCol := kitToneText(light, kitToneErr)
			ui.Row().Style(s.Of(
				s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8),
				s.Padding(6, 10), s.Radius(kitRadiusInner), s.Background(errCol.Alpha(0.1)),
			)).Children(func() {
				ui.Text(snap.AttachmentError).Style(
					s.Grow(1), s.MinWidth(0), s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(errCol),
				)
				liveInlineAction(p, "关闭", lc.ClearAttachmentFeedback)
			})
		} else if snap.AttachmentNotice != "" {
			okCol := kitToneText(light, kitToneOK)
			ui.Row().Style(s.Of(
				s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8),
				s.Padding(6, 10), s.Radius(kitRadiusInner), s.Background(okCol.Alpha(0.1)),
			)).Children(func() {
				ui.Text(snap.AttachmentNotice).Style(
					s.Grow(1), s.MinWidth(0), s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(okCol),
				)
				liveInlineAction(p, "关闭", lc.ClearAttachmentFeedback)
			})
		}
		if len(snap.DraftAttachments) > 0 {
			ui.Row().Style(s.Of(
				s.Width(s.Fill), s.Direction(s.Horizontal), s.Wrap(true), s.Gap(6), s.Align(s.Center),
			)).Children(func() {
				for _, attID := range snap.DraftAttachments {
					attID := attID
					name, meta, errMsg := liveAttachmentLabel(snap, attID)
					ui.Row().Style(s.Of(
						s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.Height(28),
						s.PaddingLeft(8), s.PaddingRight(4), s.NoShrink(true),
						s.Radius(kitRadiusSmall), s.Background(p.Elevated), s.BorderWidth(1), s.BorderColor(p.Strong),
					)).Children(func() {
						icon("paperclip", 12, p.Muted)
						ui.Text(name).Style(s.Of(s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(p.Ink)))
						ui.Text(meta).Style(s.Of(s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(p.Subtle), s.FontFeatures("tnum")))
						if errMsg != "" {
							liveInlineAction(p, "重试找回", func() { lc.EnsureAttachmentMetadata(snap.SessionID, attID) })
						} else {
							liveInlineAction(p, "下载", func() { liveDownloadAttachmentAsync(lc, snap.SessionID, attID) })
						}
						ui.Box().Style(s.Of(
							s.Width(22), s.Height(22), s.Radius(kitRadiusSmall), s.Align(s.Center), s.Justify(s.Center),
							s.Cursor(s.CursorPointer), s.Hover(s.Background(p.Hover())),
						)).Role(ui.RoleButton).Focusable().Label("移除附件 " + name).OnClick(func() {
							lc.RemoveDraftAttachment(attID)
						}).Children(func() {
							icon("x", 11, p.Subtle)
						})
					})
				}
			})
		}
	})
}

func liveChatMessageAttachments(lc *liveClient, p Colors, snap liveSnapshot, m liveMessage) {
	if len(m.Attachments) == 0 {
		return
	}
	ui.Row().Style(s.Of(
		s.Width(s.Fill), s.Direction(s.Horizontal), s.Wrap(true), s.Gap(6), s.Align(s.Center),
	)).Children(func() {
		for _, attID := range m.Attachments {
			attID := attID
			name, meta, errMsg := liveAttachmentLabel(snap, attID)
			ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.Height(26),
				s.Padding(0, 8), s.Radius(kitRadiusSmall), s.Background(p.Elevated),
				s.BorderWidth(1), s.BorderColor(p.Line),
			)).Children(func() {
				icon("paperclip", 12, p.Muted)
				ui.Text(name).Style(s.Of(s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(p.Ink)))
				ui.Text(meta).Style(s.Of(s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(p.Subtle), s.FontFeatures("tnum")))
				if errMsg != "" {
					liveInlineAction(p, "重试找回", func() { lc.EnsureAttachmentMetadata(m.SessionID, attID) })
				} else {
					liveInlineAction(p, "下载", func() { liveDownloadAttachmentAsync(lc, m.SessionID, attID) })
				}
			})
		}
	})
}

func liveChatHiddenBanner(a *App, lc *liveClient, light bool, p Colors, snap liveSnapshot) {
	if len(snap.HiddenMessages) == 0 {
		return
	}
	expandedSig := a.Local("live.hidden.expanded", func() any {
		return ui.NewSignal(false)
	}).(*ui.Signal[bool])

	ui.Column().Style(s.Of(
		s.Width(s.Fill), s.MaxWidth(p01ChatWidth), s.AlignSelf(s.Center),
		s.Direction(s.Vertical), s.Gap(6),
		s.Padding(8, 12), s.Radius(kitRadiusInner),
		s.Background(p.Elevated), s.BorderWidth(1), s.BorderColor(p.Line),
	)).Children(func() {
		ui.Row().Style(s.Of(
			s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8),
		)).Children(func() {
			ui.Text(fmt.Sprintf("当前会话已隐藏 %d 条消息", len(snap.HiddenMessages))).Style(
				s.Grow(1), s.MinWidth(0), s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(p.Muted),
			)
			ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Gap(6), s.NoShrink(true))).Children(func() {
				if snap.LastHiddenID != "" {
					for _, hm := range snap.HiddenMessages {
						if hm.ID == snap.LastHiddenID {
							hm := hm
							liveInlineAction(p, "撤销隐藏", func() { lc.HideMessage(hm.ID, hm.Revision, false) })
							break
						}
					}
				}
				label := "查看已隐藏"
				if expandedSig.Get() {
					label = "收起已隐藏"
				}
				liveInlineAction(p, label, func() { expandedSig.Set(!expandedSig.Peek()) })
			})
		})
		if expandedSig.Get() {
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Direction(s.Vertical), s.Gap(4))).Children(func() {
				for _, hm := range snap.HiddenMessages {
					hm := hm
					snippet := strings.TrimSpace(hm.Text)
					if snippet == "" && len(hm.Attachments) > 0 {
						snippet = fmt.Sprintf("[%d 个附件]", len(hm.Attachments))
					}
					if len([]rune(snippet)) > 48 {
						snippet = string([]rune(snippet)[:48]) + "…"
					}
					ui.Row().Style(s.Of(
						s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8),
						s.Padding(4, 8), s.Radius(kitRadiusSmall), s.Background(p.Card),
					)).Children(func() {
						ui.Text(hm.Role+" · "+snippet).Style(
							s.Grow(1), s.MinWidth(0), s.MaxLines(1), s.Ellipsis("…"),
							s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(p.Ink),
						)
						liveInlineAction(p, "还原", func() { lc.HideMessage(hm.ID, hm.Revision, false) })
					})
				}
			})
		}
	})
}

func liveChatLoadMoreMessagesBar(lc *liveClient, p Colors, snap liveSnapshot) {
	if !snap.HasMoreMessages {
		return
	}
	ui.Row().Style(s.Of(
		s.Width(s.Fill), s.Justify(s.Center), s.Padding(4, 0),
	)).Children(func() {
		label := "加载更多历史消息"
		if snap.MsgLoadingMore {
			label = "正在加载…"
		}
		ui.Button(label).Style(s.Of(
			s.Padding(5, 12), s.Radius(kitRadiusInner),
			s.Background(p.Elevated), s.TextColor(p.Ink),
			s.BorderWidth(1), s.BorderColor(p.Line),
			s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)),
			s.Cursor(s.CursorPointer),
		)).Disabled(func() bool { return snap.MsgLoadingMore }).OnClick(lc.LoadMoreMessages)
	})
}

func livePaginatedHistoryPanelDraw(a *App) {
	lc := liveFor(a)
	if lc == nil {
		return
	}
	// The shell remounts this panel on route changes. Sample the route for
	// its palette without creating another reactive dependency in the panel.
	light := a.page.Peek() == 1
	p := palette(light)

	querySig := a.Local("live.history.query", func() any { return ui.NewSignal("") }).(*ui.Signal[string])
	filterSig := a.Local("live.history.filter", func() any { return ui.NewSignal(0) }).(*ui.Signal[int])
	newTopicOpen := a.Local("live.history.newtopic.open", func() any { return ui.NewSignal(false) }).(*ui.Signal[bool])
	newTopicTitle := a.Local("live.history.newtopic.title", func() any { return ui.NewSignal("") }).(*ui.Signal[string])

	ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill), s.Direction(s.Vertical),
		s.Padding(14), s.Gap(10), s.Background(p.Card),
	)).Children(func() {
		ui.Row().Style(s.Of(
			s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(6),
		)).Children(func() {
			ui.Text("服务端会话").Style(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeHeading)), s.FontWeight(s.Semibold), s.TextColor(p.Ink),
			)
			ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Gap(6))).Children(func() {
				ui.Button("新建专题").Style(s.Of(
					s.Padding(4, 8), s.Radius(kitRadiusInner),
					s.Background(p.Elevated), s.TextColor(p.Ink),
					s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)),
					s.Cursor(s.CursorPointer),
				)).OnClick(func() { newTopicOpen.Set(!newTopicOpen.Peek()) })
				ui.Button("刷新").Style(s.Of(
					s.Padding(4, 8), s.Radius(kitRadiusInner),
					s.Background(p.Elevated), s.TextColor(p.Ink),
					s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)),
					s.Cursor(s.CursorPointer),
				)).OnClick(lc.Refresh)
			})
		})

		ui.Show(newTopicOpen, func() {
			ui.Row().Style(s.Of(
				s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6),
			)).Children(func() {
				in := ui.TextInput(newTopicTitle).Placeholder("输入专题标题…")
				in.Label("专题标题")
				in.Style(s.Of(
					s.Grow(1), s.MinWidth(0), s.Height(30), s.Padding(0, 8),
					s.Radius(kitRadiusInner), s.Background(p.Elevated),
					s.BorderWidth(1), s.BorderColor(p.Line),
					s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(p.Ink),
				))
				ui.Button("创建").Style(s.Of(
					s.Height(30), s.Padding(0, 10), s.Radius(kitRadiusInner),
					s.Background(p.Ink), s.TextColor(p.OnAccent()),
					s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)),
					s.Cursor(s.CursorPointer),
				)).OnClick(func() {
					title := strings.TrimSpace(newTopicTitle.Peek())
					if title == "" {
						return
					}
					lc.CreateTopic(title, func(_ liveSession, err error) {
						if err == nil {
							newTopicTitle.Set("")
							newTopicOpen.Set(false)
							a.GoTo(1)
						}
					})
				})
			})
		})

		ui.Row().Style(s.Of(
			s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8),
		)).Children(func() {
			kitSegmented(light, []string{"进行中", "全部", "已归档"}, filterSig)
		})

		ui.Row().Style(s.Of(
			s.Width(s.Fill), s.Height(kitInputHeight), s.NoShrink(true),
			s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8),
			s.Padding(0, 10), s.Radius(kitRadiusField), s.Background(p.Veil(0.04)),
		)).Children(func() {
			icon("search", 14, p.Subtle)
			in := ui.TextInput(querySig).Placeholder("搜索会话…")
			in.Label("搜索会话")
			in.Style(s.Of(
				s.Grow(1), s.MinWidth(0), s.Height(30), s.MinHeight(0), s.Padding(0),
				s.Background(s.Transparent), s.BorderWidth(0), s.BorderColor(s.Transparent),
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(p.Ink),
				s.PlaceholderColor(p.Subtle), s.CaretColor(p.Ink),
			))
		})

		ui.ScrollView().Style(s.Of(
			s.Width(s.Fill), s.Grow(1), s.MinHeight(0),
		)).Children(func() {
			ui.Dynamic(func() {
				_ = lc.Watch()
				q := strings.ToLower(strings.TrimSpace(querySig.Get()))
				mode := filterSig.Get()
				snap := lc.Snapshot()
				sessions := snap.Sessions
				hasMain := false
				for _, sess := range sessions {
					if sess.ID == liveDefaultSession {
						hasMain = true
						break
					}
				}
				if !hasMain {
					sessions = append([]liveSession{{
						ID:    liveDefaultSession,
						Title: "Mio 主聊",
						Role:  "private",
					}}, sessions...)
				}
				var filtered []liveSession
				for _, sess := range sessions {
					if mode == 0 && sess.Archived {
						continue
					}
					if mode == 2 && !sess.Archived {
						continue
					}
					title := sess.Title
					if title == "" {
						title = sess.ID
					}
					if q != "" && !strings.Contains(strings.ToLower(title), q) && !strings.Contains(strings.ToLower(sess.Role), q) {
						continue
					}
					filtered = append(filtered, sess)
				}
				ui.Column().Style(s.Of(
					s.Width(s.Fill), s.Direction(s.Vertical), s.Gap(4),
				)).Children(func() {
					if len(filtered) == 0 {
						ui.Text("没有匹配的会话").Style(
							s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(p.Subtle),
						)
						return
					}
					for _, sess := range filtered {
						sess := sess
						title := liveSessionDisplayTitle(sess)
						projID := ""
						if sess.ProjectID != nil {
							projID = *sess.ProjectID
						}
						active := sess.ID == snap.SessionID && projID == snap.ProjectID
						bg := s.Transparent
						if active {
							bg = p.Active()
						}
						ui.Row().Style(s.Of(
							s.Width(s.Fill), s.Padding(8, 10), s.Radius(kitRadiusInner),
							s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(6),
							s.Background(bg), s.Cursor(s.CursorPointer),
							s.Hover(s.Background(p.Hover())),
						)).OnClick(func() {
							lc.OpenSession(projID, sess.ID)
							a.GoTo(1)
						}).Children(func() {
							ui.Text(title).Style(
								s.Grow(1), s.MinWidth(0), s.Font(kitFontSans), s.FontSize(kitFont(kitSizeBody)),
								s.TextColor(p.Ink), s.MaxLines(1), s.Ellipsis("…"),
							)
							ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.NoShrink(true))).Children(func() {
								ui.Text(liveRoleLabel(sess.Role)).Style(
									s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(p.Subtle),
								)
								if sess.Role == "topic" && lc.HasMethod("session.edit") {
									archLabel := "归档"
									nextArch := true
									if sess.Archived {
										archLabel = "恢复"
										nextArch = false
									}
									liveInlineAction(p, archLabel, func() {
										lc.EditTopic(sess.ID, sess.Revision, nil, &nextArch)
									})
								}
							})
						})
					}
					if snap.HasMoreSessions {
						ui.Row().Style(s.Of(
							s.Width(s.Fill), s.Justify(s.Center), s.Padding(6, 0),
						)).Children(func() {
							label := "加载更多会话"
							if snap.SessLoadingMore {
								label = "正在加载…"
							}
							ui.Button(label).Style(s.Of(
								s.Padding(4, 10), s.Radius(kitRadiusInner),
								s.Background(p.Elevated), s.TextColor(p.Ink),
								s.BorderWidth(1), s.BorderColor(p.Line),
								s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)),
								s.Cursor(s.CursorPointer),
							)).Disabled(func() bool { return snap.SessLoadingMore }).OnClick(lc.LoadMoreSessions)
						})
					}
				})
			})
		})
	})
}
