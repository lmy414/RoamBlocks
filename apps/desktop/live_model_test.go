package main

import (
	"context"
	"encoding/json"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"sync"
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
		return writeOut(m.effective)
	case "model.set":
		var req struct {
			Role      string        `json:"role"`
			SessionID *string       `json:"sessionId"`
			Model     *liveModelRef `json:"model"`
		}
		_ = json.Unmarshal(pBytes, &req)
		if req.SessionID != nil && *req.SessionID != "" {
			if req.Model == nil {
				m.effective = &liveModelEffective{
					Model:  &liveModelRef{Provider: "local", Model: "qwen-2.5", Thinking: "medium"},
					Source: "global",
				}
			} else {
				m.effective = &liveModelEffective{Model: req.Model, Source: "session"}
			}
		}
		return writeOut(map[string]any{"id": "mc-updated", "revision": 2, "role": req.Role, "sessionId": req.SessionID, "model": req.Model})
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
		return writeOut(m.budget)
	case "budget.set":
		var req struct {
			LimitMicros int64  `json:"limitMicros"`
			Threshold   int    `json:"threshold"`
			Policy      string `json:"policy"`
		}
		_ = json.Unmarshal(pBytes, &req)
		if m.budget != nil && m.budget.Config != nil {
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

func newLiveModelTestApp(t *testing.T, rpc *mockModelRPC, connected bool) (*App, *liveClient) {
	t.Helper()
	a := NewApp()
	lc := attachLiveClient(a, rpc, t.TempDir())
	if connected {
		lc.Refresh()
		deadline := time.Now().Add(2 * time.Second)
		for time.Now().Before(deadline) {
			if lc.Snapshot().Status.Connected {
				break
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	return a, lc
}

func waitForModelLoaded(t *testing.T, st *liveModelState, tt *ui.Tester, check func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if tt != nil {
			tt.Frame()
		}
		st.mu.Lock()
		ok := check()
		st.mu.Unlock()
		if ok {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("timed out waiting for liveModelState")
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
	a, lc := newLiveModelTestApp(t, rpc, false)
	defer lc.Close()

	a.GoTo(7)
	tt7 := ui.NewTester(a.View, 1140, 820)
	if !hasTextContaining(tt7, "服务未连接") {
		tt7.Close()
		t.Fatalf("page 7 should show disconnected status, got %v", tt7.Texts())
	}
	if hasTextContaining(tt7, "Claude Sonnet 4") {
		tt7.Close()
		t.Fatal("page 7 must not fall back to Demo models when disconnected")
	}
	tt7.Close()

	a.GoTo(15)
	tt15 := ui.NewTester(a.View, 1140, 820)
	defer tt15.Close()
	if !hasTextContaining(tt15, "服务未连接") {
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
	a, lc := newLiveModelTestApp(t, rpc, true)
	defer lc.Close()

	a.GoTo(7)
	st := liveModelStateOf(a, lc)
	waitForModelLoaded(t, st, nil, func() bool { return st.catalogErr != "" })

	tt := ui.NewTester(a.View, 1140, 820)
	defer tt.Close()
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

func TestLiveModelUnavailableAndInheritanceAndSessionOverride(t *testing.T) {
	rpc := newMockModelRPC()
	// Configured model is not in catalog -> should show unavailable warning
	rpc.effective = &liveModelEffective{
		Model:  &liveModelRef{Provider: "missing", Model: "ghost-9", Thinking: "high"},
		Source: "project",
	}
	a, lc := newLiveModelTestApp(t, rpc, true)
	defer lc.Close()

	a.GoTo(7)
	st := liveModelStateOf(a, lc)
	waitForModelLoaded(t, st, nil, func() bool {
		return len(st.catalog) == 2 && st.effective != nil && st.effective.Source == "project"
	})

	tt := ui.NewTester(a.View, 1140, 820)
	defer tt.Close()
	if !hasTextContaining(tt, "继承来源：项目覆盖") {
		t.Fatalf("expected project inheritance source label, got %v", tt.Texts())
	}
	if !hasTextContaining(tt, "不可用模型：模型不在当前运行时目录中") {
		t.Fatalf("expected unavailable model warning for missing model, got %v", tt.Texts())
	}

	// Override session model -> verify model.set called with sessionId & Idempotency-Key
	if err := tt.Click("为当前会话单独指定"); err != nil {
		t.Fatalf("click session override: %v", err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		if rpc.countMethod("model.set") > 0 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	call, ok := rpc.lastCall("model.set")
	if !ok || call.Key == "" {
		t.Fatal("expected model.set call with idempotency key")
	}
	waitForModelLoaded(t, st, tt, func() bool { return st.effective != nil && st.effective.Source == "session" })
	_ = tt.Image()
	if !hasTextContaining(tt, "继承来源：会话指定") {
		t.Fatalf("expected session inheritance source after override, got %v", tt.Texts())
	}
	if err := tt.Click("清除会话覆盖"); err != nil {
		t.Fatalf("click clear session override: %v", err)
	}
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
	a, lc := newLiveModelTestApp(t, rpc, true)
	defer lc.Close()

	a.GoTo(15)
	st := liveModelStateOf(a, lc)
	waitForModelLoaded(t, st, nil, func() bool {
		return st.budget != nil && st.usageSummary != nil && len(st.usageItems) == 2
	})

	tt := ui.NewTester(a.View, 1140, 820)
	defer tt.Close()

	if !hasTextContaining(tt, "未计费 1 次") || !tt.HasExactText("未计费") {
		t.Fatalf("expected explicit 未计费 indicator for unknown cost calls, got %v", tt.Texts())
	}
	if !hasTextContaining(tt, "预算已超支并触发暂停") {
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

	// Save updated budget
	st.budgetLimitInput.Set("25.50")
	st.budgetThreshInput.Set("85")
	st.saveBudget()
	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if rpc.countMethod("budget.set") > 0 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	setCall, ok := rpc.lastCall("budget.set")
	if !ok || setCall.Key == "" {
		t.Fatal("expected budget.set call with idempotency key")
	}
}

func TestLiveModelEventSubscriptionAndCleanup(t *testing.T) {
	rpc := newMockModelRPC()
	a, lc := newLiveModelTestApp(t, rpc, true)
	a.GoTo(15)
	st := liveModelStateOf(a, lc)
	waitForModelLoaded(t, st, nil, func() bool { return st.budget != nil })

	lc.mu.Lock()
	subCount := len(lc.subscribers)
	lc.mu.Unlock()
	if subCount == 0 {
		t.Fatal("expected active event subscriber on liveClient")
	}

	before := rpc.countMethod("budget.get")
	rpc.eventCh <- json.RawMessage(`{"seq":2,"type":"budget.changed","at":1700000001000,"data":{"id":"b-1"}}`)
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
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
	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		lc.mu.Lock()
		rem := len(lc.subscribers)
		lc.mu.Unlock()
		if rem == 0 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("expected liveModelState to unregister event subscriber on close")
}

func TestLiveModelRenderScreenshot(t *testing.T) {
	outPath := strings.TrimSpace(os.Getenv("MIO_CAPTURE_221"))
	if outPath == "" {
		t.Skip("set MIO_CAPTURE_221=<path> to render screenshot")
	}
	rpc := newMockModelRPC()
	rpc.budget.State.Overspent = true
	rpc.budget.State.Spent = 10.50
	a, lc := newLiveModelTestApp(t, rpc, true)
	defer lc.Close()

	a.GoTo(15)
	st := liveModelStateOf(a, lc)
	waitForModelLoaded(t, st, nil, func() bool {
		return len(st.catalog) == 2 && st.budget != nil && st.usageSummary != nil
	})

	tt := ui.NewTester(a.View, 1440, 900)
	defer tt.Close()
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
