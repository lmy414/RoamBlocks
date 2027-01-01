package main

import (
	"fmt"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/lmy414/RoamBlocks/apps/desktop/internal/desktopupdate"
)

func desktopReleaseVersion(r *desktopupdate.Release) string { return "v" + r.Version }

// Drawn by the settings route; the lightweight entry uses the same state.
func drawDesktopReleasePage(a *App) {
	st := desktopReleaseFor(a)
	light := palette(false).IsLight()
	p := palette(light)
	ui.ScrollView().Style(s.Of(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Padding(20, 24, 28))).Children(func() {
		ui.Column().Style(s.Of(s.Width(s.Fill), s.MaxWidth(720), s.AlignSelf(s.Center), s.Gap(16))).Children(func() {
			kitTitle(light, "版本与更新")
			ui.Dynamic(func() {
				if st == nil {
					kitBody(light, "此运行方式不支持桌面更新。")
					return
				}
				_ = st.rev.Get()
				drawDesktopReleaseSummary(st, light, false)
				if st.latest != nil {
					desktopReleaseRule(p)
					kitSectionTitle(light, "更新说明")
					if notes := strings.TrimSpace(st.latest.Notes); notes != "" {
						kitBody(light, notes).Style(s.Width(s.Fill))
					} else {
						kitSub(light, "此版本未提供更新说明。")
					}
				}
				if prev := st.status.Previous; prev != nil {
					desktopReleaseRule(p)
					kitSectionTitle(light, "上一版本")
					desktopReleaseVersionRow(light, prev)
					desktopReleaseAction(light, kitBtnSecondary, "回退到此版本", st.ready && st.phase == releaseIdle, func() { st.openConfirm(true) })
				}
			})
		})
	})
}

func desktopReleaseRule(p Colors) {
	ui.Box().Style(s.Of(s.Width(s.Fill), s.Height(1), s.NoShrink(true), s.Background(p.Line)))
}

func desktopReleaseVersionRow(light bool, release *desktopupdate.Release) {
	ui.Row().Style(s.Of(s.Width(s.Fill), s.Align(s.Center), s.Gap(8))).Children(func() {
		kitLabel(light, desktopReleaseVersion(release))
		if release.Commit != "" {
			kitMono(light, release.Commit[:min(8, len(release.Commit))])
		}
	})
}

func drawDesktopReleaseSummary(st *desktopReleaseState, light, compact bool) {
	if st.status.Current == nil {
		if st.notice != "" {
			kitBody(light, st.notice)
		} else {
			kitBody(light, "此运行方式不支持桌面更新。")
		}
		return
	}
	kitSub(light, "当前版本 · 稳定通道")
	desktopReleaseVersionRow(light, st.status.Current)
	if st.latest != nil {
		kitSub(light, "可用版本")
		desktopReleaseVersionRow(light, st.latest)
	}
	if st.status.RolledBack != "" {
		kitBody(light, "v"+st.status.RolledBack+" 未能就绪，已恢复到原版本。")
	}
	if st.startupError != "" {
		kitBody(light, st.startupError)
	}
	if st.notice != "" {
		kitBody(light, desktopReleaseNotice(st))
	}
	enabled := st.phase == releaseIdle
	if st.phase == releaseChecking || st.phase == releasePreparing {
		desktopReleaseAction(light, kitBtnSecondary, "取消", true, st.interrupt)
		return
	}
	switch {
	case st.prepared != nil:
		desktopReleaseAction(light, kitBtnPrimary, "重启更新…", enabled && st.ready, func() { st.openConfirm(false) })
	case st.latest != nil:
		desktopReleaseAction(light, kitBtnPrimary, "准备更新", enabled && st.ready, st.prepare)
	default:
		desktopReleaseAction(light, kitBtnPrimary, "检查更新", enabled, st.check)
	}
	if st.latest != nil && !compact {
		desktopReleaseAction(light, kitBtnGhost, "重新检查", enabled, st.check)
	}
}

func desktopReleaseNotice(st *desktopReleaseState) string {
	if st.phase == releasePreparing {
		switch st.progress.Phase {
		case "copy":
			if st.progress.Total > 0 {
				return fmt.Sprintf("正在复制更新包… %d%%", min(100, 100*st.progress.Bytes/st.progress.Total))
			}
			return "正在复制更新包…"
		case "verify":
			return "正在校验更新包…"
		case "extract":
			return "正在解包…"
		}
	}
	return st.notice
}

func desktopReleaseAction(light bool, kind kitButtonKind, label string, enabled bool, click func()) {
	kitTouchButton(light, kind, label, click).Disabled(!enabled).Style(s.AlignSelf(s.Start))
}

func drawDesktopReleaseOverlays(a *App) {
	st := desktopReleaseFor(a)
	if st == nil {
		return
	}
	c := ui.Current()
	// Prepare exposes in-process progress, so no disk/RPC work runs here.
	ui.Effect(func() {
		_ = st.rev.Get()
		if st.phase != releasePreparing {
			return
		}
		ui.OnCleanup(c.After(120*time.Millisecond, func() {
			st.progress = st.manager.Progress()
			st.touch()
		}))
	})
	light := palette(false).IsLight()
	p := palette(light)
	ui.DialogBase(st.panel, func(backdrop, panel ui.Element) {
		backdrop.Style(s.Background(s.Transparent), s.Direction(s.Vertical), s.Align(s.Start), s.Justify(s.End),
			s.Dynamic(func() s.Attr {
				if c.Size().Get().Width <= shellNarrowMax {
					return s.Padding(12, 12, 62, 12)
				}
				return s.Padding(12, 12, 62, kitRailWidth)
			}))
		panel.Label("版本更新").Style(s.Of(s.Width(328), s.MaxWidth(s.Fill), s.MaxHeight(s.Fill), s.Overflow(s.Scroll), s.Direction(s.Vertical), s.Gap(8),
			s.Padding(14), s.Radius(kitRadiusInner), s.Background(p.Elevated), s.BorderWidth(1), s.BorderColor(p.Line),
			s.Shadow(s.BoxShadow{Y: 10, Blur: 30, Color: s.RGBA(0, 0, 0, 0.35)})))
		panel.Children(func() {
			kitHeading(light, "版本更新")
			ui.Dynamic(func() {
				_ = st.rev.Get()
				drawDesktopReleaseSummary(st, light, true)
			})
			kitTouchButton(light, kitBtnGhost, "版本详情", func() {
				st.panel.Set(false)
				a.GoTo(14)
			})
		})
	})
	ui.Effect(func() {
		_ = st.rev.Get()
		if !st.dialog.Get() && st.phase >= releaseGuarding && !st.closed {
			st.dialog.Set(true)
			st.interrupt()
		}
	})
	ui.DialogBase(st.dialog, func(backdrop, panel ui.Element) {
		backdrop.Style(s.Background(s.RGBA(0, 0, 0, 0.4)), s.Padding(16))
		panel.Label("确认重启").Style(s.Of(s.Width(356), s.MaxWidth(s.Fill), s.Direction(s.Vertical), s.Gap(10),
			s.Padding(16), s.Radius(kitRadiusInner), s.Background(p.Elevated), s.BorderWidth(1), s.BorderColor(p.Line)))
		panel.Children(func() {
			ui.Dynamic(func() {
				_ = st.rev.Get()
				target := st.target(st.rollback)
				if target == nil {
					return
				}
				verb, title := "确认重启更新", "重启并更新到 "
				if st.rollback {
					verb, title = "确认回退并重启", "重启并回退到 "
				}
				kitHeading(light, title+desktopReleaseVersion(target)+"？")
				if st.phase >= releaseGuarding {
					kitBody(light, st.notice)
				} else {
					kitBody(light, "Mio 将关闭并重新打开。若当前还有工作未完成，将保留此窗口。")
				}
				ui.Row().Style(s.Of(s.Width(s.Fill), s.Justify(s.End), s.Gap(6))).Children(func() {
					kitTouchButton(light, kitBtnSecondary, "取消", func() {
						if st.phase == releaseIdle {
							st.dialog.Set(false)
						} else {
							st.interrupt()
						}
					}).Disabled(st.phase == releaseExiting)
					if st.phase == releaseIdle {
						kitTouchButton(light, kitBtnPrimary, verb, func() { st.restart(a) })
					}
				})
			})
		})
	})
}
