package main

// 实时模式第 19 页「站长」：显示本机服务、原生运行时、模型与项目工具的真实连接状态，
// 提供 MIO_CONFIG / --config 本机配置指引、未连接排队说明、显式刷新入口、
// 常用设置跳转（模型/预算/外观）与回到当前会话。
//
// 本文件仅在 liveFor(a) != nil 时通过 registerLivePage(ownerPage, ...) 生效，
// 不修改演示模式 page19_owner.go，不展示或保存真实密钥、连接 URL 或个人路径，
// 不提供演示重置、测试模型或接管已有实例操作。

import (
	"encoding/json"
	"fmt"
	"strings"
	"sync"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const liveOwnerLocalKey = "live.owner"

func init() {
	registerLivePage(ownerPage, liveOwnerDraw)
}

type liveOwnerModelItem struct {
	Provider       string   `json:"provider"`
	Model          string   `json:"model"`
	Thinking       []string `json:"thinking"`
	EstimateMicros int64    `json:"estimateMicros"`
}

type liveOwnerState struct {
	app *App
	lc  *liveClient

	mu               sync.Mutex
	initialized      bool
	refreshing       bool
	catalogLoading   bool
	catalogLoaded    bool
	catalogAttempted bool
	catalogErr       string
	models           []liveOwnerModelItem
	lastActionNote   string
	lastActionTone   kitTone

	rev *ui.Signal[uint64]
}

func liveOwnerStateFor(a *App, lc *liveClient) *liveOwnerState {
	if a == nil {
		return nil
	}
	st, _ := a.Local(liveOwnerLocalKey, func() any {
		return &liveOwnerState{
			app: a,
			lc:  lc,
			rev: ui.NewSignal(uint64(0)),
		}
	}).(*liveOwnerState)
	if st == nil {
		return &liveOwnerState{
			app: a,
			lc:  lc,
			rev: ui.NewSignal(uint64(0)),
		}
	}
	if st.lc != lc {
		st.lc = lc
	}
	if st.rev == nil {
		st.rev = ui.NewSignal(uint64(0))
	}
	return st
}

func (st *liveOwnerState) bump() {
	if st == nil || st.rev == nil {
		return
	}
	st.rev.Set(st.rev.Peek() + 1)
}

func (st *liveOwnerState) ensureInit() {
	if st == nil || st.lc == nil {
		return
	}
	st.mu.Lock()
	if st.initialized {
		st.mu.Unlock()
		return
	}
	st.initialized = true
	st.mu.Unlock()

	snap := st.lc.Snapshot()
	if snap.Status.Connected && snap.Status.Available {
		st.fetchCatalog()
	}
}

func (st *liveOwnerState) refresh() {
	if st == nil || st.lc == nil {
		return
	}
	st.mu.Lock()
	if st.refreshing {
		st.mu.Unlock()
		return
	}
	st.refreshing = true
	st.catalogAttempted = false
	st.lastActionNote = "正在核对本机服务与模型状态…"
	st.lastActionTone = kitToneNeutral
	st.mu.Unlock()
	st.bump()

	st.lc.Refresh()
	st.lc.Call("service.status", "", struct{}{}, "", func(raw json.RawMessage, err error) {
		if err != nil {
			st.mu.Lock()
			st.refreshing = false
			st.catalogLoaded = false
			st.models = nil
			st.catalogErr = ""
			st.lastActionNote = "未能连接到本机服务：" + liveOwnerSanitizeErr(err)
			st.lastActionTone = kitToneErr
			st.mu.Unlock()
			st.bump()
			return
		}
		var res struct {
			Available bool   `json:"available"`
			Reason    string `json:"reason"`
			Workspace bool   `json:"workspace"`
			Cursor    int64  `json:"cursor"`
		}
		_ = json.Unmarshal(raw, &res)

		st.mu.Lock()
		st.refreshing = false
		if !res.Available {
			st.catalogLoaded = false
			st.models = nil
			st.catalogErr = ""
			st.lastActionNote = "已连接本机数据服务，原生运行时暂未就绪。"
			st.lastActionTone = kitToneWarn
			st.mu.Unlock()
			st.bump()
			return
		}
		st.lastActionNote = "正在核对可用模型目录…"
		st.lastActionTone = kitToneNeutral
		st.mu.Unlock()
		st.bump()
		st.fetchCatalog()
	})
}

func (st *liveOwnerState) fetchCatalog() {
	if st == nil || st.lc == nil {
		return
	}
	st.mu.Lock()
	if st.catalogLoading {
		st.mu.Unlock()
		return
	}
	st.catalogLoading = true
	st.catalogAttempted = true
	st.catalogErr = ""
	st.mu.Unlock()
	st.bump()

	st.lc.Call("model.catalog", "", struct{}{}, "", func(raw json.RawMessage, err error) {
		st.mu.Lock()
		st.catalogLoading = false
		if err != nil {
			st.catalogLoaded = false
			st.models = nil
			st.catalogErr = liveOwnerSanitizeErr(err)
			st.lastActionNote = "模型目录读取失败：" + st.catalogErr
			st.lastActionTone = kitToneWarn
			st.mu.Unlock()
			st.bump()
			return
		}
		var items []liveOwnerModelItem
		if uErr := json.Unmarshal(raw, &items); uErr != nil {
			st.catalogLoaded = false
			st.models = nil
			st.catalogErr = "模型目录格式异常"
			st.lastActionNote = "模型目录解析失败。"
			st.lastActionTone = kitToneWarn
			st.mu.Unlock()
			st.bump()
			return
		}
		st.catalogLoaded = true
		st.models = items
		st.catalogErr = ""
		if len(items) == 0 {
			st.lastActionNote = "服务与运行时已连接，但尚未配置可用模型。"
			st.lastActionTone = kitToneWarn
		} else {
			st.lastActionNote = fmt.Sprintf("服务状态已更新，已识别 %d 个可用模型。", len(items))
			st.lastActionTone = kitToneOK
		}
		st.mu.Unlock()
		st.bump()
	})
}

func liveOwnerSanitizeErr(err error) string {
	if err == nil {
		return ""
	}
	return liveOwnerSanitizeMsg(formatLiveError(err))
}

func liveOwnerSanitizeMsg(msg string) string {
	msg = strings.TrimSpace(msg)
	if msg == "" {
		return "连接失败"
	}
	lower := strings.ToLower(msg)
	switch {
	case strings.Contains(lower, "connection refused") || strings.Contains(lower, "connectex") || strings.Contains(lower, "dial tcp"):
		return "本机服务暂不可达（连接被拒绝）"
	case strings.Contains(lower, "timeout") || strings.Contains(lower, "deadline exceeded"):
		return "本机服务响应超时"
	case strings.Contains(lower, "unauthenticated"):
		return "服务认证失败，请核对 MIO_TOKEN"
	case strings.Contains(lower, "unavailable"):
		return "原生运行时暂不可用"
	case strings.Contains(lower, "127.0.0.1") || strings.Contains(lower, "http://") || strings.Contains(lower, "https://") || strings.Contains(lower, "ws://") || strings.Contains(msg, ":\\") || strings.Contains(msg, ":/"):
		return "本机服务连接异常，请核对启动参数后重试"
	default:
		return msg
	}
}

func liveOwnerDraw(a *App) {
	lc := liveFor(a)
	if lc == nil {
		return
	}
	st := liveOwnerStateFor(a, lc)
	st.ensureInit()

	c := palette(false)
	size := ui.Current().Size()

	ui.Watch(lc.Watch, func(_, _ uint64) {
		snap := lc.Snapshot()
		st.mu.Lock()
		attempted := st.catalogAttempted
		loading := st.catalogLoading
		st.mu.Unlock()
		if snap.Status.Connected && snap.Status.Available && !attempted && !loading {
			st.fetchCatalog()
		}
	})

	ui.Column().Style(
		s.Width(s.Fill), s.Height(s.Fill), s.Direction(s.Vertical),
		s.Background(c.Card), s.Font(kitFontSans),
	).Children(func() {
		liveOwnerNotice(st, c)
		ui.ScrollView().Style(s.Of(
			s.Width(s.Fill), s.Grow(1), s.MinHeight(0),
			s.PaddingTop(func() float32 {
				if size.Get().Width <= shellNarrowMax {
					return 20
				}
				return 28
			}),
			s.PaddingBottom(func() float32 {
				if size.Get().Width <= shellNarrowMax {
					return 40
				}
				return 48
			}),
			s.PaddingLeft(func() float32 {
				if size.Get().Width <= shellNarrowMax {
					return 18
				}
				return 40
			}),
			s.PaddingRight(func() float32 {
				if size.Get().Width <= shellNarrowMax {
					return 18
				}
				return 40
			}),
		)).Children(func() {
			ui.Column().Style(
				s.Width(s.Fill), s.MaxWidth(720), s.AlignSelf(s.Center), s.Gap(20),
			).Children(func() {
				liveOwnerHeader(a, lc, st, c)
				liveOwnerStatusSection(lc, st, c)
				liveOwnerQueueNotice(lc, st, c)
				liveOwnerConfigGuide(c)
				liveOwnerNavSection(a, lc, c)
				liveOwnerAboutSection(c)
			})
		})
	})
}

func liveOwnerNotice(st *liveOwnerState, c Colors) {
	ui.Dynamic(func() {
		_ = st.rev.Get()
		st.mu.Lock()
		msg := strings.TrimSpace(st.lastActionNote)
		tone := st.lastActionTone
		st.mu.Unlock()
		if msg == "" {
			return
		}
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

func liveOwnerHeader(a *App, lc *liveClient, st *liveOwnerState, c Colors) {
	ui.Row().Style(s.Of(
		s.Width(s.Fill), s.PaddingBottom(18),
		s.BorderWidth(0, 0, 1, 0), s.BorderColor(c.Line),
		s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween),
		s.Gap(12), s.Wrap(true),
	)).Children(func() {
		ui.Column().Style(s.Grow(1), s.MinWidth(180)).Children(func() {
			ui.Text("站长").Style(
				s.FontSize(kitFont(20)), s.FontWeight(s.Semibold), s.LetterSpacing(-0.4),
				s.LineHeight(1.5), s.TextColor(c.Ink),
			)
			ui.Text("核对本机数据服务、原生运行时、模型与项目工具状态。").Style(
				s.FontSize(kitFont(13)), s.LineHeight(1.5), s.TextColor(c.Subtle), s.MarginTop(4),
			)
		})
		ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.Wrap(true), s.NoShrink(true),
		)).Children(func() {
			ui.Dynamic(func() {
				_ = lc.Watch()
				_ = st.rev.Get()
				snap := lc.Snapshot()
				st.mu.Lock()
				busy := st.refreshing || st.catalogLoading
				st.mu.Unlock()
				btnLabel := "刷新状态"
				if !snap.Status.Connected && !snap.Status.Connecting {
					btnLabel = "重试连接"
				}
				kitButtonWith(false, kitBtnSecondary, btnLabel, func() {
					st.refresh()
				}, func() {
					icon("rotate-ccw", 13, c.Muted)
					ui.Text(btnLabel)
				}).Disabled(busy)
			})
			kitButtonWith(false, kitBtnPrimary, "回到当前会话", func() {
				a.GoTo(1)
			}, func() {
				icon("message-square", 13, c.OnAccent())
				ui.Text("回到当前会话")
			})
		})
	})
}

func liveOwnerStatusSection(lc *liveClient, st *liveOwnerState, c Colors) {
	ui.Column().Style(s.Width(s.Fill)).Children(func() {
		kitSectionTitle(false, "服务与能力状态").Style(s.LineHeight(1.5))
		ui.Dynamic(func() {
			_ = lc.Watch()
			_ = st.rev.Get()
			snap := lc.Snapshot()
			status := snap.Status

			st.mu.Lock()
			catLoading := st.catalogLoading
			catLoaded := st.catalogLoaded
			catErr := st.catalogErr
			models := append([]liveOwnerModelItem(nil), st.models...)
			st.mu.Unlock()

			overallText, overallTone := liveOwnerOverallBadge(status, catLoaded, len(models))
			dataText, dataTone := liveOwnerDataBadge(status)
			runtimeText, runtimeTone := liveOwnerRuntimeBadge(status)
			modelText, modelTone := liveOwnerModelBadge(status, catLoading, catLoaded, catErr, models)
			toolsText, toolsTone := liveOwnerToolsBadge(status)

			ui.Column().Style(s.Of(
				s.Width(s.Fill), s.Padding(14, 16), s.Radius(10),
				s.Background(c.Well), s.BorderWidth(1), s.BorderColor(c.Strong), s.Gap(10),
			)).Children(func() {
				ui.Row().Style(s.Of(
					s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center),
					s.Justify(s.SpaceBetween), s.Gap(12), s.Wrap(true),
				)).Children(func() {
					ui.Text("当前连接概览").Style(
						s.Font(kitFontSans), s.FontSize(kitFont(kitSizeBody)), s.FontWeight(s.Medium),
						s.LineHeight(1.5), s.TextColor(c.Ink),
					)
					kitStatus(false, overallTone, overallText)
				})

				liveOwnerStatusRow("数据服务", dataText, dataTone, liveOwnerDataDetail(status), c)
				liveOwnerStatusRow("原生运行时", runtimeText, runtimeTone, liveOwnerRuntimeDetail(status), c)
				liveOwnerStatusRow("可用模型", modelText, modelTone, liveOwnerModelDetail(status, catLoading, catLoaded, catErr, models), c)
				liveOwnerStatusRow("项目工具", toolsText, toolsTone, liveOwnerToolsDetail(status), c)
			})
		})
	})
}

func liveOwnerStatusRow(label, badge string, tone kitTone, detail string, c Colors) {
	ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Padding(8, 0),
		s.BorderWidth(1, 0, 0, 0), s.BorderColor(c.Line), s.Gap(4),
	)).Children(func() {
		ui.Row().Style(s.Of(
			s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center),
			s.Justify(s.SpaceBetween), s.Gap(10), s.Wrap(true),
		)).Children(func() {
			ui.Text(label).Style(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Medium),
				s.LineHeight(1.5), s.TextColor(c.Ink),
			)
			kitStatus(false, tone, badge)
		})
		if detail != "" {
			ui.Text(detail).Style(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)),
				s.LineHeight(1.5), s.TextColor(c.Subtle), s.FontFeatures("tnum"),
			)
		}
	})
}

func liveOwnerOverallBadge(st liveServiceStatus, catLoaded bool, modelCount int) (string, kitTone) {
	if !st.Connected {
		if st.Connecting {
			return "连接中", kitToneNeutral
		}
		return "未连接", kitToneErr
	}
	if !st.Available {
		return "仅数据服务", kitToneWarn
	}
	if catLoaded && modelCount == 0 {
		return "已连接（未配置模型）", kitToneWarn
	}
	return "已连接", kitToneOK
}

func liveOwnerDataBadge(st liveServiceStatus) (string, kitTone) {
	if st.Connected {
		return "已连接", kitToneOK
	}
	if st.Connecting {
		return "连接中", kitToneNeutral
	}
	return "未连接", kitToneErr
}

func liveOwnerDataDetail(st liveServiceStatus) string {
	if st.Connected {
		if st.ContractLoaded {
			return fmt.Sprintf("本机服务契约已核对，事件游标 %d。", st.Cursor)
		}
		return fmt.Sprintf("已连接到本机数据服务，事件游标 %d。", st.Cursor)
	}
	if st.Connecting {
		return "正在向本机独立服务读取契约与状态。"
	}
	if strings.TrimSpace(st.LastError) != "" {
		return "连接异常：" + liveOwnerSanitizeMsg(st.LastError)
	}
	return "尚未连接到本机 Mio 数据服务，请确认启动器或服务端口状态后点击重试。"
}

func liveOwnerRuntimeBadge(st liveServiceStatus) (string, kitTone) {
	if !st.Connected {
		return "未知（服务未连接）", kitToneNeutral
	}
	if st.Available {
		return "已就绪", kitToneOK
	}
	return "未连接", kitToneWarn
}

func liveOwnerRuntimeDetail(st liveServiceStatus) string {
	if !st.Connected {
		return "需先连接本机数据服务，才能核对原生运行时可用性。"
	}
	if st.Available {
		return "原生会话与模型运行时在线，可正常处理日常对话与交办。"
	}
	reason := strings.TrimSpace(st.Reason)
	if reason == "" {
		reason = "运行时离线，等待连接"
	}
	return "当前状态：" + reason + "。可继续查看历史、管理项目或先发送排队消息。"
}

func liveOwnerModelBadge(st liveServiceStatus, loading, loaded bool, catErr string, models []liveOwnerModelItem) (string, kitTone) {
	if !st.Connected {
		return "未连接", kitToneNeutral
	}
	if !st.Available {
		return "等待运行时", kitToneWarn
	}
	if loading {
		return "读取中", kitToneNeutral
	}
	if catErr != "" {
		return "读取失败", kitToneWarn
	}
	if !loaded {
		return "待刷新", kitToneNeutral
	}
	if len(models) == 0 {
		return "未配置模型", kitToneWarn
	}
	return fmt.Sprintf("可用 %d 个", len(models)), kitToneOK
}

func liveOwnerModelDetail(st liveServiceStatus, loading, loaded bool, catErr string, models []liveOwnerModelItem) string {
	if !st.Connected {
		return "数据服务未连接，暂无法读取模型目录。"
	}
	if !st.Available {
		return "原生运行时未就绪时无法列出模型，日常模型消息将进入排队。"
	}
	if loading {
		return "正在通过 model.catalog 核对可用模型…"
	}
	if catErr != "" {
		return "未能读取 model.catalog：" + catErr
	}
	if !loaded {
		return "点击右上角「刷新状态」核对当前可用模型。"
	}
	if len(models) == 0 {
		return "未发现可用日常模型。请在服务端配置 runtime 后刷新，未配置前消息会排队。"
	}
	limit := len(models)
	if limit > 4 {
		limit = 4
	}
	names := make([]string, 0, limit)
	for i := 0; i < limit; i++ {
		item := models[i]
		if item.Provider != "" && item.Model != "" {
			names = append(names, item.Provider+"/"+item.Model)
		} else if item.Model != "" {
			names = append(names, item.Model)
		}
	}
	summary := strings.Join(names, "、")
	if len(models) > limit {
		summary += fmt.Sprintf(" 等共 %d 个", len(models))
	}
	return "当前模型：" + summary
}

func liveOwnerToolsBadge(st liveServiceStatus) (string, kitTone) {
	if !st.Connected {
		return "未知", kitToneNeutral
	}
	if st.Workspace {
		return "已启用", kitToneOK
	}
	return "未启用", kitToneNeutral
}

func liveOwnerToolsDetail(st liveServiceStatus) string {
	if !st.Connected {
		return "数据服务未连接，暂无法核对项目工作现场能力。"
	}
	if st.Workspace {
		return "工作现场（文件、受限终端、受限浏览器）已启用，具体权限按各项目授权生效。"
	}
	return "当前仅启用数据服务；如需项目工具，请在服务端配置中开启 workspace 与 trustedRoots。"
}

func liveOwnerQueueNotice(lc *liveClient, st *liveOwnerState, c Colors) {
	ui.Dynamic(func() {
		_ = lc.Watch()
		_ = st.rev.Get()
		snap := lc.Snapshot()
		st.mu.Lock()
		catLoaded := st.catalogLoaded
		modelCount := len(st.models)
		st.mu.Unlock()

		showWarn := !snap.Status.Connected || !snap.Status.Available || (catLoaded && modelCount == 0)
		tone := kitToneNeutral
		title := "消息排队与恢复机制"
		body := "当原生运行时暂时离线或未配置日常模型时，发送的消息会以「排队中（queued）」保存在当前会话中，不会丢失，待运行时就绪后自动投递。"
		if !snap.Status.Connected {
			tone = kitToneErr
			title = "当前未连接：消息与草稿保护"
			body = "本机数据服务未连接。草稿会暂存在独立客户端目录中；请核对启动参数后点击「重试连接」，连接恢复后可继续发送。"
		} else if !snap.Status.Available {
			tone = kitToneWarn
			title = "仅数据服务就绪：日常模型消息会排队"
			body = "原生运行时尚未连接或未配置日常模型。此时在会话中发送消息不会报错丢弃，而是以「排队中（queued）」留在原会话，待运行时与模型就绪后继续处理。"
		} else if catLoaded && modelCount == 0 {
			tone = kitToneWarn
			title = "未配置日常模型：消息会进入排队"
			body = "未检测到可用模型，发送的日常消息将保持排队等待；请在服务端配置有效模型后点击「刷新状态」。"
		}
		_ = showWarn

		ui.Column().Style(s.Width(s.Fill)).Children(func() {
			kitSectionTitle(false, "排队与重试说明").Style(s.LineHeight(1.5))
			ui.Column().Style(s.Of(
				s.Width(s.Fill), s.Padding(14, 16), s.Radius(10),
				s.Background(c.Well), s.BorderWidth(1),
				s.BorderColor(kitToneColor(false, tone)), s.Gap(6),
			)).Children(func() {
				ui.Row().Style(s.Of(
					s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8),
				)).Children(func() {
					kitDot(false, tone)
					ui.Text(title).Style(
						s.Grow(1), s.MinWidth(0), s.Font(kitFontSans), s.FontSize(kitFont(kitSizeBody)),
						s.FontWeight(s.Medium), s.LineHeight(1.5), s.TextColor(kitToneText(false, tone)),
					)
				})
				ui.Text(body).Style(
					s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5),
					s.TextColor(c.Muted),
				)
			})
		})
	})
}

func liveOwnerConfigGuide(c Colors) {
	ui.Column().Style(s.Width(s.Fill)).Children(func() {
		kitSectionTitle(false, "本机配置指引").Style(s.LineHeight(1.5))
		ui.Column().Style(s.Of(
			s.Width(s.Fill), s.Padding(14, 16), s.Radius(10),
			s.Background(c.Well), s.BorderWidth(1), s.BorderColor(c.Strong), s.Gap(8),
		)).Children(func() {
			p19KVRow("配置参数", "--config <服务端配置.json> 或环境变量 MIO_CONFIG", c)
			p19KVRow("连接已有", "--port <端口> 并设置进程环境变量 MIO_TOKEN", c)
			p19KVRow("启动入口", "scripts\\start-mio-desktop.cmd", c)
			p19KVRow("状态目录", "MIO_CLIENT_DIR（默认应用配置目录下的 Mio/live）", c)
			ui.Text("未配置运行时或项目工具时，将已授权的服务端 JSON 配置路径通过 --config 或 MIO_CONFIG 传入启动器；若需连接已运行的本机服务，传入 --port 与 MIO_TOKEN 即可，不会接管或关闭已有实例。界面绝不展示或保存真实密钥、连接 URL 或个人本机路径。").Style(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5),
				s.TextColor(c.Subtle), s.MarginTop(4),
			)
		})
	})
}

func liveOwnerNavSection(a *App, lc *liveClient, c Colors) {
	snap := lc.Snapshot()
	sessLabel := snap.SessionID
	if sessLabel == "" {
		sessLabel = liveDefaultSession
	}
	if snap.ProjectID != "" {
		sessLabel = snap.ProjectID + " / " + sessLabel
	}

	ui.Column().Style(s.Width(s.Fill)).Children(func() {
		kitSectionTitle(false, "常用设置与会话").Style(s.LineHeight(1.5))
		ui.Column().Style(s.Of(
			s.Width(s.Fill), s.Padding(14, 16), s.Radius(10),
			s.Background(c.Well), s.BorderWidth(1), s.BorderColor(c.Strong), s.Gap(10),
		)).Children(func() {
			p19KVRow("当前会话", sessLabel, c)
			ui.Row().Style(s.Of(
				s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center),
				s.Gap(8), s.Wrap(true),
			)).Children(func() {
				kitButton(false, kitBtnSecondary, "模型设置", func() { a.GoTo(7) })
				kitButton(false, kitBtnSecondary, "用量与预算", func() { a.GoTo(15) })
				kitButton(false, kitBtnSecondary, "外观与快捷键", func() { a.GoTo(prefsPage) })
				kitButton(false, kitBtnSecondary, "返回会话", func() { a.GoTo(1) })
			})
		})
	})
}

func liveOwnerAboutSection(c Colors) {
	ui.Column().Style(s.Width(s.Fill)).Children(func() {
		kitSectionTitle(false, "关于 Mio").Style(s.LineHeight(1.5))
		ui.Column().Style(s.Of(
			s.Width(s.Fill), s.Padding(14, 16), s.Radius(10),
			s.Background(c.Well), s.BorderWidth(1), s.BorderColor(c.Strong),
		)).Children(func() {
			p19KVRow("应用", "Mio 桌面端", c)
			p19KVRow("运行模式", "实时服务模式（本机服务）", c)
			p19KVRow("界面", "Windows 原生界面（MyGo）", c)
			p19KVRow("数据边界", "以本机 Mio 服务为准，不混入演示数据", c)
			ui.Text("不嵌入 WebView，不修改 Pi Roam 基座，不接管或切换正式实例，不混入本地演示数据。").Style(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5),
				s.TextColor(c.Subtle), s.MarginTop(8),
			)
		})
	})
}
