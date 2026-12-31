package main

// #144 场景化模拟回复、长会话用量与压缩提示的自测。

import (
	"strings"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// TestChatSceneReplyByContactTaskAndTool 核对回复随联系人、角色、任务与
// 工具上下文变化，并包含本地模拟 Markdown（引用、表格、代码、附件）。
func TestChatSceneReplyByContactTaskAndTool(t *testing.T) {
	d := newDemo()

	mio := chatSceneReply(d, SessionMioMain, "帮我汇总当前状态", nil, 1)
	for _, want := range []string{"本地模拟回复（Mio）", "已收到你的本地消息", "> 任务 #12「侧栏与看板去杂乱」", "工具「看板」", "| 上下文 | 本地模拟值 |", "联系人 | Mio", "| 任务 | #12", "不会连接真实模型"} {
		if !strings.Contains(mio, want) {
			t.Errorf("Mio 回复缺少 %q：\n%s", want, mio)
		}
	}
	if strings.Contains(mio, "```") {
		t.Errorf("未要求代码时不应出现代码块：\n%s", mio)
	}

	coord := chatSceneReply(d, SessionCoord, "继续补充统筹要求", nil, 2)
	for _, want := range []string{"统筹 · RoamBlocks 工程 Bot", "工具「历史」", "| 角色 | 统筹 |", "统筹只整理本地模拟任务账本"} {
		if !strings.Contains(coord, want) {
			t.Errorf("统筹回复缺少 %q：\n%s", want, coord)
		}
	}

	dev := chatSceneReply(d, SessionDev, "把 diff 放右侧", nil, 1)
	for _, want := range []string{"开发 · RoamBlocks 工程 Bot", "工具「文件」", "```diff", "不写入真实工作树"} {
		if !strings.Contains(dev, want) {
			t.Errorf("开发回复缺少 %q：\n%s", want, dev)
		}
	}

	review := chatSceneReply(d, SessionReview, "复核当前证据", nil, 1)
	for _, want := range []string{"独立审查 · RoamBlocks 工程 Bot", "> 任务 #14", "| 角色 | 独立审查 |", "不运行真实命令"} {
		if !strings.Contains(review, want) {
			t.Errorf("审查回复缺少 %q：\n%s", want, review)
		}
	}

	// 附件既可由调用方传入，也可从最近一条站长消息的合成附件解析。
	d.AppendMessage(SessionBotMain, &Message{
		Origin: OriginUser, FromUser: true, Author: "站长",
		Blocks: []Block{prose("看看这两份本地文件\n附件：guard.log、sidebar.diff")},
	})
	bot := chatSceneReply(d, SessionBotMain, "看看附件", nil, 3)
	for _, want := range []string{"RoamBlocks 工程 Bot", "工具「浏览器」", "> 合成附件：guard.log、sidebar.diff", "第 3 条本地模拟回复", "项目 Bot 只回应本地模拟上下文"} {
		if !strings.Contains(bot, want) {
			t.Errorf("工程 Bot 回复缺少 %q：\n%s", want, bot)
		}
	}

	// 工具上下文来自最近工具步骤。
	if !strings.Contains(bot, "最近步骤") {
		t.Errorf("回复未包含最近工具步骤：\n%s", bot)
	}

	// 长输出请求生成 14 行明细，可由共享消息折叠验证。
	long := chatSceneReply(d, SessionMioMain, "请给出长输出明细", nil, 1)
	if !strings.Contains(long, "30. 第 30 行") {
		t.Errorf("长输出回复不完整：\n%s", long)
	}
	shown, remaining := chatFoldText(long, chatLongOutputMaxLines)
	if remaining <= 0 || !strings.Contains(shown, "本地模拟长输出明细") {
		t.Errorf("长输出折叠 = remaining %d shown %q", remaining, shown)
	}
}

// TestChatUsageAndCompactionHint 核对长会话用量随本地消息增长、接近上限
// 提示、超过阈值后的压缩提示与界面显示。
func TestChatUsageAndCompactionHint(t *testing.T) {
	d := newDemo()
	base := chatUsageForSession(d, SessionMioMain, 0)
	if base.Percent != 28 || base.Compacted || base.Hint != "" {
		t.Fatalf("初始 Mio 用量 = %+v", base)
	}
	// 各页定稿基线保持：页 05/09/17 分别 31/33/34。
	for _, c := range []struct {
		page int
		want int
	}{{5, 31}, {9, 33}, {17, 34}} {
		if got := chatUsageForSession(d, SessionBotMain, c.want).Percent; got != c.want {
			t.Errorf("页面 %d 基线用量 = %d，期望 %d", c.page, got, c.want)
		}
	}

	// 短消息不改变取整后的百分比。
	d.AppendMockReply(SessionMioMain, "短回复")
	if got := chatUsageForSession(d, SessionMioMain, 0).Percent; got != 28 {
		t.Errorf("短消息后用量 = %d，期望保持 28", got)
	}

	// 接近上限：70% 基线 + 10% 本地消息 -> 80% 提示。
	d2 := newDemo()
	d2.AppendMessage(SessionMioMain, &Message{
		Origin: OriginUser, FromUser: true, Author: "站长",
		Blocks: []Block{prose(strings.Repeat("字", 20000))},
	})
	near := chatUsageForSession(d2, SessionMioMain, 70)
	if near.Compacted || near.Percent != 80 || !strings.Contains(near.Hint, "接近上限") {
		t.Errorf("接近上限用量 = %+v", near)
	}

	// 恰好达到 184k 阈值：显示定稿格式「上下文已压缩 · 184k → 48k」。
	d3 := newDemo()
	d3.AppendMessage(SessionMioMain, &Message{
		Origin: OriginMock, Author: "Mio",
		Blocks: []Block{prose(strings.Repeat("字", 128000))},
	})
	comp := chatUsageForSession(d3, SessionMioMain, 0)
	if !comp.Compacted || comp.FromTokens != 184000 || comp.ToTokens != 48000 ||
		comp.Hint != "上下文已压缩 · 184k → 48k" || comp.Percent != 24 {
		t.Fatalf("压缩阈值用量 = %+v", comp)
	}
	// 继续增长后保留压缩提示并给出更大的新数值。
	d3.AppendMockReply(SessionMioMain, strings.Repeat("字", 12000))
	more := chatUsageForSession(d3, SessionMioMain, 0)
	if !more.Compacted || more.FromTokens <= 184000 || more.ToTokens <= 48000 || more.Hint == comp.Hint {
		t.Errorf("继续增长后的用量 = %+v", more)
	}
	if !strings.Contains(more.Hint, "上下文已压缩 ·") || !strings.Contains(more.Hint, "→") {
		t.Errorf("压缩提示格式 = %q", more.Hint)
	}

	// 界面渲染压缩分隔线与提示文本。
	a := NewApp()
	a.GoTo(1)
	view := func() {
		ui.Current().SetTheme(kitTheme(false))
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Direction(s.Vertical), s.Gap(8))).Children(func() {
			chatCompactionRule(false, comp.Hint)
			chatUsageCompactionNotice(a, false, SessionMioMain, 0)
		})
	}
	tt := ui.NewTesterWith(view, 800, 300, ui.TesterOptions{})
	defer tt.Close()
	if !tt.HasExactText("上下文已压缩 · 184k → 48k") {
		t.Errorf("界面缺少压缩提示：%q", tt.Texts())
	}
}

// TestChatSceneDistinctBySession 核对不同会话生成不同场景回复，而不是同一
// 条通用文案；并把上下文表格与代码块内容一并核对。
func TestChatSceneDistinctBySession(t *testing.T) {
	d := newDemo()
	seen := map[string]string{}
	for _, id := range []string{SessionMioMain, SessionBotMain, SessionCoord, SessionDev, SessionReview} {
		reply := chatSceneReply(d, id, "查看当前状态与示例", nil, 1)
		if other, dup := seen[reply]; dup {
			t.Errorf("会话 %s 与 %s 生成了相同回复", id, other)
		}
		seen[reply] = id
		if !strings.Contains(reply, "本地模拟回复") || !strings.Contains(reply, "表格") && !strings.Contains(reply, "| 上下文 | 本地模拟值 |") {
			t.Errorf("会话 %s 回复缺少本地模拟上下文：\n%s", id, reply)
		}
	}
}

func TestChatTokenEstimateStable(t *testing.T) {
	if got := chatTokenEstimate("a b\nc"); got != 3 {
		t.Errorf("token 估算 = %d，期望 3", got)
	}
	if chatTokenK(184000) != "184k" || chatTokenK(999) != "999" {
		t.Errorf("token 格式 = %s %s", chatTokenK(184000), chatTokenK(999))
	}
}
