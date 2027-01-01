package main

import (
	"context"
	"slices"
	"time"

	"github.com/egoist/mygo/ui"
)

const releaseDraftBlock = "有草稿或未保存的编辑。请先保存或取消编辑，再重试。"
const releaseServiceUnknown = "暂时无法确认当前工作状态。请恢复本机服务连接后重试。"

// Initialized live modules stored in App.Local can protect unsaved work
// without wiring the updater to their types. This method runs on the UI
// thread and only reads state; it must not start an RPC or change a signal.
type desktopRestartGuard interface{ desktopRestartBlock() string }

func (lc *liveClient) desktopReleaseHandshake() bool {
	lc.mu.Lock()
	defer lc.mu.Unlock()
	return !lc.closed && lc.status.Connected && lc.status.ContractLoaded &&
		lc.contractMethods["service.status"] && lc.contractMethods["session.list"] && lc.contractMethods["message.list"]
}

func (lc *liveClient) setDesktopRestartFence(active bool) {
	lc.mu.Lock()
	lc.desktopRestartFence = active
	lc.mu.Unlock()
}

func desktopReleaseLocalBlock(a *App, lc *liveClient) string {
	if lc == nil || !lc.desktopReleaseHandshake() {
		return releaseServiceUnknown
	}
	lc.mu.Lock()
	busy := lc.desktopCallsInFlight != 0 || lc.sendInFlight || lc.pendingSend != nil || lc.uploadInFlight
	dirty := lc.draftDirty || lc.draftSaving || lc.draftConflict != "" || len(lc.pendingDrafts) != 0 || len(lc.pendingDraftAtts) != 0
	lc.mu.Unlock()
	if busy {
		return "有操作尚未完成或送达状态待确认。请处理后再重启。"
	}
	if st, _ := a.locals[liveProjectsLocalKey].(*liveProjectsState); st != nil {
		st.mu.Lock()
		dirty = dirty || st.form != nil
		st.mu.Unlock()
		dirty = dirty || st.newTopicTitle.Peek() != "" || st.renamingID.Peek() != ""
	}
	if st, _ := a.locals["live.tasks"].(*liveTaskStore); st != nil {
		st.mu.Lock()
		busy = st.opInFlight || st.pendingOp != nil
		st.mu.Unlock()
		if busy {
			return "任务操作尚未确认。请处理后再重启。"
		}
	}
	forms, _ := a.locals["live.task.assignForms"].(map[string]*liveTaskFormSignals)
	for _, f := range forms {
		dirty = dirty || f.title.Peek() != "" || f.text.Peek() != "" || f.criteria.Peek() != "" || f.write.Peek()
	}
	edits, _ := a.locals["live.task.editForms"].(map[string]*liveTaskFormSignals)
	for _, f := range edits {
		dirty = dirty || f.open.Peek()
	}
	notes, _ := a.locals["live.task.notes"].(map[string]*ui.Signal[string])
	for _, note := range notes {
		dirty = dirty || note.Peek() != ""
	}
	if dirty {
		return releaseDraftBlock
	}
	// Sort keys so two blockers report consistently in either entry point.
	var keys []string
	for key, state := range a.locals {
		if _, ok := state.(desktopRestartGuard); ok {
			keys = append(keys, key)
		}
	}
	slices.Sort(keys)
	for _, key := range keys {
		if reason := a.locals[key].(desktopRestartGuard).desktopRestartBlock(); reason != "" {
			return reason
		}
	}
	if st, _ := a.locals[liveTermLocalKey].(*liveTerminalState); st != nil {
		st.mu.Lock()
		pending := st.preedit != ""
		for _, sess := range st.sessions {
			pending = pending || sess.inputBusy || len(sess.inputQueue) != 0
		}
		st.mu.Unlock()
		if pending {
			return "终端输入尚未处理。请处理后再重启。"
		}
	}
	return ""
}

// Consult the business service, not the current tab or its cached items.
// Paused/archived project workspaces are revoked by the service. Model
// availability is deliberately ignored: an idle offline model is safe.
func desktopReleaseServiceBlock(ctx context.Context, rpc liveTransport) string {
	status, ok := readDesktopReleaseServiceStatus(ctx, rpc)
	if !ok {
		return releaseServiceUnknown
	}
	if reason := releaseScan[liveTask](ctx, rpc, "task.board", "", nil, func(task liveTask) string {
		switch task.State {
		case "running", "reviewing":
			return "有任务正在执行或审查。请等待结束后再重启。"
		case "uncertain":
			return "有任务正在排队或等待核实。请处理后再重启。"
		case "queued", "reviewQueued":
			if !task.Paused {
				return "有任务正在排队或等待核实。请处理后再重启。"
			}
		case "reviewReady", "rework", "hold", "acceptance", "closed":
		default:
			return releaseServiceUnknown
		}
		return ""
	}); reason != "" {
		return reason
	}
	if reason := releaseCheckConversations(ctx, rpc, ""); reason != "" {
		return reason
	}
	if reason := releaseCheckPlans(ctx, rpc, ""); reason != "" {
		return reason
	}
	if reason := releaseScan[liveTermProject](ctx, rpc, "project.list", "", nil, func(project liveTermProject) string {
		if project.ID == "" {
			return releaseServiceUnknown
		}
		if reason := releaseCheckConversations(ctx, rpc, project.ID); reason != "" {
			return reason
		}
		switch project.State {
		case "paused", "archived":
			return ""
		case "active":
		default:
			return releaseServiceUnknown
		}
		if reason := releaseCheckPlans(ctx, rpc, project.ID); reason != "" {
			return reason
		}
		if !*status.Workspace {
			return ""
		}
		if slices.Contains(project.Permissions, liveTermCap) {
			var terms []liveTermInfo
			if err := rpc.Call(ctx, "workspace.terminal.list", project.ID, nil, "", &terms); err != nil || terms == nil {
				return releaseServiceUnknown
			}
			for _, term := range terms {
				if term.Status == "running" {
					return "有终端尚未关闭。请结束现场操作后再重启。"
				}
				if term.Status != "exited" {
					return releaseServiceUnknown
				}
			}
		}
		if slices.Contains(project.Permissions, "workspace.browser") {
			var tabs []struct {
				ID string `json:"id"`
			}
			if err := rpc.Call(ctx, "workspace.browser.list", project.ID, nil, "", &tabs); err != nil || tabs == nil {
				return releaseServiceUnknown
			}
			if len(tabs) != 0 {
				return "有工作现场浏览器尚未关闭。请关闭后再重启。"
			}
		}
		return ""
	}); reason != "" {
		return reason
	}
	// Reject a scan whose snapshot moved (for example, a plan dispatched
	// while scanning a different conversation). Do not retry behind the UI.
	end, ok := readDesktopReleaseServiceStatus(ctx, rpc)
	if !ok {
		return releaseServiceUnknown
	}
	if *end.Cursor != *status.Cursor {
		return "工作状态刚刚变化。请重新确认重启。"
	}
	return ""
}

type releaseServiceStatus struct {
	Workspace *bool  `json:"workspace"`
	Cursor    *int64 `json:"cursor"`
}

func readDesktopReleaseServiceStatus(ctx context.Context, rpc liveTransport) (releaseServiceStatus, bool) {
	var status releaseServiceStatus
	err := rpc.Call(ctx, "service.status", "", nil, "", &status)
	return status, err == nil && status.Workspace != nil && status.Cursor != nil
}

type releasePlan struct {
	State    string `json:"state"`
	Action   string `json:"action"`
	NextAt   *int64 `json:"nextAt"`
	Override *int64 `json:"override"`
}

func releaseCheckPlans(ctx context.Context, rpc liveTransport, project string) string {
	// Covers the remaining preflight, package verification and supervisor exit
	// budget. Existing due agent work must not start in the shutdown window.
	latest := time.Now().Add(3 * time.Minute).UnixMilli()
	return releaseScan[releasePlan](ctx, rpc, "plan.list", project, nil, func(plan releasePlan) string {
		if plan.State != "active" || plan.Action != "agent" {
			return ""
		}
		at := plan.NextAt
		if plan.Override != nil {
			at = plan.Override
		}
		if at == nil {
			return releaseServiceUnknown
		}
		if *at <= latest {
			return "有计划即将启动。请等待完成，或暂停该计划后再重启。"
		}
		return ""
	})
}

func releaseCheckConversations(ctx context.Context, rpc liveTransport, project string) string {
	return releaseScan[liveSession](ctx, rpc, "session.list", project, nil, func(session liveSession) string {
		if session.ID == "" {
			return releaseServiceUnknown
		}
		return releaseScan[liveMessage](ctx, rpc, "message.list", project, map[string]any{"sessionId": session.ID}, func(message liveMessage) string {
			switch message.State {
			case "running", "queued", "uncertain":
				return "有对话正在处理或等待核实。请处理后再重启。"
			case "completed", "failed", "stopped":
				return ""
			default:
				return releaseServiceUnknown
			}
		})
	})
}

func releaseScan[T any](ctx context.Context, rpc liveTransport, method, project string, params map[string]any, item func(T) string) string {
	if params == nil {
		params = map[string]any{}
	}
	params["limit"] = 100
	var after int64
	for ctx.Err() == nil {
		var page struct {
			Items []T    `json:"items"`
			Next  *int64 `json:"next"`
		}
		params["after"] = after
		if err := rpc.Call(ctx, method, project, params, "", &page); err != nil || page.Items == nil {
			return releaseServiceUnknown
		}
		for _, v := range page.Items {
			if reason := item(v); reason != "" {
				return reason
			}
		}
		if page.Next == nil {
			return ""
		}
		if *page.Next <= after {
			return releaseServiceUnknown
		}
		after = *page.Next
	}
	return releaseServiceUnknown
}
