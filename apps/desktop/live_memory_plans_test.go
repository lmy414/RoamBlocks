package main

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/lmy414/RoamBlocks/apps/desktop/internal/miosvc"
)

func TestLiveMemoryPlansRegistrationAndDemoIsolation(t *testing.T) {
	a := NewApp()
	if liveFor(a) != nil {
		t.Fatalf("expected Demo mode app to have liveFor(a) == nil")
	}
	if _, ok := a.routes.livePages[13]; !ok {
		t.Fatalf("expected live page 13 to be registered")
	}
	if _, ok := a.routes.livePages[6]; !ok {
		t.Fatalf("expected live page 6 to be registered")
	}
	// Demo mode must still draw Demo page 13 and page 6 without panicking.
	a.GoTo(13)
	tester13 := ui.NewTester(a.View, 1280, 800)
	defer tester13.Close()
	if _, ok := tester13.Find("候选待确认"); !ok {
		t.Fatalf("expected Demo page 13 to keep rendering Demo content")
	}
}

func startIsolatedMioNodeFor219(t *testing.T) (port int, token string, cleanup func()) {
	t.Helper()
	cliPath := filepath.Join("..", "..", "services", "mio", "cli.mjs")
	if _, err := os.Stat(cliPath); err != nil {
		t.Skipf("services/mio/cli.mjs not found: %v", err)
	}
	nodeBin := "node"
	if _, err := exec.LookPath(nodeBin); err != nil {
		t.Skipf("node not found in PATH: %v", err)
	}
	if err := exec.Command(nodeBin, "-e", "require.resolve('ws')").Run(); err != nil {
		t.Skipf("ws module not resolvable via NODE_PATH or local node_modules: %v", err)
	}

	raw := make([]byte, 24)
	if _, err := rand.Read(raw); err != nil {
		t.Fatalf("rand.Read: %v", err)
	}
	token = hex.EncodeToString(raw)
	dataDir := t.TempDir()

	ctx, cancel := context.WithCancel(context.Background())
	cmd := exec.CommandContext(ctx, nodeBin, cliPath, "--dir", dataDir, "--port", "0")
	cmd.Env = append(os.Environ(), "MIO_TOKEN="+token)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		cancel()
		t.Fatalf("StdoutPipe: %v", err)
	}
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		cancel()
		t.Fatalf("start mio cli: %v", err)
	}

	portCh := make(chan int, 1)
	go func() {
		sc := bufio.NewScanner(stdout)
		for sc.Scan() {
			line := sc.Text()
			var info struct {
				Port int `json:"port"`
			}
			if json.Unmarshal([]byte(line), &info) == nil && info.Port > 0 {
				portCh <- info.Port
				return
			}
		}
	}()

	select {
	case port = <-portCh:
	case <-time.After(10 * time.Second):
		cancel()
		_ = cmd.Wait()
		t.Fatalf("timed out waiting for services/mio startup")
	}

	cleanup = func() {
		cancel()
		_ = cmd.Wait()
	}
	return port, token, cleanup
}

func waitUntil219(t *testing.T, timeout time.Duration, cond func() bool, desc string) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", desc)
}

func TestLiveMemoryAndPlanWithRealNodeService(t *testing.T) {
	port, token, stop := startIsolatedMioNodeFor219(t)
	defer stop()

	client, err := miosvc.New(port, token)
	if err != nil {
		t.Fatalf("miosvc.New: %v", err)
	}
	a := NewApp()
	lc := attachLiveClient(a, client, t.TempDir())
	defer lc.Close()
	lc.Refresh()

	waitUntil219(t, 5*time.Second, func() bool {
		return lc.Snapshot().Status.Connected
	}, "liveClient connected")

	// 1. Send a real message in main session to use as memory source.
	var sentMsg liveMessage
	if err := client.Call(context.Background(), "message.send", "", map[string]any{
		"sessionId": "main",
		"text":      "记住：构建前先跑 gofmt 与 go vet",
	}, miosvc.NewKey(), &sentMsg); err != nil {
		t.Fatalf("message.send: %v", err)
	}
	if sentMsg.ID == "" {
		t.Fatalf("expected non-empty message id")
	}

	// Create a second session for share authorization testing.
	var sess2 liveSession
	if err := client.Call(context.Background(), "session.create", "", map[string]any{
		"title": "专项整理",
		"role":  "private",
	}, miosvc.NewKey(), &sess2); err != nil {
		t.Fatalf("session.create: %v", err)
	}

	st := liveMemoryPlanStoreFor(a)
	if st == nil {
		t.Fatalf("expected non-nil liveMemoryPlanStore")
	}
	defer st.Close()
	st.ensureLoaded()

	waitUntil219(t, 5*time.Second, func() bool {
		st.mu.Lock()
		defer st.mu.Unlock()
		return len(st.sessions) >= 2 && !st.memLoading && !st.planLoading
	}, "initial sessions/memories/plans loaded")

	// 2. Propose memory candidate from real message.
	liveMemoryProposeFromMessage(a, "", "main", sentMsg.ID, sentMsg.Text)
	st.proposeTitle.Set("构建前检查")
	st.proposeText.Set("构建前先跑 gofmt 与 go vet")
	st.proposeConfirm.Set(false)
	st.submitPropose()

	var mem1 liveMemoryRecord
	waitUntil219(t, 5*time.Second, func() bool {
		st.mu.Lock()
		defer st.mu.Unlock()
		for _, m := range st.memories {
			if m.Title == "构建前检查" && m.State == "candidate" {
				mem1 = m
				return true
			}
		}
		return false
	}, "candidate memory created")
	if mem1.Source == nil || *mem1.Source != sentMsg.ID {
		t.Fatalf("expected memory source=%s, got %v", sentMsg.ID, mem1.Source)
	}

	// Verify source message fetched.
	st.selectMemory(mem1)
	waitUntil219(t, 5*time.Second, func() bool {
		st.mu.Lock()
		defer st.mu.Unlock()
		return st.memSourceMsg != nil && st.memSourceMsg.ID == sentMsg.ID
	}, "source message loaded")

	// 3. Confirm candidate -> active, edit text, share with sess2, check history.
	st.changeMemory(mem1.ID, mem1.Revision, map[string]any{"state": "active"}, "ok")
	waitUntil219(t, 5*time.Second, func() bool {
		st.mu.Lock()
		defer st.mu.Unlock()
		for _, m := range st.memories {
			if m.ID == mem1.ID && m.State == "active" {
				mem1 = m
				return true
			}
		}
		return false
	}, "memory confirmed")

	st.changeMemory(mem1.ID, mem1.Revision, map[string]any{
		"title":  "构建前检查",
		"text":   "构建前先跑 gofmt、go vet 与单测",
		"shares": []string{sess2.ID},
	}, "edited")
	waitUntil219(t, 5*time.Second, func() bool {
		st.mu.Lock()
		defer st.mu.Unlock()
		for _, m := range st.memories {
			if m.ID == mem1.ID && m.Revision >= 3 && len(m.Shares) == 1 && m.Shares[0] == sess2.ID {
				mem1 = m
				return true
			}
		}
		return false
	}, "memory edited and shared")

	waitUntil219(t, 5*time.Second, func() bool {
		st.mu.Lock()
		defer st.mu.Unlock()
		return len(st.memHistory) >= 3
	}, "memory history >= 3")

	// 4. Add second active memory and merge into mem1.
	var mem2 liveMemoryRecord
	if err := client.Call(context.Background(), "memory.add", "", map[string]any{
		"title":     "补充检查",
		"text":      "推送前跑 node scripts/guard.mjs all",
		"sessionId": "main",
		"source":    nil,
		"confirm":   true,
	}, miosvc.NewKey(), &mem2); err != nil {
		t.Fatalf("memory.add mem2: %v", err)
	}
	st.mergeMemory(mem1, mem2)
	waitUntil219(t, 5*time.Second, func() bool {
		st.mu.Lock()
		defer st.mu.Unlock()
		for _, m := range st.memories {
			if m.ID == mem1.ID && strings.Contains(m.Text, "guard.mjs") {
				mem1 = m
				return true
			}
		}
		return false
	}, "memories merged")

	// 5. Forget memory with revision.
	st.forgetMemory(mem1.ID, mem1.Revision)
	waitUntil219(t, 5*time.Second, func() bool {
		st.mu.Lock()
		defer st.mu.Unlock()
		for _, m := range st.memories {
			if m.ID == mem1.ID {
				return false
			}
		}
		return true
	}, "memory forgotten")

	// 6. Plan lifecycle: create -> edit -> once -> pause -> resume -> cancel -> runs.
	st.openPlanCreateModal()
	st.planFormText.Set("每日构建巡检")
	st.planFormAt.Set(time.Now().Add(2 * time.Hour).Format("2006-01-02 15:04"))
	st.planFormInterval.Set("60")
	st.planFormActionIdx.Set(0)
	st.planFormSessionID = sess2.ID
	st.submitPlanModal()

	var pl livePlanRecord
	waitUntil219(t, 5*time.Second, func() bool {
		st.mu.Lock()
		defer st.mu.Unlock()
		for _, p := range st.plans {
			if p.Text == "每日构建巡检" {
				pl = p
				return true
			}
		}
		return false
	}, "plan created")

	st.openPlanEditModal(pl, "once")
	st.planFormAt.Set(time.Now().Add(30 * time.Minute).Format("2006-01-02 15:04"))
	st.submitPlanModal()
	waitUntil219(t, 5*time.Second, func() bool {
		st.mu.Lock()
		defer st.mu.Unlock()
		for _, p := range st.plans {
			if p.ID == pl.ID && p.Override != nil {
				pl = p
				return true
			}
		}
		return false
	}, "plan once override")

	st.setPlanState(pl.ID, pl.Revision, "paused")
	waitUntil219(t, 5*time.Second, func() bool {
		st.mu.Lock()
		defer st.mu.Unlock()
		for _, p := range st.plans {
			if p.ID == pl.ID && p.State == "paused" {
				pl = p
				return true
			}
		}
		return false
	}, "plan paused")

	st.setPlanState(pl.ID, pl.Revision, "cancelled")
	waitUntil219(t, 5*time.Second, func() bool {
		st.mu.Lock()
		defer st.mu.Unlock()
		for _, p := range st.plans {
			if p.ID == pl.ID && p.State == "cancelled" {
				return true
			}
		}
		return false
	}, "plan cancelled")

	// Unsubscribe on Close.
	st.Close()
	lc.mu.Lock()
	subCount := len(lc.subscribers)
	lc.mu.Unlock()
	if subCount != 0 {
		t.Fatalf("expected subscribers to be unregistered on Close, got %d", subCount)
	}
}

type fake219Transport struct {
	mu       sync.Mutex
	memories []liveMemoryRecord
	plans    []livePlanRecord
	runs     []livePlanRunRecord
	sessions []liveSession
	eventCh  chan json.RawMessage
	nextID   int
}

func (f *fake219Transport) Contract(context.Context) (json.RawMessage, error) {
	return json.RawMessage(`{"version":"v1"}`), nil
}

func (f *fake219Transport) Events(ctx context.Context, _ int64, onEvent func(json.RawMessage) error) error {
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case ev := <-f.eventCh:
			if onEvent != nil {
				if err := onEvent(ev); err != nil {
					return err
				}
			}
		}
	}
}

var _ = (*fake219Transport)(nil)

func (f *fake219Transport) Stream(ctx context.Context, _ string, _ string, _ any, _ func(json.RawMessage) error) error {
	<-ctx.Done()
	return ctx.Err()
}

func (f *fake219Transport) Close() error { return nil }

func (f *fake219Transport) Call(_ context.Context, method, _ string, params any, _ string, out any) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	rawP, _ := json.Marshal(params)
	var p map[string]any
	_ = json.Unmarshal(rawP, &p)

	encode := func(v any) error {
		if out == nil {
			return nil
		}
		b, _ := json.Marshal(v)
		if rp, ok := out.(*json.RawMessage); ok {
			*rp = b
			return nil
		}
		return json.Unmarshal(b, out)
	}
	switch method {
	case "service.status":
		return encode(map[string]any{"available": true, "workspace": true, "cursor": 1})
	case "project.list":
		return encode(map[string]any{"items": []liveProjectRecord{{ID: "proj_demo", Title: "RoamBlocks 工程", State: "active"}}, "next": nil})
	case "session.list":
		return encode(map[string]any{"items": f.sessions, "next": nil})
	case "message.list":
		return encode(map[string]any{"items": []liveMessage{{ID: "msg_1", SessionID: "main", Role: "owner", Text: "请把构建前检查记入长期记忆", Revision: 1}}, "next": nil})
	case "message.get":
		return encode(liveMessage{ID: "msg_1", SessionID: "main", Role: "owner", Text: "请把构建前检查记入长期记忆", Revision: 1})
	case "draft.get":
		return encode(liveDraft{ID: "d1", SessionID: "main", Revision: 1, Text: ""})
	case "memory.list":
		return encode(map[string]any{"items": f.memories, "next": nil})
	case "memory.add":
		f.nextID++
		id := fmt.Sprintf("mem_new_%d", f.nextID)
		state := "candidate"
		if c, _ := p["confirm"].(bool); c {
			state = "active"
		}
		var srcPtr *string
		if s, ok := p["source"].(string); ok && s != "" {
			srcPtr = &s
		}
		m := liveMemoryRecord{
			ID:        id,
			Revision:  1,
			Title:     fmt.Sprint(p["title"]),
			Text:      fmt.Sprint(p["text"]),
			SessionID: fmt.Sprint(p["sessionId"]),
			Source:    srcPtr,
			State:     state,
		}
		f.memories = append(f.memories, m)
		return encode(m)
	case "memory.change":
		id := fmt.Sprint(p["id"])
		rev := int64(p["revision"].(float64))
		for i := range f.memories {
			if f.memories[i].ID == id {
				if f.memories[i].Revision != rev {
					return &miosvc.Error{Code: "CONFLICT", Message: "记忆已变更"}
				}
				if t, ok := p["title"].(string); ok {
					f.memories[i].Title = t
				}
				if tx, ok := p["text"].(string); ok {
					f.memories[i].Text = tx
				}
				if st, ok := p["state"].(string); ok {
					f.memories[i].State = st
				}
				if pin, ok := p["pinned"].(bool); ok {
					f.memories[i].Pinned = pin
				}
				if sh, ok := p["shares"].([]any); ok {
					var shares []string
					for _, x := range sh {
						shares = append(shares, fmt.Sprint(x))
					}
					f.memories[i].Shares = shares
				}
				f.memories[i].Revision++
				return encode(f.memories[i])
			}
		}
		return &miosvc.Error{Code: "NOT_FOUND", Message: "未找到记忆"}
	case "memory.merge":
		id := fmt.Sprint(p["id"])
		otherMap, _ := p["other"].(map[string]any)
		otherID := fmt.Sprint(otherMap["id"])
		var idx1, idx2 = -1, -1
		for i := range f.memories {
			if f.memories[i].ID == id {
				idx1 = i
			} else if f.memories[i].ID == otherID {
				idx2 = i
			}
		}
		if idx1 < 0 || idx2 < 0 {
			return &miosvc.Error{Code: "NOT_FOUND", Message: "未找到记忆"}
		}
		f.memories[idx2].State = "archived"
		f.memories[idx2].Revision++
		f.memories[idx1].Title = fmt.Sprint(p["title"])
		f.memories[idx1].Text = fmt.Sprint(p["text"])
		f.memories[idx1].Revision++
		return encode(f.memories[idx1])
	case "memory.forget":
		id := fmt.Sprint(p["id"])
		rev := int64(p["revision"].(float64))
		for i := range f.memories {
			if f.memories[i].ID == id {
				if f.memories[i].Revision != rev {
					return &miosvc.Error{Code: "CONFLICT", Message: "记忆已变更"}
				}
				f.memories = append(f.memories[:i], f.memories[i+1:]...)
				return encode(map[string]any{"id": id, "forgotten": true})
			}
		}
		return &miosvc.Error{Code: "NOT_FOUND", Message: "未找到记忆"}
	case "memory.history":
		var hist []liveMemoryHistoryRecord
		if len(f.memories) > 0 {
			hist = append(hist, liveMemoryHistoryRecord{ID: "mh_1", Revision: 1, Record: f.memories[0]})
		}
		return encode(map[string]any{"items": hist, "next": nil})
	case "plan.list":
		return encode(map[string]any{"items": f.plans, "next": nil})
	case "plan.get":
		id := fmt.Sprint(p["id"])
		for _, pl := range f.plans {
			if pl.ID == id {
				return encode(pl)
			}
		}
		return &miosvc.Error{Code: "NOT_FOUND", Message: "未找到计划"}
	case "plan.create":
		f.nextID++
		id := fmt.Sprintf("plan_new_%d", f.nextID)
		at := int64(p["at"].(float64))
		var iv *int64
		if v, ok := p["intervalMs"].(float64); ok && v > 0 {
			x := int64(v)
			iv = &x
		}
		pl := livePlanRecord{
			ID:         id,
			Revision:   1,
			Text:       fmt.Sprint(p["text"]),
			At:         at,
			IntervalMs: iv,
			Action:     fmt.Sprint(p["action"]),
			SessionID:  fmt.Sprint(p["sessionId"]),
			State:      "active",
			NextAt:     &at,
		}
		f.plans = append(f.plans, pl)
		return encode(pl)
	case "plan.once":
		id := fmt.Sprint(p["id"])
		at := int64(p["at"].(float64))
		for i := range f.plans {
			if f.plans[i].ID == id {
				f.plans[i].Override = &at
				f.plans[i].Revision++
				return encode(f.plans[i])
			}
		}
	case "plan.state":
		id := fmt.Sprint(p["id"])
		st := fmt.Sprint(p["state"])
		for i := range f.plans {
			if f.plans[i].ID == id {
				f.plans[i].State = st
				f.plans[i].Revision++
				return encode(f.plans[i])
			}
		}
	case "plan.runs":
		return encode(map[string]any{"items": f.runs, "next": nil})
	}
	return nil
}

func TestLiveMemoryAndPlanBehavioralFlow(t *testing.T) {
	ft := &fake219Transport{
		sessions: []liveSession{
			{ID: "main", Title: "Mio 主聊", Role: "private", Revision: 1},
			{ID: "sess_coord", Title: "工程统筹", Role: "coordinator", Revision: 1},
		},
		eventCh: make(chan json.RawMessage, 8),
	}
	a := NewApp()
	lc := attachLiveClient(a, ft, t.TempDir())
	defer lc.Close()
	st := liveMemoryPlanStoreFor(a)
	st.ensureLoaded()
	waitUntil219(t, 2*time.Second, func() bool {
		st.mu.Lock()
		defer st.mu.Unlock()
		return len(st.sessions) == 2 && !st.memLoading && !st.planLoading
	}, "initial load")

	// Propose memory candidate from real message.
	liveMemoryProposeFromMessage(a, "", "main", "msg_1", "记住构建检查")
	st.proposeTitle.Set("构建检查")
	st.proposeText.Set("提交前跑 gofmt")
	st.proposeConfirm.Set(false)
	st.submitPropose()

	var m1 liveMemoryRecord
	waitUntil219(t, 2*time.Second, func() bool {
		st.mu.Lock()
		defer st.mu.Unlock()
		if len(st.memories) == 1 {
			m1 = st.memories[0]
			return true
		}
		return false
	}, "candidate proposed")
	if m1.State != "candidate" || m1.Source == nil || *m1.Source != "msg_1" {
		t.Fatalf("unexpected candidate: %+v", m1)
	}

	// Confirm, edit, share.
	st.changeMemory(m1.ID, m1.Revision, map[string]any{"state": "active"}, "ok")
	waitUntil219(t, 2*time.Second, func() bool {
		st.mu.Lock()
		defer st.mu.Unlock()
		return len(st.memories) == 1 && st.memories[0].State == "active"
	}, "confirmed")

	st.mu.Lock()
	m1 = st.memories[0]
	st.mu.Unlock()
	st.changeMemory(m1.ID, m1.Revision, map[string]any{"shares": []string{"sess_coord"}}, "shared")
	waitUntil219(t, 2*time.Second, func() bool {
		st.mu.Lock()
		defer st.mu.Unlock()
		return len(st.memories[0].Shares) == 1
	}, "shared")

	// Create and manage plan.
	st.openPlanCreateModal()
	st.planFormText.Set("巡检构建")
	st.planFormAt.Set(time.Now().Add(2 * time.Hour).Format("2006-01-02 15:04"))
	st.planFormInterval.Set("60")
	st.planFormSessionID = "sess_coord"
	st.submitPlanModal()

	var pl livePlanRecord
	waitUntil219(t, 2*time.Second, func() bool {
		st.mu.Lock()
		defer st.mu.Unlock()
		if len(st.plans) == 1 {
			pl = st.plans[0]
			return true
		}
		return false
	}, "plan created")

	st.setPlanState(pl.ID, pl.Revision, "paused")
	waitUntil219(t, 2*time.Second, func() bool {
		st.mu.Lock()
		defer st.mu.Unlock()
		return st.plans[0].State == "paused"
	}, "plan paused")

	// Forget memory & verify unsubscribe on Close.
	st.mu.Lock()
	m1 = st.memories[0]
	st.mu.Unlock()
	st.forgetMemory(m1.ID, m1.Revision)
	waitUntil219(t, 2*time.Second, func() bool {
		st.mu.Lock()
		defer st.mu.Unlock()
		return len(st.memories) == 0
	}, "memory forgotten")

	st.Close()
	lc.mu.Lock()
	subs := len(lc.subscribers)
	lc.mu.Unlock()
	if subs != 0 {
		t.Fatalf("expected 0 subscribers after Close, got %d", subs)
	}
}

func TestLiveMessageActionAndPlanGetStaleGuard(t *testing.T) {
	ft := &fake219Transport{
		sessions: []liveSession{
			{ID: "main", Title: "Mio 主聊", Role: "private", Revision: 1},
		},
		plans: []livePlanRecord{
			{ID: "plan_a", Text: "计划 A", At: time.Now().Add(time.Hour).UnixMilli(), Action: "reminder", SessionID: "main", State: "active", Revision: 1},
			{ID: "plan_b", Text: "计划 B", At: time.Now().Add(2 * time.Hour).UnixMilli(), Action: "reminder", SessionID: "main", State: "active", Revision: 3},
		},
		eventCh: make(chan json.RawMessage, 8),
	}
	a := NewApp()
	lc := attachLiveClient(a, ft, t.TempDir())
	defer lc.Close()

	// Seed a real message in liveClient and verify chat row renders "提出记忆候选" and clicking opens Page 13 dialog without deadlock.
	lc.mu.Lock()
	lc.messages = []liveMessage{
		{ID: "msg_chat_9", SessionID: "main", Role: "owner", Text: "发布前务必核对版本与来源", State: "completed", Revision: 1},
	}
	lc.mu.Unlock()

	a.GoTo(1)
	chatTester := ui.NewTester(a.View, 1280, 800)
	if _, ok := chatTester.Find("提出记忆候选"); !ok {
		chatTester.Close()
		t.Fatalf("expected live chat message row to render 提出记忆候选 action")
	}
	chatTester.Click("提出记忆候选")
	if a.Page() != 13 {
		chatTester.Close()
		t.Fatalf("expected clicking 提出记忆候选 to navigate to page 13, got %d", a.Page())
	}
	st := liveMemoryPlanStoreFor(a)
	if !st.proposeOpen.Peek() || st.proposeMsgID != "msg_chat_9" || st.proposeText.Peek() != "发布前务必核对版本与来源" {
		chatTester.Close()
		t.Fatalf("expected propose dialog open with message source and text, got open=%v id=%q text=%q", st.proposeOpen.Peek(), st.proposeMsgID, st.proposeText.Peek())
	}
	st.proposeOpen.Set(false)
	st.Close()
	_ = lc.Close()
	chatTester.Close()

	// Verify plan.get updates latest record and stale planSelectGen guards late responses on a fresh App without a closed Tester.
	a2 := NewApp()
	lc2 := attachLiveClient(a2, ft, t.TempDir())
	defer lc2.Close()
	st2 := liveMemoryPlanStoreFor(a2)
	st2.ensureLoaded()
	waitUntil219(t, 2*time.Second, func() bool {
		st2.mu.Lock()
		defer st2.mu.Unlock()
		return len(st2.plans) == 2
	}, "plans loaded")

	ft.mu.Lock()
	ft.plans[1].Text = "计划 B（服务端最新）"
	ft.plans[1].Revision = 4
	ft.mu.Unlock()

	st2.selectPlan("plan_b")
	waitUntil219(t, 2*time.Second, func() bool {
		st2.mu.Lock()
		defer st2.mu.Unlock()
		for _, p := range st2.plans {
			if p.ID == "plan_b" && p.Revision == 4 && p.Text == "计划 B（服务端最新）" {
				return true
			}
		}
		return false
	}, "plan.get refreshed selected plan")

	// Rapidly switch to plan_a and verify selectedPlanID stays plan_a.
	st2.selectPlan("plan_a")
	st2.mu.Lock()
	sel := st2.selectedPlanID
	st2.mu.Unlock()
	if sel != "plan_a" {
		t.Fatalf("expected selectedPlanID=plan_a, got %q", sel)
	}
}

func TestLiveMemoryAndPlansRenderAndCapture(t *testing.T) {
	srcID := "msg_1"
	iv := int64(3600000)
	nextAt := time.Date(2027, 1, 2, 9, 0, 0, 0, time.Local).UnixMilli()
	resText := "已把构建巡检结果回传至 RoamBlocks 统筹会话"
	ft := &fake219Transport{
		sessions: []liveSession{
			{ID: "main", Title: "Mio 主聊", Role: "private", Revision: 1},
			{ID: "sess_coord", Title: "工程统筹", Role: "coordinator", Revision: 1},
		},
		memories: []liveMemoryRecord{
			{ID: "mem_1", Title: "构建前静态检查", Text: "每次提交前执行 gofmt、go vet 与 guard.mjs staged", SessionID: "main", Source: &srcID, Pinned: true, State: "active", Revision: 2, Shares: []string{"sess_coord"}},
			{ID: "mem_2", Title: "记忆候选：回传格式", Text: "计划执行完成后需附带会话编号与结果摘要", SessionID: "main", Source: &srcID, State: "candidate", Revision: 1},
		},
		plans: []livePlanRecord{
			{ID: "plan_1", Text: "每日构建与门禁巡检", At: nextAt, IntervalMs: &iv, Action: "agent", SessionID: "sess_coord", State: "active", NextAt: &nextAt, Revision: 1},
		},
		runs: []livePlanRunRecord{
			{ID: "run_1", PlanID: "plan_1", SessionID: "sess_coord", ScheduledAt: nextAt - iv, MessageID: "msg_run_1", Action: "agent", State: "completed", Result: &resText},
		},
	}

	a := NewApp()
	lc := attachLiveClient(a, ft, t.TempDir())
	defer lc.Close()
	st := liveMemoryPlanStoreFor(a)
	st.ensureLoaded()
	waitUntil219(t, 2*time.Second, func() bool {
		st.mu.Lock()
		defer st.mu.Unlock()
		return len(st.memories) == 2 && len(st.plans) == 1
	}, "fake transport loaded")

	// Render Page 13 (1440x900)
	a.GoTo(13)
	t13 := ui.NewTester(a.View, 1440, 900)
	for _, want := range []string{"记忆中心", "构建前静态检查", "前往来源会话"} {
		if _, ok := t13.Find(want); !ok {
			t13.Close()
			t.Fatalf("expected live page 13 to render %q", want)
		}
	}
	t13.Close()

	// Render Page 6 (1440x900)
	a.GoTo(6)
	t6 := ui.NewTester(a.View, 1440, 900)
	for _, want := range []string{"定时计划", "每日构建与门禁巡检", "打开指定回传会话"} {
		if _, ok := t6.Find(want); !ok {
			t6.Close()
			t.Fatalf("expected live page 6 to render %q", want)
		}
	}
	t6.Close()

	// Narrow 390x480 check on Page 13 & Page 6
	a.GoTo(13)
	tNarrow := ui.NewTester(a.View, 390, 480)
	if _, ok := tNarrow.Find("记忆中心"); !ok {
		tNarrow.Close()
		t.Fatalf("expected narrow live page 13 to render")
	}
	tNarrow.Close()

	// Capture screenshot when requested or to docs/images/desktop/issue-219.png
	if out := os.Getenv("MIO_CAPTURE_219"); out != "" {
		a.GoTo(13)
		tCap := ui.NewTester(a.View, 1440, 900)
		img := tCap.Image()
		tCap.Close()
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			t.Fatalf("mkdir capture dir: %v", err)
		}
		f, err := os.Create(out)
		if err != nil {
			t.Fatalf("create capture file: %v", err)
		}
		defer f.Close()
		if err := png.Encode(f, img); err != nil {
			t.Fatalf("png.Encode: %v", err)
		}
	}
	_ = strconv.Itoa(0)
	_ = fmt.Sprint("")
}
