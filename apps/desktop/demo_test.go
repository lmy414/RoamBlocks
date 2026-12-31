package main

import (
	"strings"
	"testing"
)

func TestInitialDemoMatchesDesignScreens(t *testing.T) {
	d := newDemo()

	if d.Nav != NavChat || d.SessionID != SessionMioMain || d.TaskID != "" {
		t.Fatalf("unexpected initial route: nav=%q session=%q task=%q", d.Nav, d.SessionID, d.TaskID)
	}
	if len(d.Contacts) != 2 || d.Contact(ContactMioID).Name != "Mio" || d.Contact(ContactBotID).Name != "RoamBlocks 工程 Bot" {
		t.Fatalf("unexpected contacts: %+v", d.Contacts)
	}

	wantTabs := []string{SessionMioMain, SessionBotMain, SessionCoord, SessionDev, SessionReview}
	tabs := d.Tabs()
	if len(tabs) != len(wantTabs) {
		t.Fatalf("tabs = %d, want %d", len(tabs), len(wantTabs))
	}
	for i, id := range wantTabs {
		if tabs[i].ID != id {
			t.Fatalf("tab[%d] = %q, want %q", i, tabs[i].ID, id)
		}
	}

	subs := d.SubSessions(ContactBotID)
	if len(subs) != 3 || subs[0].ID != SessionCoord || subs[1].ID != SessionDev || subs[2].ID != SessionReview {
		t.Fatalf("unexpected sub sessions: %+v", subs)
	}
	if subs[0].Title != "统筹" || subs[1].Title != "开发 · 侧栏重构" || subs[2].Title != "独立审查 · #14" {
		t.Fatalf("unexpected sub session titles: %q %q %q", subs[0].Title, subs[1].Title, subs[2].Title)
	}

	// 定稿 02：统筹初始为执行中（停止生成态），模型与上下文比例一致。
	coord := d.Session(SessionCoord)
	if !coord.Running || coord.Model != "Claude Opus 4" || coord.Effort != "高" || coord.ContextPct != 46 || coord.Placeholder != "继续补充统筹要求…" {
		t.Fatalf("unexpected coord session: %+v", coord)
	}
	if coord.TaskID != "#12" || coord.TaskLink != "#12 侧栏重构" || coord.PaneTab != PaneHistory {
		t.Fatalf("unexpected coord links: %+v", coord)
	}

	// 定稿 03：独立审查与审批块引用同一条审批。
	review := d.Session(SessionReview)
	if review.Running || review.Model != "GPT-5" || review.ContextPct != 19 || review.Placeholder != "补充审查意见…" {
		t.Fatalf("unexpected review session: %+v", review)
	}
	if review.TaskID != "#14" || review.TaskLink != "#14 导航焦点与热更新" || review.PaneTab != "" {
		t.Fatalf("unexpected review links: %+v", review)
	}
	approvalRef := ""
	for _, b := range review.Messages[len(review.Messages)-1].Blocks {
		if b.Kind == BlockApproval {
			approvalRef = b.ApprovalID
		}
	}
	if approvalRef != "hot-update-14" {
		t.Fatalf("review message approval block = %q", approvalRef)
	}

	// 01 Mio 主对话与右侧 #12 看板。
	mioMain := d.Session(SessionMioMain)
	if mioMain.Model != "Claude Sonnet 4" || mioMain.Effort != "高" || mioMain.ContextPct != 28 || mioMain.PaneTab != PaneBoard {
		t.Fatalf("unexpected mio main session: %+v", mioMain)
	}
	if mioMain.TaskID != "#12" || mioMain.Placeholder != "发消息，@ 或 /" {
		t.Fatalf("unexpected mio main links: %+v", mioMain)
	}
	if len(mioMain.Messages) != 2 || !mioMain.Messages[0].FromUser || mioMain.Messages[1].Author != "Mio" || mioMain.Messages[1].Time != "19:04" {
		t.Fatalf("unexpected mio messages: %+v", mioMain.Messages)
	}
	for _, m := range mioMain.Messages {
		if m.Origin != OriginSeed {
			t.Fatalf("seed message origin = %q", m.Origin)
		}
	}
	if got := len(mioMain.Messages[1].Blocks); got != 6 {
		t.Fatalf("mio reply blocks = %d, want 6", got)
	}
	if b := mioMain.Messages[1].Blocks[2]; b.Kind != BlockToolBlock || b.MoreLines != 24 || len(b.Output) != 6 || b.Output[0] != "PASS  sidebar  (6 assertions, 412ms)" {
		t.Fatalf("unexpected tool block: %+v", b)
	}
	if b := mioMain.Messages[1].Blocks[3]; b.Kind != BlockCompact || b.Text != "上下文已压缩 · 184k → 48k" {
		t.Fatalf("unexpected compact block: %+v", b)
	}
	if b := mioMain.Messages[1].Blocks[4]; b.Kind != BlockCoord || b.Count != 3 || b.TargetSessionID != SessionCoord {
		t.Fatalf("unexpected coord block: %+v", b)
	}

	// 运行中计数来自进行中任务：工程 Bot #12、#16 = 2。
	if got := d.RunningCount(ContactBotID); got != 2 {
		t.Fatalf("bot running count = %d, want 2", got)
	}
	if got := d.BackgroundRunningCount(); got != 2 {
		t.Fatalf("background running count = %d, want 2", got)
	}
	if got := len(d.BackgroundRunningTasks()); got != 2 {
		t.Fatalf("background running tasks = %d, want 2", got)
	}
	if got := d.RunningCount(ContactMioID); got != 1 {
		t.Fatalf("mio running count = %d, want 1", got)
	}
}

func TestBotMainShares05And09And17Conversation(t *testing.T) {
	d := newDemo()
	s := d.Session(SessionBotMain)
	if s == nil {
		t.Fatal("missing bot-main session")
	}
	if s.Model != "Claude Sonnet 4" || s.Effort != "中" || s.ContextPct != 34 {
		t.Fatalf("unexpected bot-main composer: %+v", s)
	}
	// 05 → 09 → 17 的连续对话：4 + 2 + 2 = 8 条。
	if len(s.Messages) != 8 {
		t.Fatalf("bot-main messages = %d, want 8", len(s.Messages))
	}
	wantTimes := []string{"", "19:22", "", "19:24", "", "19:26", "", "19:38"}
	for i, want := range wantTimes {
		if s.Messages[i].Time != want {
			t.Fatalf("message[%d].Time = %q, want %q", i, s.Messages[i].Time, want)
		}
		if s.Messages[i].Origin != OriginSeed {
			t.Fatalf("message[%d].Origin = %q", i, s.Messages[i].Origin)
		}
		if s.Messages[i].FromUser != (i%2 == 0) {
			t.Fatalf("message[%d].FromUser = %v", i, s.Messages[i].FromUser)
		}
	}
	if got := s.Messages[1].Blocks[0]; got.Kind != BlockToolRow || got.Text != "open_browser · 127.0.0.1:5173/workbench" || got.Meta != "200 OK" {
		t.Fatalf("unexpected 05 tool row: %+v", got)
	}
	var actionsBlock *Block
	for i := range s.Messages[1].Blocks {
		if s.Messages[1].Blocks[i].Kind == BlockActions {
			actionsBlock = &s.Messages[1].Blocks[i]
		}
	}
	if actionsBlock == nil || len(actionsBlock.Actions) != 2 || actionsBlock.Actions[0].Label != "切到安全终端" || actionsBlock.Actions[1].Label != "全宽打开浏览器" {
		t.Fatalf("unexpected 05 actions: %+v", actionsBlock)
	}
	// 17 的中断步骤保留已输出内容与重试提示。
	errBlock := s.Messages[7].Blocks[1]
	if errBlock.Kind != BlockToolBlock || errBlock.State != "error" || errBlock.Meta != "已中断" || errBlock.ActionLabel != "重试此步骤" {
		t.Fatalf("unexpected 17 error block: %+v", errBlock)
	}
	if len(errBlock.Output) != 3 || errBlock.Output[2] != "WAIT  integration-tests (11/19)..." {
		t.Fatalf("unexpected 17 output: %+v", errBlock.Output)
	}
	if !strings.Contains(errBlock.Hint, "桥接连接断开") {
		t.Fatalf("unexpected 17 hint: %q", errBlock.Hint)
	}

	// 05/09/17 共用同一会话：只切换右栏页签，消息与草稿保持同一份。
	if !d.OpenSession(SessionBotMain) {
		t.Fatal("open bot-main failed")
	}
	if !d.SetDraft(SessionBotMain, "离线草稿保留") {
		t.Fatal("set bot-main draft failed")
	}
	if !d.SelectPane(PaneTerminal) {
		t.Fatal("select terminal failed")
	}
	if s.PaneTab != PaneTerminal || d.ActiveSession().ID != SessionBotMain || d.Draft(SessionBotMain) != "离线草稿保留" {
		t.Fatalf("shared bot-main state broken: pane=%q session=%q draft=%q", s.PaneTab, d.SessionID, d.Draft(SessionBotMain))
	}
	if len(s.Messages) != 8 {
		t.Fatalf("switching pane changed messages: %d", len(s.Messages))
	}
	if !d.SelectPane(PaneHistory) || len(s.Messages) != 8 {
		t.Fatal("switching to history pane failed")
	}

	// 10 开发会话独立，带 19:14 消息与 files 页签。
	dev := d.Session(SessionDev)
	if dev.Model != "Claude Opus 4" || dev.Effort != "高" || dev.ContextPct != 41 || dev.PaneTab != PaneFiles {
		t.Fatalf("unexpected dev session: %+v", dev)
	}
	if len(dev.Messages) != 2 || dev.Messages[1].Time != "19:14" || dev.Messages[1].Blocks[0].Text != "git diff --stat wt/sidebar-cleanup" || dev.Messages[1].Blocks[0].Meta != "+34 -18" {
		t.Fatalf("unexpected dev messages: %+v", dev.Messages)
	}
}

func TestDraftPersistsAcrossSwitchingAndSending(t *testing.T) {
	d := newDemo()
	if got := d.Draft(SessionCoord); got != "" {
		t.Fatalf("initial coord draft = %q", got)
	}
	if d.SendDraft(SessionCoord) {
		t.Fatal("empty draft should not send")
	}

	if !d.SetDraft(SessionCoord, "继续补充统筹要求：保留底部分页条") {
		t.Fatal("SetDraft failed")
	}
	if !d.SetDraft(SessionCoord, "继续补充统筹要求：保留底部分页条") {
		t.Fatal("idempotent SetDraft failed")
	}
	if d.Revision() != 1 {
		t.Fatalf("same draft should not bump twice, rev=%d", d.Revision())
	}

	// 切换会话、任务、看板、审批和版本后再回来，草稿仍在。
	if !d.SetDraft(SessionReview, "补充审查意见草稿") || !d.SetDraft(SessionBotMain, "离线草稿已本地保存") {
		t.Fatal("set other drafts failed")
	}
	d.OpenSession(SessionDev)
	d.OpenTask("#12")
	d.SelectNav(NavUpdate)
	d.SelectNav(NavBoard)
	d.BackToBoard()
	d.ResolveApproval("dependency-xterm", false)
	d.Rollback("v0.3.15")
	d.OpenSession(SessionCoord)
	if got := d.Draft(SessionCoord); got != "继续补充统筹要求：保留底部分页条" {
		t.Fatalf("coord draft lost: %q", got)
	}
	if got := d.Draft(SessionReview); got != "补充审查意见草稿" {
		t.Fatalf("review draft lost: %q", got)
	}
	if got := d.Draft(SessionBotMain); got != "离线草稿已本地保存" {
		t.Fatalf("bot-main draft lost: %q", got)
	}

	// 发送：追加站长消息（Origin user），清空草稿，不自动生成回复。
	coord := d.Session(SessionCoord)
	before := len(coord.Messages)
	if !d.SendDraft(SessionCoord) {
		t.Fatal("SendDraft failed")
	}
	if len(coord.Messages) != before+1 {
		t.Fatalf("messages = %d, want %d", len(coord.Messages), before+1)
	}
	msg := coord.Messages[len(coord.Messages)-1]
	if msg.Origin != OriginUser || !msg.FromUser || msg.Author != "站长" || msg.Time != "刚刚" || len(msg.Blocks) != 1 || msg.Blocks[0].Text != "继续补充统筹要求：保留底部分页条" {
		t.Fatalf("unexpected sent message: %+v", msg)
	}
	if d.Draft(SessionCoord) != "" {
		t.Fatalf("draft not cleared: %q", d.Draft(SessionCoord))
	}
	if coord.Messages[0].Origin != OriginSeed {
		t.Fatalf("seed message origin changed: %q", coord.Messages[0].Origin)
	}
	if d.SendDraft(SessionCoord) {
		t.Fatal("second send on empty draft should fail")
	}
}

func TestMockRepliesAppendStreamStopAndDistinguishOrigin(t *testing.T) {
	d := newDemo()
	coord := d.Session(SessionCoord)
	before := len(coord.Messages)

	// 完整模拟回复。
	full := d.AppendMockReply(SessionCoord, "本地模拟回复内容")
	if full == nil || full.Origin != OriginMock || full.FromUser || full.Author != "RoamBlocks 工程 Bot" || full.Time != "刚刚" || full.Streaming {
		t.Fatalf("unexpected full mock reply: %+v", full)
	}
	if len(full.Blocks) != 1 || full.Blocks[0].Kind != BlockProse || full.Blocks[0].Text != "本地模拟回复内容" {
		t.Fatalf("unexpected mock reply blocks: %+v", full.Blocks)
	}
	if def := d.AppendMockReply(SessionCoord, "   "); def == nil || def.Blocks[0].Text == "" {
		t.Fatalf("empty text should use default mock reply: %+v", def)
	}
	if d.AppendMockReply("missing", "x") != nil {
		t.Fatal("unknown session should return nil")
	}

	// 停止生成：02 初始 Running=true。
	if !coord.Running {
		t.Fatal("coord should start running")
	}
	if !d.StopGeneration(SessionCoord) {
		t.Fatal("StopGeneration failed")
	}
	if coord.Running {
		t.Fatal("coord still running after stop")
	}
	if d.StopGeneration(SessionCoord) {
		t.Fatal("second StopGeneration should return false")
	}

	// 流式模拟回复：追加、分片、停止保留已输出部分。
	stream := d.StartMockReply(SessionCoord)
	if stream == nil || !stream.Streaming || stream.Origin != OriginMock || !coord.Running {
		t.Fatalf("unexpected streaming reply: %+v running=%v", stream, coord.Running)
	}
	if again := d.StartMockReply(SessionCoord); again != stream {
		t.Fatal("StartMockReply should reuse the active streaming reply")
	}
	if !d.AppendMockReplyChunk(SessionCoord, "第一段，") || !d.AppendMockReplyChunk(SessionCoord, "第二段") {
		t.Fatal("AppendMockReplyChunk failed")
	}
	if got := stream.Blocks[0].Text; got != "第一段，第二段" {
		t.Fatalf("stream text = %q", got)
	}
	if !d.StopGeneration(SessionCoord) {
		t.Fatal("stop streaming failed")
	}
	if stream.Streaming || !stream.Stopped || stream.Blocks[0].Text != "第一段，第二段" || coord.Running {
		t.Fatalf("stopped stream state wrong: %+v running=%v", stream, coord.Running)
	}
	if d.AppendMockReplyChunk(SessionCoord, "追加") {
		t.Fatal("chunk after stop should fail")
	}

	// 正常结束流式回复不标记 Stopped。
	s2 := d.StartMockReply(SessionCoord)
	if s2 == stream {
		t.Fatal("stopped stream should not be reused")
	}
	if !d.AppendMockReplyChunk(SessionCoord, "完整内容") || !d.FinishMockReply(SessionCoord) {
		t.Fatal("finish mock reply failed")
	}
	if s2.Streaming || s2.Stopped || s2.Blocks[0].Text != "完整内容" || coord.Running {
		t.Fatalf("finished stream state wrong: %+v running=%v", s2, coord.Running)
	}
	if d.FinishMockReply(SessionCoord) {
		t.Fatal("FinishMockReply with nothing streaming should return false")
	}

	// 直接追加自定义消息会补齐字段。
	custom := &Message{FromUser: true, Blocks: []Block{prose("自定义")}}
	if !d.AppendMessage(SessionCoord, custom) {
		t.Fatal("AppendMessage failed")
	}
	if custom.ID == "" || custom.Origin != OriginCustom || custom.Author != "站长" || custom.Time != "刚刚" {
		t.Fatalf("AppendMessage defaults wrong: %+v", custom)
	}
	if d.AppendMessage(SessionCoord, nil) || d.AppendMessage("missing", &Message{}) {
		t.Fatal("invalid AppendMessage should fail")
	}

	// Mio 会话的模拟回复作者是 Mio。
	reply := d.AppendMockReply(SessionMioMain, "Mio 模拟回复")
	if reply == nil || reply.Author != "Mio" {
		t.Fatalf("mio mock author = %+v", reply)
	}

	// 新消息不改变原有 seed 消息的来源标记。
	seeded := 0
	for _, m := range coord.Messages {
		if m.Origin == OriginSeed {
			seeded++
		}
	}
	if seeded != 1 {
		t.Fatalf("seed messages in coord = %d, want 1", seeded)
	}
	// before 是 1 条 seed；新增：full、default、stream1、stream2、custom = 5 条。
	if len(coord.Messages) != before+5 {
		t.Fatalf("coord messages = %d, want %d", len(coord.Messages), before+5)
	}
}

func TestBoardTasksPaginationFiltersAndActions(t *testing.T) {
	d := newDemo()
	v := d.BoardView()
	if v.Filter != FilterAll || v.Page != 1 || v.PageSize != 10 || v.Pages != 3 {
		t.Fatalf("unexpected board view meta: %+v", v)
	}
	if v.Total != 21 || v.AllTotal != 21 || v.From != 1 || v.To != 10 {
		t.Fatalf("unexpected board counts: %+v", v)
	}
	if len(v.Groups) != 3 {
		t.Fatalf("board groups = %d, want 3", len(v.Groups))
	}
	if v.Groups[0].Label != TaskDoing || len(v.Groups[0].Tasks) != 3 {
		t.Fatalf("doing group = %+v", v.Groups[0])
	}
	if len(v.Groups[1].Tasks) != 2 || len(v.Groups[2].Tasks) != 5 {
		t.Fatalf("group counts = %d/%d, want 2/5", len(v.Groups[1].Tasks), len(v.Groups[2].Tasks))
	}
	wantIDs := []string{"#12", "#15", "#16", "#14", "#13", "#11", "#10", "#9", "#8", "#7"}
	var gotIDs []string
	for _, g := range v.Groups {
		for _, task := range g.Tasks {
			gotIDs = append(gotIDs, task.ID)
		}
	}
	if strings.Join(gotIDs, ",") != strings.Join(wantIDs, ",") {
		t.Fatalf("board page 1 ids = %v, want %v", gotIDs, wantIDs)
	}

	if !d.SetBoardPage(2) {
		t.Fatal("SetBoardPage(2) failed")
	}
	v = d.BoardView()
	if v.Page != 2 || v.From != 11 || v.To != 20 || len(v.Groups) != 1 || len(v.Groups[0].Tasks) != 10 {
		t.Fatalf("unexpected board page 2: %+v", v)
	}
	if v.Groups[0].Label != TaskDone {
		t.Fatalf("page 2 group = %q", v.Groups[0].Label)
	}
	if !d.SetBoardPage(3) {
		t.Fatal("SetBoardPage(3) failed")
	}
	v = d.BoardView()
	if v.Page != 3 || v.From != 21 || v.To != 21 || len(v.Groups[0].Tasks) != 1 || v.Groups[0].Tasks[0].ID != "#1" {
		t.Fatalf("unexpected board page 3: %+v", v)
	}
	if d.SetBoardPage(0) || d.SetBoardPage(4) {
		t.Fatal("out of range board page should fail")
	}

	if !d.SetBoardFilter(FilterDoing) {
		t.Fatal("SetBoardFilter(doing) failed")
	}
	v = d.BoardView()
	if v.Filter != FilterDoing || v.Page != 1 || v.Total != 3 || v.Pages != 1 || v.From != 1 || v.To != 3 {
		t.Fatalf("unexpected doing filter: %+v", v)
	}
	if len(v.Groups) != 1 || len(v.Groups[0].Tasks) != 3 || v.Groups[0].Tasks[0].ID != "#12" {
		t.Fatalf("unexpected doing rows: %+v", v.Groups)
	}
	if !d.SetBoardFilter(FilterReviewing) {
		t.Fatal("SetBoardFilter(reviewing) failed")
	}
	v = d.BoardView()
	if v.Total != 2 || len(v.Groups[0].Tasks) != 2 || v.Groups[0].Tasks[0].ID != "#14" || v.Groups[0].Tasks[1].ID != "#13" {
		t.Fatalf("unexpected reviewing filter: %+v", v)
	}
	if !d.SetBoardFilter(FilterDone) {
		t.Fatal("SetBoardFilter(done) failed")
	}
	v = d.BoardView()
	if v.Total != 16 || v.Pages != 2 || v.To != 10 || len(v.Groups[0].Tasks) != 10 {
		t.Fatalf("unexpected done filter: %+v", v)
	}
	if d.SetBoardFilter("无效") {
		t.Fatal("invalid filter should fail")
	}
	if !d.SetBoardFilter(FilterAll) {
		t.Fatal("reset filter failed")
	}

	// #12 详情字段与两处视角时间线。
	t12 := d.Task("12")
	if t12 == nil || t12.ID != "#12" {
		t.Fatalf("Task normalization failed: %+v", t12)
	}
	if t12.Title != "侧栏与看板去杂乱" || t12.Status != TaskDoing || t12.Round != 2 {
		t.Fatalf("unexpected #12: %+v", t12)
	}
	if t12.Owner != "RoamBlocks 工程 Bot" || t12.Requester != "Mio" || t12.SessionLabel != "统筹 · 侧栏重构" || t12.RelatedLabel != "统筹 / 开发 · 侧栏重构" {
		t.Fatalf("unexpected #12 links: %+v", t12)
	}
	if t12.Worktree != "wt/sidebar-cleanup" || t12.ReviewLine != "独立审查 #14 已通过" || !t12.ReviewOK {
		t.Fatalf("unexpected #12 delivery: %+v", t12)
	}
	if len(t12.Criteria) != 4 {
		t.Fatalf("criteria = %d", len(t12.Criteria))
	}
	done := 0
	for _, c := range t12.Criteria {
		if c.Done {
			done++
		}
	}
	if done != 3 {
		t.Fatalf("criteria done = %d, want 3", done)
	}
	if t12.Standard != "左侧与右侧统一为无框文档流，禁止嵌套卡片与彩色药丸。会话历史使用固定底边分页条，长输出与说明用渐隐折叠，不裁切任何费用或警告。1440 与 390 视口下无横向溢出。" {
		t.Fatalf("unexpected standard: %q", t12.Standard)
	}
	if len(t12.Checks) != 3 || t12.Checks[0].Name != "typecheck" || t12.Checks[0].Result != "通过 · 2.1s" || t12.Checks[2].Result != "MUST 0" || !t12.ChecksOK {
		t.Fatalf("unexpected checks: %+v", t12.Checks)
	}
	if len(t12.Files) != 3 || t12.Files[0].Path != "ui/tone/sidebar.css" || t12.Files[0].Add != 18 || t12.Files[0].Del != 9 {
		t.Fatalf("unexpected files: %+v", t12.Files)
	}

	activity := d.TaskEvents("#12", EventViewActivity)
	if len(activity) != 8 {
		t.Fatalf("activity events = %d, want 8", len(activity))
	}
	if activity[0].Time != "18:40" || activity[0].Text != "创建任务并同步给工程 Bot" {
		t.Fatalf("activity[0] = %+v", activity[0])
	}
	if activity[1].Time != "19:04" || activity[1].Text != "移除 11 处嵌套边框，UI 检查通过" {
		t.Fatalf("activity[1] = %+v", activity[1])
	}
	if activity[7].Time != "19:28" {
		t.Fatalf("activity[7] = %+v", activity[7])
	}
	rounds := d.TaskEvents("#12", EventViewRound)
	if len(rounds) != 7 {
		t.Fatalf("round events = %d, want 7", len(rounds))
	}
	if rounds[0].Time != "19:31" || rounds[0].Author != "RoamBlocks 工程 Bot" ||
		rounds[1].Time != "19:18" || rounds[1].Author != "Mio" ||
		rounds[2].Time != "18:56" || rounds[2].Author != "RoamBlocks 工程 Bot" {
		t.Fatalf("unexpected round head: %+v / %+v / %+v", rounds[0], rounds[1], rounds[2])
	}
	if rounds[6].Time != "18:40" || rounds[6].View != EventViewBoth {
		t.Fatalf("unexpected round tail: %+v", rounds[6])
	}
	if d.TaskEvents("#999", EventViewRound) != nil {
		t.Fatal("unknown task events should be nil")
	}

	// 验收项切换与备注会写入两处视角。
	if !d.SetCriterion("#12", 3, true) || !t12.Criteria[3].Done {
		t.Fatal("SetCriterion failed")
	}
	if d.SetCriterion("#12", 9, true) || d.SetCriterion("#999", 0, true) {
		t.Fatal("invalid criterion should fail")
	}
	if !d.ToggleCriterion("#12", 3) || t12.Criteria[3].Done {
		t.Fatal("ToggleCriterion failed")
	}
	if !d.AddTaskNote("#12", "补充 390×844 截图") {
		t.Fatal("AddTaskNote failed")
	}
	if d.AddTaskNote("#12", "   ") || d.AddTaskNote("#999", "x") {
		t.Fatal("invalid AddTaskNote should fail")
	}
	rounds = d.TaskEvents("#12", EventViewRound)
	activity = d.TaskEvents("#12", EventViewActivity)
	if len(rounds) != 8 || len(activity) != 9 {
		t.Fatalf("events after note: round=%d activity=%d, want 8/9", len(rounds), len(activity))
	}
	if rounds[0].Text != "补充 390×844 截图" || rounds[0].Author != "站长" || rounds[0].Time != "刚刚" {
		t.Fatalf("new note should be first in round view: %+v", rounds[0])
	}
	if activity[len(activity)-1].Text != "补充 390×844 截图" {
		t.Fatalf("new note should be last in activity view: %+v", activity[len(activity)-1])
	}

	// 退回修改：进行中、轮次+1、追加事件；运行中计数不变。
	if !d.ReturnTask("#12", "缺少窄屏证据") {
		t.Fatal("ReturnTask failed")
	}
	if t12.Status != TaskDoing || t12.Round != 3 {
		t.Fatalf("after return: status=%q round=%d", t12.Status, t12.Round)
	}
	rounds = d.TaskEvents("#12", EventViewRound)
	if rounds[0].Text != "退回修改：缺少窄屏证据" || rounds[0].Author != "站长" {
		t.Fatalf("return event = %+v", rounds[0])
	}
	if d.RunningCount(ContactBotID) != 2 {
		t.Fatalf("running count after return = %d, want 2", d.RunningCount(ContactBotID))
	}
	if d.ReturnTask("#999", "x") {
		t.Fatal("ReturnTask unknown should fail")
	}

	// 验收结案：已完成、全部验收项勾选、运行中计数下降到 1，看板同步更新。
	if !d.AcceptTask("#12", "核对通过") {
		t.Fatal("AcceptTask failed")
	}
	if t12.Status != TaskDone || t12.Round != 3 {
		t.Fatalf("after accept: status=%q round=%d", t12.Status, t12.Round)
	}
	for i, c := range t12.Criteria {
		if !c.Done {
			t.Fatalf("criterion %d not done after accept", i)
		}
	}
	if d.RunningCount(ContactBotID) != 1 {
		t.Fatalf("running count after accept = %d, want 1", d.RunningCount(ContactBotID))
	}
	rounds = d.TaskEvents("#12", EventViewRound)
	if rounds[0].Text != "验收结案：核对通过" {
		t.Fatalf("accept event = %+v", rounds[0])
	}
	v = d.BoardView()
	if v.Total != 21 || len(v.Groups) != 3 || len(v.Groups[0].Tasks) != 2 || len(v.Groups[2].Tasks) != 6 {
		t.Fatalf("board after accept = %+v", v)
	}
	if d.AcceptTask("#999", "") {
		t.Fatal("AcceptTask unknown should fail")
	}

	// 新建任务：追加 #22，默认排队，负责人 Mio；开始执行前不计入运行中。
	created := d.CreateTask("整理演示数据")
	if created == nil || created.ID != "#22" || created.Title != "整理演示数据" || created.Status != TaskQueued || created.Owner != "Mio" || created.Round != 1 {
		t.Fatalf("unexpected created task: %+v", created)
	}
	if d.CreateTask("   ") != nil {
		t.Fatal("empty title should return nil")
	}
	if len(d.Tasks) != 22 || d.BoardView().AllTotal != 22 || d.BoardView().Total != 22 || d.BoardView().To != 10 {
		t.Fatalf("board after create: %+v", d.BoardView())
	}
	if d.RunningCount(ContactMioID) != 1 {
		t.Fatalf("mio running count after create = %d, want 1（排队中不算运行中）", d.RunningCount(ContactMioID))
	}
	found := false
	for _, task := range d.BoardView().Groups[0].Tasks {
		if task.ID == "#22" {
			found = true
		}
	}
	if !found {
		t.Fatalf("created task not on board page 1: %+v", d.BoardView().Groups[0].Tasks)
	}
	if events := d.TaskEvents("#22", EventViewRound); len(events) != 1 || !strings.HasPrefix(events[0].Text, "创建任务：") {
		t.Fatalf("created task timeline = %+v", events)
	}
}

func TestHistoryPaginationSearchScopeAndUndoArchive(t *testing.T) {
	d := newDemo()
	v := d.HistoryView()
	if v.Scope != HistoryScopeCurrentBot || v.Query != "" || v.Page != 1 || v.PageSize != 25 {
		t.Fatalf("unexpected history meta: %+v", v)
	}
	if v.Total != 128 || v.Pages != 6 || v.From != 1 || v.To != 25 || len(v.Items) != 25 {
		t.Fatalf("unexpected history page 1: %+v", v)
	}
	wantFirst := []HistoryEntry{
		{ID: "h-001", SessionID: SessionCoord, ContactID: ContactBotID, Title: "统筹 · 侧栏重构", Desc: "去除嵌套边框，接入分页历史条", Time: "刚刚"},
		{ID: "h-002", SessionID: SessionReview, ContactID: ContactBotID, Title: "独立审查 · #14 导航焦点", Desc: "键盘可达性与对比度复核", Time: "8m"},
		{ID: "h-003", SessionID: SessionBotMain, ContactID: ContactBotID, Title: "日常协作", Desc: "确认内置浏览器与终端位置", Time: "18:40"},
		{ID: "h-004", ContactID: ContactBotID, Title: "统筹 · 输入框工具栏", Desc: "统一模型、思考档位与上下文环", Time: "昨天"},
		{ID: "h-005", ContactID: ContactBotID, Title: "独立审查 · 深色对比度", Desc: "正文字号 >=12px 与弱文校准", Time: "昨天"},
		{ID: "h-006", ContactID: ContactBotID, Title: "统筹 · 定时计划迁移", Desc: "接入 Cron 摘要与失败重试", Time: "2 天前"},
		{ID: "h-007", ContactID: ContactBotID, Title: "记忆检索", Desc: "清理旧偏好并合并重复词条", Time: "3 天前"},
		{ID: "h-008", ContactID: ContactBotID, Title: "统筹 · 桥接协议", Desc: "WebSocket 断线重连与去重", Time: "5 天前"},
	}
	for i, want := range wantFirst {
		if v.Items[i] != want {
			t.Fatalf("history[%d] = %+v, want %+v", i, v.Items[i], want)
		}
	}
	// 128 条当前 Bot 中不含 Mio 记录。
	for _, e := range d.History {
		if e.ID == "h-001" && e.ContactID != ContactBotID {
			t.Fatalf("unexpected contact for h-001: %+v", e)
		}
	}
	mioCount := 0
	for _, e := range d.History {
		if e.ContactID == ContactMioID {
			mioCount++
		}
	}
	if mioCount != 16 {
		t.Fatalf("mio history count = %d, want 16", mioCount)
	}

	// 翻页。
	if !d.SetHistoryPage(2) {
		t.Fatal("SetHistoryPage(2) failed")
	}
	v = d.HistoryView()
	if v.Page != 2 || v.From != 26 || v.To != 50 || len(v.Items) != 25 || v.Items[0].ID == "h-001" {
		t.Fatalf("unexpected history page 2: %+v", v)
	}
	if !d.SetHistoryPage(6) {
		t.Fatal("SetHistoryPage(6) failed")
	}
	v = d.HistoryView()
	if v.Page != 6 || v.From != 126 || v.To != 128 || len(v.Items) != 3 {
		t.Fatalf("unexpected history page 6: %+v", v)
	}
	if d.SetHistoryPage(0) || d.SetHistoryPage(7) {
		t.Fatal("out of range history page should fail")
	}

	// 范围：全部 144 条（128 Bot + 16 Mio），当前 Bot 保持 128。
	if !d.SetHistoryScope(HistoryScopeAll) {
		t.Fatal("SetHistoryScope(all) failed")
	}
	v = d.HistoryView()
	if v.Scope != HistoryScopeAll || v.Total != 144 || v.Pages != 6 || v.Page != 1 || v.From != 1 || v.To != 25 {
		t.Fatalf("unexpected history all: %+v", v)
	}
	if !d.SetHistoryScope(HistoryScopeCurrentBot) {
		t.Fatal("SetHistoryScope(current) failed")
	}
	v = d.HistoryView()
	if v.Total != 128 {
		t.Fatalf("current bot total = %d, want 128", v.Total)
	}
	if d.SetHistoryScope("无效") {
		t.Fatal("invalid scope should fail")
	}

	// 搜索筛选：大小写不敏感，过滤标题与摘要，重置到第 1 页。
	if !d.SetHistoryQuery("侧栏") {
		t.Fatal("SetHistoryQuery failed")
	}
	v = d.HistoryView()
	if v.Page != 1 || v.Total == 0 || v.Total >= 128 || v.To != v.Total || len(v.Items) != v.Total {
		t.Fatalf("unexpected filtered history: %+v", v)
	}
	for _, e := range v.Items {
		if !strings.Contains(e.Title, "侧栏") && !strings.Contains(e.Desc, "侧栏") {
			t.Fatalf("item does not match query: %+v", e)
		}
	}
	if !d.SetHistoryQuery("DEPLOY-PROD") {
		t.Fatal("SetHistoryQuery('DEPLOY-PROD') failed")
	}
	v = d.HistoryView()
	if v.Total != 0 || v.Pages != 1 || v.From != 0 || v.To != 0 || len(v.Items) != 0 || v.Query != "DEPLOY-PROD" {
		t.Fatalf("unexpected empty search result: %+v", v)
	}
	if !d.SetHistoryQuery("") || d.HistoryView().Total != 128 {
		t.Fatalf("clearing query did not restore 128: %+v", d.HistoryView())
	}

	// 归档撤回提示：初始有 3 条，撤回后恢复并消失，再撤回返回 false。
	v = d.HistoryView()
	if v.Undo == nil || v.Undo.Text != "已归档 3 条旧会话" || v.Undo.UndoLabel != "撤回" || v.Undo.Count != 3 {
		t.Fatalf("unexpected undo toast: %+v", v.Undo)
	}
	if !d.UndoArchive() {
		t.Fatal("UndoArchive failed")
	}
	v = d.HistoryView()
	if v.Undo != nil || v.Total != 131 {
		t.Fatalf("after undo: undo=%+v total=%d", v.Undo, v.Total)
	}
	if d.UndoArchive() {
		t.Fatal("second UndoArchive should return false")
	}
	if d.OpenHistoryEntry("h-002") == false || d.SessionID != SessionReview {
		t.Fatalf("OpenHistoryEntry(h-002) failed: session=%q", d.SessionID)
	}
	if d.OpenHistoryEntry("h-004") {
		t.Fatal("history entry without session should not open")
	}
	if d.OpenHistoryEntry("missing") {
		t.Fatal("missing history entry should not open")
	}
}

func TestApprovalSharedAcrossReviewCardAndQueue(t *testing.T) {
	d := newDemo()
	if d.PendingApprovalCount() != 2 {
		t.Fatalf("pending approvals = %d, want 2", d.PendingApprovalCount())
	}
	pending := d.PendingApprovals()
	if len(pending) != 2 || pending[0].ID != "hot-update-14" || pending[1].ID != "dependency-xterm" {
		t.Fatalf("unexpected pending approvals: %+v", pending)
	}
	hot := d.Approval("hot-update-14")
	if hot == nil {
		t.Fatal("missing hot-update approval")
	}
	if hot.Kind != "hot-update" || hot.TaskID != "#14" || hot.Title != "正式环境热更新" || hot.ChatTitle != "热更新到正式环境" || hot.Time != "19:31" {
		t.Fatalf("unexpected hot approval identity: %+v", hot)
	}
	if hot.Command != "pi-roam --dir .local/pi-roam apply" || hot.RollbackNote != "模拟成功后才保留当前版本快照，失败保持当前版本不变" || hot.Scope != "当前工作台窗口 UI 插件，不重启会话进程" || hot.Hint != "本地演示：批准只进入模拟执行，不执行真实命令，不改动正式环境" {
		t.Fatalf("unexpected hot approval card copy: %+v", hot)
	}
	if hot.Summary != "RoamBlocks 工程 Bot 请求应用当前窗口 UI 插件，自动保留 v0.3.16 快照。" || hot.ReviewLine != "独立审查已通过" || !hot.ReviewOK {
		t.Fatalf("unexpected hot approval queue copy: %+v", hot)
	}
	if hot.ApproveLabel != "批准并热更新" || hot.QueueApproveLabel != "批准" || hot.RejectLabel != "拒绝" || hot.Status != ApprovalPending {
		t.Fatalf("unexpected hot approval actions: %+v", hot)
	}
	dep := d.Approval("dependency-xterm")
	if dep == nil || dep.Kind != "dependency" || dep.TaskID != "" || dep.Title != "新增独立终端依赖包" || dep.Time != "18:45" || dep.Summary != "开发 · 终端接入需在前端子目录新增 xterm 渲染依赖，仅限本机运行。" || dep.Detail == "" || dep.ApproveLabel != "批准" {
		t.Fatalf("unexpected dependency approval: %+v", dep)
	}
	if d.Approval("missing") != nil {
		t.Fatal("missing approval should be nil")
	}

	// 03 会话消息里的审批块与 14 队列是同一记录。
	review := d.Session(SessionReview)
	foundRef := false
	for _, b := range review.Messages[len(review.Messages)-1].Blocks {
		if b.Kind == BlockApproval && b.ApprovalID == hot.ID {
			foundRef = true
		}
	}
	if !foundRef {
		t.Fatal("review message does not reference hot-update approval")
	}

	// 批准：状态同步，队列剩 1 项，关联的 #14 任务追加站长事件。
	if d.ResolveApproval("hot-update-14", true) == false {
		t.Fatal("ResolveApproval failed")
	}
	if hot.Status != ApprovalApproved || d.PendingApprovalCount() != 1 {
		t.Fatalf("after approve: status=%q pending=%d", hot.Status, d.PendingApprovalCount())
	}
	if d.PendingApprovals()[0].ID != "dependency-xterm" {
		t.Fatalf("unexpected remaining pending: %+v", d.PendingApprovals())
	}
	t14 := d.Task("#14")
	events := d.TaskEvents("#14", EventViewRound)
	if t14 == nil || len(t14.Timeline) != 1 || len(events) != 1 {
		t.Fatalf("task #14 timeline after approval: %+v", t14)
	}
	if events[0].Author != "站长" || events[0].Text != "批准 正式环境热更新" || events[0].Time != "刚刚" {
		t.Fatalf("unexpected approval task event: %+v", events[0])
	}
	if d.ResolveApproval("hot-update-14", false) {
		t.Fatal("resolved approval should not change again")
	}
	if hot.Status != ApprovalApproved {
		t.Fatalf("status changed on second resolve: %q", hot.Status)
	}
	if n := len(d.TaskEvents("#14", EventViewActivity)); n != 1 {
		t.Fatalf("approval event should also appear in activity view: %d", n)
	}

	// 拒绝第二条：队列清空。
	if !d.ResolveApproval("dependency-xterm", false) {
		t.Fatal("reject dependency failed")
	}
	if dep.Status != ApprovalRejected || d.PendingApprovalCount() != 0 || len(d.PendingApprovals()) != 0 {
		t.Fatalf("after reject: status=%q pending=%d", dep.Status, d.PendingApprovalCount())
	}
	if d.ResolveApproval("missing", true) {
		t.Fatal("unknown approval should fail")
	}
}

func TestUpdateRollbackUpgradeAndDraftRetention(t *testing.T) {
	d := newDemo()
	title, sub := d.UpdateHeadline()
	if title != "v0.3.17 可用" || sub != "当前运行 v0.3.16 · 仅站长点击后安装" {
		t.Fatalf("unexpected headline: %q / %q", title, sub)
	}
	if d.Update.CurrentVersion != "v0.3.16" || d.Update.AvailableVersion != "v0.3.17" {
		t.Fatalf("unexpected versions: %+v", d.Update)
	}
	if len(d.Update.Changelog) != 3 || d.Update.Changelog[0].Text != "修复独立 PTY 终端在 1440px 下缩放折行问题" || d.Update.Changelog[0].Ref != "#16" ||
		d.Update.Changelog[1].Ref != "#15" || d.Update.Changelog[2].Ref != "#10" {
		t.Fatalf("unexpected changelog: %+v", d.Update.Changelog)
	}
	if len(d.Update.Snapshots) != 3 {
		t.Fatalf("snapshots = %d, want 3", len(d.Update.Snapshots))
	}
	if s := d.Snapshot("v0.3.16"); s == nil || s.State != SnapshotCurrent || s.Meta != "今天 14:12 · 92 个已验证文件" {
		t.Fatalf("unexpected v0.3.16 snapshot: %+v", s)
	}
	if s := d.Snapshot("v0.3.15"); s == nil || s.State != SnapshotRollback || s.Meta != "昨天 21:05 · 上一稳定版快照" {
		t.Fatalf("unexpected v0.3.15 snapshot: %+v", s)
	}
	if s := d.Snapshot("v0.3.14"); s == nil || s.State != SnapshotArchived || s.Meta != "3 天前 · 已归档快照" {
		t.Fatalf("unexpected v0.3.14 snapshot: %+v", s)
	}
	if !d.CanRollback("v0.3.15") || d.CanRollback("v0.3.14") || d.CanRollback("v0.3.16") || d.CanRollback("v9") {
		t.Fatal("CanRollback flags wrong")
	}
	if d.Rollback("v0.3.14") {
		t.Fatal("archived snapshot should not roll back")
	}

	// 回退保留全部会话、消息与草稿。
	if !d.SetDraft(SessionCoord, "统筹草稿") || !d.SetDraft(SessionBotMain, "离线草稿") || !d.SetDraft(SessionReview, "审查草稿") {
		t.Fatal("set drafts failed")
	}
	if !d.Rollback("v0.3.15") {
		t.Fatal("Rollback(v0.3.15) failed")
	}
	if d.Update.CurrentVersion != "v0.3.15" || d.Snapshot("v0.3.15").State != SnapshotCurrent || d.Snapshot("v0.3.16").State != SnapshotRollback {
		t.Fatalf("unexpected state after rollback: %+v", d.Update.Snapshots)
	}
	if d.Draft(SessionCoord) != "统筹草稿" || d.Draft(SessionBotMain) != "离线草稿" || d.Draft(SessionReview) != "审查草稿" {
		t.Fatal("rollback cleared drafts")
	}
	if len(d.Session(SessionBotMain).Messages) != 8 {
		t.Fatal("rollback changed shared bot-main messages")
	}
	if d.Rollback("v0.3.15") {
		t.Fatal("rolling back to current snapshot should fail")
	}

	// 升级：v0.3.17 生效，旧当前快照变可回退，标题更新。
	if !d.Upgrade() {
		t.Fatal("Upgrade failed")
	}
	if d.Update.CurrentVersion != "v0.3.17" || d.Update.AvailableVersion != "" {
		t.Fatalf("unexpected versions after upgrade: %+v", d.Update)
	}
	if s := d.Snapshot("v0.3.17"); s == nil || s.State != SnapshotCurrent {
		t.Fatalf("missing current v0.3.17 snapshot: %+v", s)
	}
	if s := d.Snapshot("v0.3.16"); s == nil || s.State != SnapshotRollback {
		t.Fatalf("v0.3.16 should stay rollback: %+v", s)
	}
	if s := d.Snapshot("v0.3.15"); s == nil || s.State != SnapshotRollback {
		t.Fatalf("v0.3.15 should become rollback after upgrade: %+v", s)
	}
	title, sub = d.UpdateHeadline()
	if title != "v0.3.17 已是最新" || sub != "当前运行 v0.3.17 · 已在本机演示生效" {
		t.Fatalf("unexpected headline after upgrade: %q / %q", title, sub)
	}
	if d.Upgrade() {
		t.Fatal("second Upgrade should fail")
	}
	if d.Draft(SessionCoord) != "统筹草稿" || d.Draft(SessionBotMain) != "离线草稿" {
		t.Fatal("upgrade cleared drafts")
	}
	if !d.CanRollback("v0.3.15") || !d.CanRollback("v0.3.16") || d.CanRollback("v0.3.17") {
		t.Fatal("CanRollback after upgrade wrong")
	}
	if !d.Rollback("v0.3.16") {
		t.Fatal("Rollback(v0.3.16) after upgrade failed")
	}
	if d.Update.CurrentVersion != "v0.3.16" || d.Snapshot("v0.3.16").State != SnapshotCurrent || d.Snapshot("v0.3.17").State != SnapshotRollback {
		t.Fatalf("unexpected rollback after upgrade: %+v", d.Update.Snapshots)
	}
}

func TestNavigationSelectionAndRevisionObserver(t *testing.T) {
	d := newDemo()
	if d.ActiveTask() != nil {
		t.Fatal("ActiveTask should be nil on board list")
	}
	if !d.OpenTask("#12") {
		t.Fatal("OpenTask(#12) failed")
	}
	if d.Nav != NavBoard || d.TaskID != "#12" || d.ActiveTask() == nil || d.ActiveTask().ID != "#12" {
		t.Fatalf("unexpected task route: nav=%q task=%q", d.Nav, d.TaskID)
	}
	if !d.OpenTask("12") || d.TaskID != "#12" {
		t.Fatalf("OpenTask should normalize id: task=%q", d.TaskID)
	}
	if d.OpenTask("#999") {
		t.Fatal("OpenTask unknown should fail")
	}
	if !d.OpenTask("") || d.Nav != NavBoard || d.TaskID != "" {
		t.Fatalf("OpenTask('') should show board: nav=%q task=%q", d.Nav, d.TaskID)
	}
	d.OpenTask("#12")
	d.BackToBoard()
	if d.Nav != NavBoard || d.TaskID != "" {
		t.Fatalf("BackToBoard wrong: nav=%q task=%q", d.Nav, d.TaskID)
	}
	if !d.SelectNav(NavUpdate) || d.Nav != NavUpdate || !d.OpenTask("#12") || d.Nav != NavBoard {
		t.Fatal("SelectNav/OpenTask failed")
	}
	if d.SelectNav("invalid") {
		t.Fatal("invalid nav should fail")
	}

	if !d.OpenContact(ContactBotID) {
		t.Fatal("OpenContact(bot) failed")
	}
	if d.Nav != NavChat || d.SessionID != SessionBotMain || d.TaskID != "" {
		t.Fatalf("OpenContact route wrong: %+v", d)
	}
	if !d.SelectPane(PaneTerminal) || d.ActiveSession().PaneTab != PaneTerminal {
		t.Fatal("SelectPane(terminal) failed")
	}
	if !d.OpenContact(ContactMioID) || d.SessionID != SessionMioMain || d.ActiveSession().PaneTab != PaneBoard {
		t.Fatalf("OpenContact(mio) failed: %+v", d.ActiveSession())
	}
	if d.OpenSession("missing") || d.SelectPane("invalid") || d.OpenContact("missing") {
		t.Fatal("invalid session/pane/contact should fail")
	}
	// 切回 bot-main 时保留 terminal 页签与草稿。
	d.OpenSession(SessionBotMain)
	if d.ActiveSession().PaneTab != PaneTerminal {
		t.Fatalf("bot-main pane tab lost: %q", d.ActiveSession().PaneTab)
	}

	// 修订号与观察者：每次写操作递增一次，相同值不重复递增。
	d2 := newDemo()
	var observed []uint64
	d2.SetObserver(func(rev uint64) { observed = append(observed, rev) })
	if d2.Revision() != 0 {
		t.Fatalf("initial revision = %d", d2.Revision())
	}
	d2.SetDraft(SessionCoord, "a")
	d2.SetDraft(SessionCoord, "a")
	d2.SetDraft(SessionCoord, "b")
	d2.Touch()
	if d2.Revision() != 3 || len(observed) != 3 || observed[0] != 1 || observed[1] != 2 || observed[2] != 3 {
		t.Fatalf("revision/observer wrong: rev=%d observed=%v", d2.Revision(), observed)
	}
	// 只读操作不递增版本。
	rev := d2.Revision()
	d2.HistoryView()
	d2.BoardView()
	d2.TaskEvents("#12", EventViewRound)
	d2.UpdateHeadline()
	d2.PendingApprovals()
	if d2.Revision() != rev {
		t.Fatalf("read helpers bumped revision: %d -> %d", rev, d2.Revision())
	}
}
