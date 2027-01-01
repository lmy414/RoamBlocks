package main

import (
	"context"
	"errors"
	"io/fs"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/lmy414/RoamBlocks/apps/desktop/internal/desktopupdate"
)

const desktopReleaseLocalKey = "desktop.release"

type desktopReleaseManager interface {
	Status() (desktopupdate.Status, error)
	Check(context.Context) (*desktopupdate.Release, error)
	Prepare(context.Context, *desktopupdate.Release) (*desktopupdate.Prepared, error)
	Progress() desktopupdate.Progress
	RequestSwitch(context.Context, *desktopupdate.Prepared) error
	RequestRollback(context.Context, string) error
	ConfirmStart() error
}

type desktopReleasePhase uint8

const (
	releaseIdle desktopReleasePhase = iota
	releaseChecking
	releasePreparing
	releaseGuarding
	releaseSwitching
	releaseExiting
)

type desktopReleaseState struct {
	manager                   desktopReleaseManager
	status                    desktopupdate.Status
	latest                    *desktopupdate.Release
	prepared                  *desktopupdate.Prepared
	phase                     desktopReleasePhase
	progress                  *ui.Signal[desktopupdate.Progress]
	notice, startupError      string
	ready, confirming, closed bool
	cancel                    context.CancelFunc
	rev                       *ui.Signal[uint64]
	panel, dialog             *ui.Signal[bool]
	rollback                  bool
	post                      func(func())
	closeWindow               func()
}

func desktopReleaseFor(a *App) *desktopReleaseState {
	st, _ := a.locals[desktopReleaseLocalKey].(*desktopReleaseState)
	return st
}

func newDesktopReleaseState(a *App, post func(func()), closeWindow func()) *desktopReleaseState {
	st := &desktopReleaseState{
		rev: ui.NewSignal(uint64(0)), panel: ui.NewSignal(false), dialog: ui.NewSignal(false),
		progress: ui.NewSignal(desktopupdate.Progress{}),
		post:     post, closeWindow: closeWindow, notice: "正在读取当前版本…",
	}
	a.locals[desktopReleaseLocalKey] = st
	return st
}

func (st *desktopReleaseState) touch() { st.rev.Set(st.rev.Peek() + 1) }

// Only called from the production window. Once an actual frame is presented,
// wait for a successful local business handshake, not model availability.
func bindDesktopReleaseWindow(a *App, lc *liveClient, closeWindow func()) {
	st := newDesktopReleaseState(a, ui.Current().Post, closeWindow)
	mounted := ui.NewSignal(false)
	ui.AfterFrame(func() { mounted.Set(true) })
	ui.Effect(func() {
		if !mounted.Get() || st.manager == nil {
			_ = st.rev.Get()
			return
		}
		_ = lc.Watch()
		st.confirmStart(true, lc.desktopReleaseHandshake())
	})
	go func() {
		m, err := desktopupdate.Open()
		var status desktopupdate.Status
		if err == nil {
			status, err = m.Status()
		}
		st.post(func() {
			if st.closed {
				return
			}
			st.notice = ""
			if err == nil {
				st.manager, st.status = m, status
				st.check()
			} else if !errors.Is(err, desktopupdate.ErrNotInstalled) {
				st.notice = "无法读取安装版本。请从 Mio 安装入口重新打开。"
			}
			st.touch()
		})
	}()
}

func (st *desktopReleaseState) confirmStart(mounted, handshake bool) {
	if st.manager == nil || st.ready || st.confirming || st.closed || !mounted || !handshake {
		return
	}
	st.confirming = true
	go func() {
		err := st.manager.ConfirmStart()
		st.post(func() {
			if st.closed {
				return
			}
			// ConfirmStart handles lock retry itself. Never repeat a failed receipt
			// on every frame. The supervisor owns trial recovery and its deadline.
			if err != nil {
				st.startupError = "无法确认本次启动。请正常关闭后重新打开 Mio。"
			} else {
				st.ready = true
			}
			st.touch()
		})
	}()
}

func (st *desktopReleaseState) stop() {
	if st.cancel != nil {
		st.cancel()
	}
	st.closed = true
}

func (st *desktopReleaseState) interrupt() {
	if st.cancel != nil && st.phase != releaseExiting {
		st.cancel()
	}
}

func (st *desktopReleaseState) check() {
	if st.manager == nil || st.phase != releaseIdle {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	st.phase, st.cancel = releaseChecking, cancel
	st.latest, st.prepared, st.notice = nil, nil, "正在检查更新…"
	st.touch()
	go func() {
		defer cancel()
		r, err := st.manager.Check(ctx)
		if err == nil {
			err = ctx.Err()
		}
		st.post(func() {
			if st.closed {
				return
			}
			st.phase, st.cancel = releaseIdle, nil
			st.latest = r
			switch {
			case err != nil:
				st.latest = nil
				st.notice = desktopReleaseError(err, "暂时无法检查更新。请重试。")
			case r == nil:
				st.notice = "没有可用的更新。"
			default:
				st.notice = ""
			}
			st.touch()
		})
	}()
}

func (st *desktopReleaseState) prepare() {
	if !st.ready || st.phase != releaseIdle || st.latest == nil || st.prepared != nil {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	r := st.latest
	st.phase, st.cancel = releasePreparing, cancel
	st.progress.Set(desktopupdate.Progress{})
	st.notice = "正在准备更新…"
	st.touch()
	go func() {
		p, err := st.manager.Prepare(ctx, r)
		st.post(func() {
			defer cancel()
			if st.closed {
				return
			}
			if err == nil {
				err = ctx.Err()
			}
			st.phase, st.cancel = releaseIdle, nil
			st.prepared = nil
			if err != nil {
				st.notice = desktopReleaseError(err, "无法准备更新，当前版本未更改。请重试。")
			} else {
				st.prepared = p
				st.notice = "更新已准备好。"
			}
			st.touch()
		})
	}()
}

func (st *desktopReleaseState) openConfirm(rollback bool) {
	if !st.ready || st.phase != releaseIdle || st.target(rollback) == nil {
		return
	}
	st.rollback = rollback
	st.dialog.Set(true)
}

func (st *desktopReleaseState) target(rollback bool) *desktopupdate.Release {
	if rollback {
		return st.status.Previous
	}
	if st.prepared == nil {
		return nil
	}
	return st.latest
}

func (st *desktopReleaseState) restart(a *App) {
	r := st.target(st.rollback)
	if !st.dialog.Peek() || st.phase != releaseIdle || r == nil || !st.ready {
		return
	}
	lc := liveFor(a)
	if reason := desktopReleaseLocalBlock(a, lc); reason != "" {
		st.notice = reason
		st.dialog.Set(false)
		st.touch()
		return
	}
	// Once the modal owns input, fence new client mutations until the check
	// succeeds or is canceled. In-flight writes and local work were checked
	// above; the RPC scan is authoritative for accepted work across sessions.
	lc.setDesktopRestartFence(true)
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	st.phase, st.cancel = releaseGuarding, cancel
	st.notice = "正在检查是否可以安全重启…"
	st.touch()
	go func() {
		reason := desktopReleaseServiceBlock(ctx, lc.rpc)
		st.post(func() {
			defer cancel()
			if st.closed {
				return
			}
			if errors.Is(ctx.Err(), context.Canceled) {
				reason = "已取消，当前版本未更改。"
			}
			if reason == "" && ctx.Err() != nil {
				reason = releaseServiceUnknown
			}
			if reason == "" {
				reason = desktopReleaseLocalBlock(a, lc)
			}
			if reason != "" {
				st.restartFailed(lc, reason)
				return
			}
			st.requestRestart(lc, r.Version)
		})
	}()
}

func (st *desktopReleaseState) requestRestart(lc *liveClient, version string) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	st.phase, st.cancel = releaseSwitching, cancel
	st.notice = "正在确认版本并安排重启…"
	st.touch()
	rollback, p := st.rollback, st.prepared
	go func() {
		defer cancel()
		var err error
		if rollback {
			err = st.manager.RequestRollback(ctx, version)
		} else {
			err = st.manager.RequestSwitch(ctx, p)
		}
		st.post(func() {
			if st.closed {
				return
			}
			if err != nil {
				st.restartFailed(lc, desktopReleaseError(err, "无法安排重启，当前版本未更改。请重试。"))
				return
			}
			st.phase = releaseExiting
			st.notice = "正在重启 Mio…"
			st.touch()
			st.closeWindow()
		})
	}()
}

func (st *desktopReleaseState) restartFailed(lc *liveClient, notice string) {
	lc.setDesktopRestartFence(false)
	st.phase, st.cancel, st.notice = releaseIdle, nil, notice
	st.dialog.Set(false)
	st.touch()
}

func desktopReleaseError(err error, fallback string) string {
	switch {
	case errors.Is(err, context.Canceled):
		return "已取消，当前版本未更改。"
	case errors.Is(err, desktopupdate.ErrBusy):
		return "另一个版本操作尚未结束。请稍后重试。"
	case errors.Is(err, desktopupdate.ErrStale):
		return "版本状态已变化。请重新检查更新。"
	case errors.Is(err, desktopupdate.ErrSignature), errors.Is(err, desktopupdate.ErrArchive), errors.Is(err, desktopupdate.ErrRelease):
		return "更新未通过校验，当前版本未更改。"
	case errors.Is(err, fs.ErrNotExist):
		return "更新包暂不可用，当前版本未更改。"
	default:
		return fallback // Raw filesystem and transport errors can contain private paths.
	}
}
