package main

import (
	"context"
	"encoding/json"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/lmy414/RoamBlocks/apps/desktop/internal/miosvc"
)

type mockModelRPC struct {
	mu           sync.Mutex
	available    bool
	reason       string
	catalog      []liveModelOffer
	projects     []liveModelProject
	sessions     []liveSession
	globalModels []liveModelChoice
	projModels   []liveModelChoice
	globalPolicy *liveModelPolicy
	projPolicy   *liveModelPolicy
	effective    *liveModelEffective
	budget       *liveModelBudgetGetResult
	usageSummary *liveModelUsageSummary
	usageItems   []liveModelUsageItem
	calls        []mockRPCCall
	eventCh      chan json.RawMessage
}

type mockRPCCall struct {
	Method    string
	ProjectID string
	Params    json.RawMessage
	Key       string
}

func newMockModelRPC() *mockModelRPC {
	pid := "proj-1"
	sid := "sess-1"
	month := "2027-01"
	prov := "local"
	mod := "qwen-2.5"
	inTok := int64(1200)
	outTok := int64(450)
	cost := 0.0025
	return &mockModelRPC{
		available: true,
		catalog: []liveModelOffer{
			{Provider: "local", Model: "qwen-2.5", Thinking: []string{"off", "medium", "high"}, EstimateMicros: 2500},
			{Provider: "openai", Model: "gpt-5-mini", Thinking: []string{"low", "high"}, EstimateMicros: 5000},
		},
		projects: []liveModelProject{{ID: pid, Name: "SyntheticApp"}},
		sessions: []liveSession{{ID: sid, ProjectID: &pid, Title: "主对话", Role: "main"}},
		globalModels: []liveModelChoice{
			{ID: "mc-g1", Revision: 1, Role: "main", Model: &liveModelRef{Provider: "local", Model: "qwen-2.5", Thinking: "medium"}},
		},
		projModels: []liveModelChoice{
			{ID: "mc-p1", ProjectID: &pid, Revision: 1, Role: "reviewer", Model: &liveModelRef{Provider: "openai", Model: "gpt-5-mini", Thinking: "high"}},
		},
		effective: &liveModelEffective{
			Model:  &liveModelRef{Provider: "local", Model: "qwen-2.5", Thinking: "medium"},
			Source: "global",
		},
		budget: &liveModelBudgetGetResult{
			Config: &liveModelBudgetConfig{ID: "b-1", ProjectID: &pid, Revision: 1, LimitMicros: 10_000_000, Policy: "block", Threshold: 80},
			State: &liveModelBudgetState{
				Limit: 10.0, Spent: 8.5, Reserved: 0.2, Remaining: 1.3,
				UnknownCalls: 1, Overspent: false, Policy: "block", Scope: "project", Key: pid, Month: &month, Projected: 9.2,
			},
		},
		usageSummary: &liveModelUsageSummary{
			Cost:   liveModelUsageCost{Billed: 0.42, Estimated: 0.15, UnknownCalls: 1, Complete: false},
			Calls:  3,
			Input:  4200,
			Output: 1350,
		},
		usageItems: []liveModelUsageItem{
			{CallID: "c1", Role: "main", Provider: &prov, Model: &mod, Input: &inTok, Output: &outTok, Basis: "provider", CostTotal: &cost},
			{CallID: "c2", Role: "executor", Provider: &prov, Model: &mod, Input: &inTok, Output: &outTok, Basis: "unknown", CostTotal: nil},
		},
		eventCh: make(chan json.RawMessage, 16),
	}
}

func (m *mockModelRPC) Contract(context.Context) (json.RawMessage, error) {
	return json.RawMessage(`{"version":"v1"}`), nil
}

func (m *mockModelRPC) Call(_ context.Context, method, projectID string, params any, key string, out any) error {
	pBytes, _ := json.Marshal(params)
	m.mu.Lock()
	m.calls = append(m.calls, mockRPCCall{Method: method, ProjectID: projectID, Params: pBytes, Key: key})
	defer m.mu.Unlock()

	writeOut := func(v any) error {
		if out == nil {
			return nil
		}
		b, err := json.Marshal(v)
		if err != nil {
			return err
		}
		return json.Unmarshal(b, out)
	}

	switch method {
	case "service.status":
		return writeOut(map[string]any{"available": m.available, "reason": m.reason, "workspace": true, "cursor": 1})
	case "project.list":
		return writeOut(map[string]any{"items": m.projects})
	case "session.list":
		if projectID == "" {
			return writeOut(map[string]any{"items": []liveSession{{ID: "main", Title: "私人主聊", Role: "private"}}})
		}
		return writeOut(map[string]any{"items": m.sessions})
	case "message.list":
		return writeOut(map[string]any{"items": []any{}, "next": nil})
	case "draft.get":
		return writeOut(nil)
	case "model.catalog":
		if !m.available {
			return &miosvc.Error{Code: "UNAVAILABLE", Message: "运行时离线"}
		}
		return writeOut(m.catalog)
	case "model.list":
		var req struct {
			Limit int `json:"limit"`
		}
		_ = json.Unmarshal(pBytes, &req)
		if req.Limit < 1 || req.Limit > 100 {
			return &miosvc.Error{Code: "INVALID_ARGUMENT", Message: "limit 不符合契约"}
		}
		if projectID == "" {
			return writeOut(map[string]any{"items": m.globalModels})
		}
		return writeOut(map[string]any{"items": m.projModels})
	case "model.policyGet":
		if projectID == "" {
			return writeOut(m.globalPolicy)
		}
		return writeOut(m.projPolicy)
	case "model.effective":
		var req struct {
			SessionID string `json:"sessionId"`
		}
		_ = json.Unmarshal(pBytes, &req)
		if projectID == "" && req.SessionID == "main" {
			if choice := liveFindChoice(m.globalModels, "private", "main"); choice != nil && choice.Model != nil {
				return writeOut(liveModelEffective{Model: choice.Model, Source: "session"})
			}
			return writeOut(liveModelEffective{})
		}
		if projectID == "proj-1" && req.SessionID == "sess-1" {
			if choice := liveFindChoice(m.projModels, "main", "sess-1"); choice != nil && choice.Model != nil {
				return writeOut(liveModelEffective{Model: choice.Model, Source: "session"})
			}
			return writeOut(m.effective)
		}
		return &miosvc.Error{Code: "NOT_FOUND", Message: "未找到对应记录"}
	case "model.set":
		var req struct {
			Role      string        `json:"role"`
			SessionID *string       `json:"sessionId"`
			Model     *liveModelRef `json:"model"`
			Revision  int64         `json:"revision"`
		}
		_ = json.Unmarshal(pBytes, &req)
		models := &m.globalModels
		if projectID != "" {
			models = &m.projModels
		}
		var session string
		if req.SessionID != nil {
			session = *req.SessionID
			if (projectID == "" && (session != "main" || req.Role != "private")) ||
				(projectID != "" && (session != "sess-1" || req.Role != "main")) {
				return &miosvc.Error{Code: "NOT_FOUND", Message: "会话作用域不符"}
			}
		}
		prev := liveFindChoice(*models, req.Role, session)
		if (prev == nil && req.Revision != 0) || (prev != nil && prev.Revision != req.Revision) {
			return &miosvc.Error{Code: "CONFLICT", Message: "配置版本不符"}
		}
		choice := liveModelChoice{ID: "mc-saved", Role: req.Role, SessionID: req.SessionID, Model: req.Model, Revision: req.Revision + 1}
		if prev != nil {
			*prev = choice
		} else {
			*models = append(*models, choice)
		}
		if projectID != "" && req.SessionID != nil && req.Model == nil {
			m.effective = &liveModelEffective{Model: &liveModelRef{Provider: "local", Model: "qwen-2.5", Thinking: "medium"}, Source: "global"}
		}
		return writeOut(choice)
	case "model.policy":
		var req struct {
			Allowed []liveModelAllowed `json:"allowed"`
			Auto    bool               `json:"auto"`
		}
		_ = json.Unmarshal(pBytes, &req)
		pol := &liveModelPolicy{ID: "pol-1", Revision: 1, Allowed: req.Allowed, Auto: req.Auto}
		if projectID == "" {
			m.globalPolicy = pol
		} else {
			m.projPolicy = pol
		}
		return writeOut(pol)
	case "budget.get":
		if projectID == "" {
			return &miosvc.Error{Code: "INVALID_ARGUMENT", Message: "缺少项目"}
		}
		return writeOut(m.budget)
	case "budget.set":
		var req struct {
			LimitMicros int64  `json:"limitMicros"`
			Threshold   int    `json:"threshold"`
			Policy      string `json:"policy"`
			Revision    int64  `json:"revision"`
		}
		_ = json.Unmarshal(pBytes, &req)
		if m.budget != nil && m.budget.Config != nil {
			if projectID != "proj-1" || m.budget.Config.Revision != req.Revision {
				return &miosvc.Error{Code: "CONFLICT", Message: "预算作用域或版本不符"}
			}
			m.budget.Config.LimitMicros = req.LimitMicros
			m.budget.Config.Threshold = req.Threshold
			m.budget.Config.Policy = req.Policy
			m.budget.Config.Revision++
		}
		if m.budget != nil && m.budget.State != nil {
			m.budget.State.Limit = float64(req.LimitMicros) / 1e6
			m.budget.State.Policy = req.Policy
		}
		return writeOut(m.budget.Config)
	case "budget.release":
		if m.budget != nil && m.budget.State != nil {
			m.budget.State.Overspent = false
		}
		return writeOut(map[string]any{"released": true})
	case "usage.summary":
		return writeOut(m.usageSummary)
	case "usage.list":
		return writeOut(map[string]any{"items": m.usageItems, "next": nil})
	default:
		return writeOut(map[string]any{})
	}
}

func (m *mockModelRPC) Events(ctx context.Context, _ int64, onEvent func(json.RawMessage) error) error {
	for {
		select {
		case <-ctx.Done():
			return nil
		case ev := <-m.eventCh:
			if err := onEvent(ev); err != nil {
				return err
			}
		}
	}
}

func (m *mockModelRPC) Stream(context.Context, string, string, any, func(json.RawMessage) error) error {
	return nil
}

func (m *mockModelRPC) Close() error { return nil }

func (m *mockModelRPC) countMethod(method string) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	n := 0
	for _, c := range m.calls {
		if c.Method == method {
			n++
		}
	}
	return n
}

func (m *mockModelRPC) lastCall(method string) (mockRPCCall, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := len(m.calls) - 1; i >= 0; i-- {
		if m.calls[i].Method == method {
			return m.calls[i], true
		}
	}
	return mockRPCCall{}, false
}

func newLiveModelTester(a *App, lc *liveClient, connect bool, w, h float32) (*ui.Tester, func()) {
	tr := ui.NewTester(func() {
		lc.SetPostMain(ui.Current().Post)
		drawWindowContent(a)
	}, w, h)
	if connect {
		lc.Refresh()
	}
	cleanup := func() {
		_ = lc.Close()
		lc.SetPostMain(nil)
		tr.Close()
	}
	return tr, cleanup
}

func newLiveModelTestApp(t *testing.T, rpc liveTransport) (*App, *liveClient) {
	t.Helper()
	a := NewApp()
	lc := attachLiveClient(a, rpc, t.TempDir())
	t.Cleanup(func() { _ = lc.Close() })
	return a, lc
}

func waitForLiveModel(t *testing.T, tt *ui.Tester, check func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		if check() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for model view; got %v", tt.Texts())
}

func waitForModelLoaded(t *testing.T, st *liveModelState, tt *ui.Tester, check func() bool) {
	t.Helper()
	waitForLiveModel(t, tt, func() bool {
		st.mu.Lock()
		defer st.mu.Unlock()
		return check()
	})
}

func hasTextContaining(tt *ui.Tester, sub string) bool {
	for _, txt := range tt.Texts() {
		if strings.Contains(txt, sub) {
			return true
		}
	}
	return false
}

func TestLiveModelDisconnectedNoDemoFallback(t *testing.T) {
	rpc := newMockModelRPC()
	a, lc := newLiveModelTestApp(t, rpc)

	a.GoTo(7)
	tt7, close7 := newLiveModelTester(a, lc, false, 1140, 820)
	if !hasTextContaining(tt7, "未连接到本机 Mio 服务") {
		close7()
		t.Fatalf("page 7 should show disconnected status, got %v", tt7.Texts())
	}
	if hasTextContaining(tt7, "Claude Sonnet 4") {
		close7()
		t.Fatal("page 7 must not fall back to Demo models when disconnected")
	}
	close7()

	a, lc = newLiveModelTestApp(t, rpc)
	a.GoTo(15)
	tt15, close15 := newLiveModelTester(a, lc, false, 1140, 820)
	defer close15()
	if !hasTextContaining(tt15, "未连接到本机 Mio 服务") {
		t.Fatalf("page 15 should show disconnected status, got %v", tt15.Texts())
	}
	if hasTextContaining(tt15, "Anthropic") {
		t.Fatal("page 15 must not fall back to Demo providers when disconnected")
	}
}

func TestLiveModelRuntimeOfflineAndEmptyCatalog(t *testing.T) {
	rpc := newMockModelRPC()
	rpc.available = false
	rpc.reason = "运行时离线"
	a, lc := newLiveModelTestApp(t, rpc)

	a.GoTo(7)
	tt, cleanup := newLiveModelTester(a, lc, true, 1140, 820)
	defer cleanup()
	st := liveModelStateOf(a, lc)
	waitForModelLoaded(t, st, tt, func() bool { return st.catalogErr != "" })
	if !hasTextContaining(tt, "无运行时") {
		t.Fatalf("expected 无运行时 notice when runtime is offline, got %v", tt.Texts())
	}

	// Now runtime comes online with empty catalog -> "无可用模型"
	rpc.mu.Lock()
	rpc.available = true
	rpc.catalog = []liveModelOffer{}
	rpc.mu.Unlock()
	lc.Refresh()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		if lc.Snapshot().Status.Available {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	st.refresh()
	waitForModelLoaded(t, st, tt, func() bool { return st.catalogErr == "" })
	_ = tt.Image()
	if !hasTextContaining(tt, "无可用模型") {
		t.Fatalf("expected 无可用模型 notice when catalog is empty, got %v", tt.Texts())
	}
}

func clickLiveModel(t *testing.T, tt *ui.Tester, labels ...string) {
	t.Helper()
	for _, label := range labels {
		if err := tt.Click(label); err != nil {
			t.Fatalf("click %q: %v", label, err)
		}
	}
}

func TestLiveModelUnavailableAndInheritanceAndSessionOverride(t *testing.T) {
	rpc := newMockModelRPC()
	// Configured model is not in catalog -> should show unavailable warning
	rpc.effective = &liveModelEffective{
		Model:  &liveModelRef{Provider: "missing", Model: "ghost-9", Thinking: "high"},
		Source: "project",
	}
	a, lc := newLiveModelTestApp(t, rpc)

	a.GoTo(7)
	tt, cleanup := newLiveModelTester(a, lc, true, 1140, 820)
	defer cleanup()
	lc.OpenSession("proj-1", "sess-1")
	st := liveModelStateOf(a, lc)
	waitForModelLoaded(t, st, tt, func() bool {
		return len(st.catalog) == 2 && st.effective != nil && st.effective.Source == "project" && st.projectChoicesReady && st.globalChoicesReady
	})
	if !hasTextContaining(tt, "继承来源：项目覆盖") {
		t.Fatalf("expected project inheritance source label, got %v", tt.Texts())
	}
	if !hasTextContaining(tt, "不可用模型：模型不在当前运行时目录中") {
		t.Fatalf("expected unavailable model warning for missing model, got %v", tt.Texts())
	}

	// Cancel the first edit, then save only the chosen model and supported effort.
	clickLiveModel(t, tt, "修改会话模型", "会话模型", "openai / gpt-5-mini")
	clickLiveModel(t, tt, "会话推理档位")
	if tt.HasExactText("中") || !tt.HasExactText("低") {
		t.Fatal("model editor must only offer the selected Pi model's thinking levels")
	}
	clickLiveModel(t, tt, "低", "取消")
	if rpc.countMethod("model.set") != 0 {
		t.Fatal("cancel wrote a model override")
	}
	clickLiveModel(t, tt, "修改会话模型", "会话模型", "openai / gpt-5-mini", "会话推理档位", "低", "保存模型")
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		if rpc.countMethod("model.set") > 0 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	call, ok := rpc.lastCall("model.set")
	if !ok || call.Key == "" || call.ProjectID != "proj-1" ||
		!strings.Contains(string(call.Params), `"model":"gpt-5-mini","thinking":"low"`) {
		t.Fatalf("wrong model or effort saved: %+v", call)
	}
	waitForModelLoaded(t, st, tt, func() bool { return st.effective != nil && st.effective.Source == "session" && st.projectChoicesReady })
	_ = tt.Image()
	if !hasTextContaining(tt, "继承来源：会话指定") {
		t.Fatalf("expected session inheritance source after override, got %v", tt.Texts())
	}
	clickLiveModel(t, tt, "会话恢复继承")
	waitForModelLoaded(t, st, tt, func() bool { return st.effective != nil && st.effective.Source == "global" })

	// Verify Page 7 -> Page 15 entry via settings sidebar
	if err := tt.Click("用量与预算"); err != nil {
		t.Fatalf("click page 15 entry: %v", err)
	}
	if a.Page() != 15 {
		t.Fatalf("expected navigation to page 15, got %d", a.Page())
	}
}

func TestLivePage15UsageUnbilledBudgetSetAndRelease(t *testing.T) {
	rpc := newMockModelRPC()
	rpc.budget.State.Overspent = true
	rpc.budget.State.Spent = 11.20
	a, lc := newLiveModelTestApp(t, rpc)

	a.GoTo(15)
	tt, cleanup := newLiveModelTester(a, lc, true, 1140, 820)
	defer cleanup()
	lc.OpenSession("proj-1", "sess-1")
	st := liveModelStateOf(a, lc)
	waitForModelLoaded(t, st, tt, func() bool {
		return st.budget != nil && st.usageSummary != nil && len(st.usageItems) == 2
	})

	if !hasTextContaining(tt, "未计费 1 次") || !tt.HasExactText("未计费") {
		t.Fatalf("expected explicit 未计费 indicator for unknown cost calls, got %v", tt.Texts())
	}
	if !hasTextContaining(tt, "服务可能暂停执行") {
		t.Fatalf("expected overspent block banner, got %v", tt.Texts())
	}
	if err := tt.Click("解除暂停"); err != nil {
		t.Fatalf("click release budget: %v", err)
	}

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		if rpc.countMethod("budget.release") > 0 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	call, ok := rpc.lastCall("budget.release")
	if !ok || call.Key == "" {
		t.Fatal("expected budget.release call with idempotency key")
	}

	if call.ProjectID != "proj-1" || string(call.Params) != `{"taskId":null}` {
		t.Fatalf("release outside selected project: %+v", call)
	}
	waitForModelLoaded(t, st, tt, func() bool { return st.budget != nil && !st.budgetWriting && !st.budget.State.Overspent })

	// Save a six-decimal amount; assert scope, revision, and readback.
	st.budgetLimitInput.Set("25.500019")
	st.budgetThreshInput.Set("85")
	if err := tt.Click("保存预算"); err != nil {
		t.Fatal(err)
	}
	waitForModelLoaded(t, st, tt, func() bool {
		return st.budget != nil && st.budget.Config.Revision == 2
	})
	setCall, ok := rpc.lastCall("budget.set")
	if !ok || setCall.ProjectID != "proj-1" || setCall.Key == "" ||
		string(setCall.Params) != `{"limitMicros":25500019,"policy":"block","revision":1,"taskId":null,"threshold":85}` {
		t.Fatalf("incorrect budget write: %+v", setCall)
	}
	if !hasTextContaining(tt, "已保存项目月度预算") || st.budgetLimitInput.Peek() != "25.500019" {
		t.Fatal("budget receipt or exact amount missing")
	}
}

func TestLiveModelEventSubscriptionAndCleanup(t *testing.T) {
	rpc := newMockModelRPC()
	a, lc := newLiveModelTestApp(t, rpc)
	a.GoTo(15)
	tt, cleanup := newLiveModelTester(a, lc, true, 1140, 820)
	defer cleanup()
	lc.OpenSession("proj-1", "sess-1")
	st := liveModelStateOf(a, lc)
	waitForModelLoaded(t, st, tt, func() bool { return st.budget != nil })

	lc.mu.Lock()
	subCount := len(lc.subscribers)
	lc.mu.Unlock()
	if subCount < 2 {
		t.Fatalf("expected both model and window-wide project subscriptions, got %d", subCount)
	}

	before := rpc.countMethod("budget.get")
	rpc.eventCh <- json.RawMessage(`{"seq":2,"type":"budget.changed","at":1700000001000,"data":{"id":"b-1"}}`)
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		if rpc.countMethod("budget.get") > before {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if rpc.countMethod("budget.get") <= before {
		t.Fatal("expected budget.changed event to trigger refresh")
	}

	if err := lc.Close(); err != nil {
		t.Fatalf("lc.Close error: %v", err)
	}
	lc.mu.Lock()
	remaining := len(lc.subscribers)
	lc.mu.Unlock()
	if remaining != 0 {
		t.Fatalf("Close retained %d subscriptions", remaining)
	}
}

func TestLiveClientEventSubscriptionLifetime(t *testing.T) {
	_, lc := newLiveModelTestApp(t, newMockModelRPC())
	var pending []func()
	lc.SetPostMain(func(fn func()) { pending = append(pending, fn) })
	drain := func() {
		for _, fn := range pending {
			fn()
		}
		pending = nil
	}
	subscriberCount := func() int {
		lc.mu.Lock()
		defer lc.mu.Unlock()
		return len(lc.subscribers)
	}
	var called, canceled int
	unsubscribe := lc.SubscribeEvents(func(json.RawMessage) { canceled++ })
	keep := lc.SubscribeEvents(func(json.RawMessage) { called++ })
	lc.handleEventRaw(json.RawMessage(`{"seq":1,"type":"model.changed"}`))
	unsubscribe()
	unsubscribe()
	drain()
	if called != 1 || canceled != 0 || subscriberCount() != 1 {
		t.Fatalf("unsubscribe: active=%d canceled=%d listeners=%d", called, canceled, subscriberCount())
	}

	lc.handleEventRaw(json.RawMessage(`{"seq":2,"type":"model.changed"}`))
	if len(pending) != 1 {
		t.Fatal("event was not queued before close")
	}
	if err := lc.Close(); err != nil {
		t.Fatal(err)
	}
	if subscriberCount() != 0 {
		t.Fatal("Close did not release all subscribers")
	}
	keep()
	keep()
	rejected := lc.SubscribeEvents(func(json.RawMessage) { t.Error("closed client accepted events") })
	if subscriberCount() != 0 {
		t.Fatal("closed client accepted a subscriber")
	}
	rejected()
	rejected()
	lc.handleEventRaw(json.RawMessage(`{"seq":3,"type":"model.changed"}`))
	drain()
	if called != 1 || canceled != 0 || lc.Snapshot().LastSeq != 1 {
		t.Fatalf("event delivered past Close: active=%d canceled=%d cursor=%d", called, canceled, lc.Snapshot().LastSeq)
	}
}

func TestLiveClientEventCloseDuringDelivery(t *testing.T) {
	_, lc := newLiveModelTestApp(t, newMockModelRPC())
	called := 0
	closeOnEvent := func(json.RawMessage) {
		called++
		if err := lc.Close(); err != nil {
			t.Error(err)
		}
	}
	lc.SubscribeEvents(closeOnEvent)
	lc.SubscribeEvents(closeOnEvent)
	lc.handleEventRaw(json.RawMessage(`{"seq":1,"type":"model.changed"}`))
	if called != 1 {
		t.Fatalf("expected delivery to stop when a subscriber closes the client, ran %d callbacks", called)
	}
}

func TestLiveModelPrivateScopeKeepsEmptyProjectAndMatchesSession(t *testing.T) {
	rpc := newMockModelRPC()
	a, lc := newLiveModelTestApp(t, rpc)
	tt, cleanup := newLiveModelTester(a, lc, true, 1440, 900)
	defer cleanup()
	if err := tt.Click("设置"); err != nil || a.page.Peek() != prefsPage {
		t.Fatalf("private chat settings entry: page=%d, err=%v", a.page.Peek(), err)
	}
	if err := tt.Click("角色与推理"); err != nil || a.page.Peek() != 7 {
		t.Fatalf("role settings entry: page=%d, err=%v", a.page.Peek(), err)
	}
	st := liveModelStateOf(a, lc)
	waitForModelLoaded(t, st, tt, func() bool {
		return len(st.projects) == 1 && st.effective != nil && st.globalChoicesReady
	})
	if st.currentProjectID() != "" || st.currentSessionID() != "main" || hasTextContaining(tt, "NOT_FOUND") {
		t.Fatal("opening settings rebound private main to a project")
	}
	clickLiveModel(t, tt, "修改会话模型", "会话模型", "local / qwen-2.5", "保存模型")
	waitForModelLoaded(t, st, tt, func() bool { return st.effective != nil && st.effective.Source == "session" })
	call, _ := rpc.lastCall("model.set")
	if call.ProjectID != "" || !strings.Contains(string(call.Params), `"role":"private","sessionId":"main"`) {
		t.Fatalf("private model override crossed scopes: %+v", call)
	}
	if err := tt.Click("用量与预算"); err != nil || a.page.Peek() != 15 {
		t.Fatalf("budget entry: %v", err)
	}
	if !hasTextContaining(tt, "当前处于私人/全局作用域") || tt.HasExactText("保存预算") || rpc.countMethod("budget.get") != 0 {
		t.Fatalf("private view must require explicit budget project: %v", tt.Texts())
	}
	if err := tt.Click("选择项目"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("SyntheticApp"); err != nil {
		t.Fatal(err)
	}
	waitForModelLoaded(t, st, tt, func() bool {
		return st.selectedProjID == "proj-1" && st.selectedSessID == "sess-1" && st.budget != nil && st.effective != nil
	})
	if lc.ProjectID() != "" || lc.SessionID() != "main" {
		t.Fatal("settings selection changed active chat")
	}
	if err := tt.Click("角色设置"); err != nil || a.page.Peek() != 7 || st.currentProjectID() != "proj-1" {
		t.Fatalf("switching settings pages discarded selected project: %v", err)
	}
	lc.OpenSession("proj-1", "sess-1")
	lc.OpenSession("", "main")
	waitForModelLoaded(t, st, tt, func() bool {
		return st.selectedProjID == "" && st.selectedSessID == "main" && st.budget == nil && st.effective != nil
	})
	rpc.mu.Lock()
	defer rpc.mu.Unlock()
	for _, call := range rpc.calls {
		if call.Method == "model.effective" && call.ProjectID != "" && strings.Contains(string(call.Params), `"sessionId":"main"`) {
			t.Fatalf("incorrect scoped RPC: %+v", call)
		}
	}
}

// Hold completed RPCs before dispatch so a scope switch precedes their replies.
type delayedLiveModelRPC struct {
	*mockModelRPC
	method  string
	arrived chan struct{}
	release chan struct{}
	once    sync.Once
}

func (m *delayedLiveModelRPC) Call(ctx context.Context, method, projectID string, params any, key string, out any) error {
	err := m.mockModelRPC.Call(ctx, method, projectID, params, key, out)
	if method == m.method && projectID == "proj-1" {
		m.once.Do(func() { close(m.arrived) })
		select {
		case <-m.release:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return err
}

func TestLiveModelIgnoresLateProjectReceipts(t *testing.T) {
	for _, method := range []string{"model.effective", "budget.set"} {
		t.Run(method, func(t *testing.T) {
			rpc := &delayedLiveModelRPC{mockModelRPC: newMockModelRPC(), method: method,
				arrived: make(chan struct{}), release: make(chan struct{})}
			a, lc := newLiveModelTestApp(t, rpc)
			var posted atomic.Uint64
			tr := ui.NewTester(func() {
				post := ui.Current().Post
				lc.SetPostMain(func(fn func()) { post(fn); posted.Add(1) })
				drawWindowContent(a)
			}, 1440, 900)
			defer func() { _ = lc.Close(); lc.SetPostMain(nil); tr.Close() }()
			lc.Refresh()
			lc.OpenSession("proj-1", "sess-1")
			a.GoTo(15)
			st := liveModelStateOf(a, lc)
			waitForModelLoaded(t, st, tr, func() bool { return st.budget != nil })
			if method == "budget.set" {
				st.budgetLimitInput.Set("47.125")
				if err := tr.Click("保存预算"); err != nil {
					t.Fatal(err)
				}
			}
			waitForLiveModel(t, tr, func() bool {
				select {
				case <-rpc.arrived:
					return true
				default:
					return false
				}
			})
			lc.OpenSession("", "main")
			waitForModelLoaded(t, st, tr, func() bool { return st.selectedSessID == "main" && st.effective != nil })
			before := posted.Load()
			close(rpc.release)
			waitForLiveModel(t, tr, func() bool { return posted.Load() > before })
			tr.Frame()
			if st.selectedProjID != "" || st.selectedSessID != "main" || st.effective == nil ||
				st.effective.Model != nil || st.budget != nil || st.actionMsg != "" || tr.HasExactText("保存预算") {
				t.Fatalf("late %s changed private scope or showed a project receipt", method)
			}
		})
	}
}

func TestLiveModelBudgetAmountMatchesServiceInteger(t *testing.T) {
	for _, tc := range []struct {
		input  string
		micros int64
	}{
		{"0.000001", 1}, {"25.500019", 25500019}, {"9007199254.740991", 1<<53 - 1},
		{"9007199254.740992", 0}, {"0.0000001", 0}, {"+25", 0}, {"1e3", 0}, {"0", 0}, {"1..2", 0},
	} {
		got, ok := parseLiveModelBudgetAmount(tc.input)
		if ok != (tc.micros != 0) || ok && got != tc.micros {
			t.Errorf("parse %q: got %d,%v, want %d", tc.input, got, ok, tc.micros)
		}
		if ok {
			if roundTrip, valid := parseLiveModelBudgetAmount(liveModelBudgetAmount(got)); !valid || roundTrip != got {
				t.Errorf("budget prefill lost precision: %d → %d", got, roundTrip)
			}
		}
	}
}

func TestLiveModelRenderScreenshot(t *testing.T) {
	outPath := strings.TrimSpace(os.Getenv("MIO_CAPTURE_221"))
	if outPath == "" {
		t.Skip("set MIO_CAPTURE_221=<path> to render screenshot")
	}
	rpc := newMockModelRPC()
	rpc.budget.State.Overspent = true
	rpc.budget.State.Spent = 10.50
	a, lc := newLiveModelTestApp(t, rpc)

	a.GoTo(15)
	tt, cleanup := newLiveModelTester(a, lc, true, 1440, 900)
	defer cleanup()
	lc.OpenSession("proj-1", "sess-1")
	st := liveModelStateOf(a, lc)
	waitForModelLoaded(t, st, tt, func() bool {
		return len(st.catalog) == 2 && st.budget != nil && st.usageSummary != nil && len(st.usageItems) == 2
	})
	img := tt.Image()

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	f, err := os.Create(outPath)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
}
