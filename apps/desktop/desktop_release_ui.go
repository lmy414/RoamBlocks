package main

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/lmy414/RoamBlocks/apps/desktop/internal/desktopupdate"
)

func init() { registerDesktopReleasePage(drawDesktopReleasePage) }

func desktopReleaseVersion(r *desktopupdate.Release) string { return "v" + r.Version }

// A successful rollback retains the newer version as Previous. The API still
// switches the same slot; the label describes the direction for the user.
func desktopReleaseRestorable(current, target *desktopupdate.Release) bool {
	if current == nil || target == nil {
		return false
	}
	from, to := strings.Split(current.Version, "."), strings.Split(target.Version, ".")
	if len(from) != 3 || len(to) != len(from) {
		return false
	}
	for i := range from {
		x, err := strconv.Atoi(from[i])
		y, otherErr := strconv.Atoi(to[i])
		if err != nil || otherErr != nil {
			return false
		}
		if x != y {
			return y > x
		}
	}
	return false
}

// Drawn by the settings route; the lightweight entry uses the same state.
func drawDesktopReleasePage(a *App) {
	st := desktopReleaseFor(a)
	light := palette(false).IsLight()
	ui.ScrollView().Style(s.Of(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Padding(20, 24, 28))).Children(func() {
		ui.Column().Style(s.Of(s.Width(s.Fill), s.MaxWidth(720), s.AlignSelf(s.Center), s.Gap(14))).Children(func() {
			kitTitle(light, "版本与更新")
			ui.Dynamic(func() {
				if st == nil {
					kitBody(light, "此运行方式不支持桌面更新。")
					return
				}
				_ = st.rev.Get()
				drawDesktopReleaseSummary(st, light, false)
				if st.latest != nil {
					kitSectionTitle(light, "更新说明")
					if notes := strings.TrimSpace(st.latest.Notes); notes != "" {
						kitBody(light, notes).Style(s.Width(s.Fill))
					} else {
						kitSub(light, "此版本未提供更新说明。")
					}
				}
				if prev := st.status.Previous; prev != nil {
					label, title := "回退到此版本", "上一版本"
					if desktopReleaseRestorable(st.status.Current, prev) {
						label, title = "恢复到此版本", "可恢复版本"
					}
					kitSectionTitle(light, title)
					ui.Row().Style(s.Of(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Wrap(true))).Children(func() {
						desktopReleaseVersionRow(light, prev)
						desktopReleaseAction(light, kitBtnSecondary, label, st.ready && st.phase == releaseIdle, func() { st.openConfirm(true) })
					})
				}
			})
		})
	})
}

func desktopReleaseVersionRow(light bool, release *desktopupdate.Release) {
	ui.Row().Style(s.Of(s.Grow(1), s.MinWidth(105), s.Align(s.Center), s.Gap(8))).Children(func() {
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
	ui.Row().Style(s.Of(s.Width(s.Fill), s.Align(s.Center), s.Gap(16), s.Wrap(true))).Children(func() {
		ui.Column().Style(s.Of(s.MinWidth(132), s.Gap(4))).Children(func() {
			kitSub(light, "当前版本 · 稳定通道")
			desktopReleaseVersionRow(light, st.status.Current)
		})
		if st.latest != nil {
			ui.Column().Style(s.Of(s.MinWidth(104), s.Gap(4))).Children(func() {
				kitSub(light, "可用版本")
				desktopReleaseVersionRow(light, st.latest)
			})
		}
	})
	if st.status.RolledBack != "" {
		kitBody(light, "v"+st.status.RolledBack+" 未能就绪，已恢复到原版本。")
	}
	if st.startupError != "" {
		kitBody(light, st.startupError)
	}
	if st.notice != "" {
		kitBody(light, func() string { return desktopReleaseNotice(st) })
	}
	if st.phase == releasePreparing {
		ui.ProgressBar(func() float64 {
			progress := st.progress.Get()
			if progress.Phase == "copy" && progress.Total > 0 {
				return float64(progress.Bytes) / float64(progress.Total)
			}
			return -1
		}).Label("更新准备进度").Style(s.Width(s.Fill))
	}
	enabled := st.phase == releaseIdle
	if st.phase == releaseChecking || st.phase == releasePreparing {
		desktopReleaseAction(light, kitBtnSecondary, "取消", true, st.interrupt)
		return
	}
	ui.Row().Style(s.Of(s.Width(s.Fill), s.Align(s.Center), s.Gap(6), s.Wrap(true))).Children(func() {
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
	})
}

func desktopReleaseNotice(st *desktopReleaseState) string {
	if st.phase == releasePreparing {
		progress := st.progress.Get()
		switch progress.Phase {
		case "copy":
			if progress.Total > 0 {
				return fmt.Sprintf("正在复制更新包… %d%%", min(100, 100*progress.Bytes/progress.Total))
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
	kitButton(light, kind, label, click).Disabled(!enabled).Style(s.AlignSelf(s.Start), s.MinHeight(kitTouchHeight))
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
		const interval = 120 * time.Millisecond
		var cancel func()
		var poll func()
		poll = func() {
			st.progress.Set(st.manager.Progress())
			cancel = c.After(interval, poll)
		}
		cancel = c.After(interval, poll)
		ui.OnCleanup(func() { cancel() })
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
			desktopReleaseAction(light, kitBtnGhost, "版本详情", true, func() {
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
					if desktopReleaseRestorable(st.status.Current, target) {
						verb, title = "确认恢复并重启", "重启并恢复到 "
					}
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
