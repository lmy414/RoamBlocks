package main

import (
	"slices"
	"strings"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestLiveTaskEvidenceDisclosure(t *testing.T) {
	for _, size := range []struct {
		name string
		w, h float32
	}{{"wide", 1440, 900}, {"narrow", 390, 480}} {
		t.Run(size.name, func(t *testing.T) {
			a := NewApp()
			task := liveTask{ID: "task-a", ProjectID: "project-a"}
			active := ui.NewSignal(task.ID)
			project := ui.NewSignal(task.ProjectID)
			ev1 := "原生请求 00000000-0000-4000-8000-000000000001，助手条目 12、16，提交 " + strings.Repeat("a", 40)
			ev2 := "首次执行核验原文（保留标点）\n第二行"
			text := "审查理由：\n保留原文里的“原生请求”与 SHA 样例 " + strings.Repeat("b", 40)
			first := liveTaskStep{ID: "step-1", Round: 1, State: "rework", Text: "初审：补测返回看板。", Evidence: &ev2}
			second := liveTaskStep{ID: "step-2", Round: 2, State: "acceptance", Text: text, Evidence: &ev1}
			// Rebuild the list like a task.steps refresh, with the same ledger IDs.
			refresh := ui.NewSignal(0)
			tt := ui.NewTester(func() {
				ui.ScrollView().Style(s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Padding(16))).Children(func() {
					ui.Dynamic(func() {
						_ = refresh.Get()
						task.ID, task.ProjectID = active.Get(), project.Get()
						liveTaskTimeline(a, palette(false), task, []liveTaskStep{first, second})
					})
				})
			}, size.w, size.h)
			defer tt.Close()
			name1, name2 := "证据：第 1 轮 · 步骤 1", "证据：第 2 轮 · 步骤 2"
			assertDisclosure := func(name string, expanded bool) ui.AccessInfo {
				t.Helper()
				node, ok := tt.AccessNamed(name)
				if !ok || node.Role != ui.RoleDisclosure || node.Expanded != expanded || !node.Focusable {
					t.Fatalf("折叠控件 %q 的无障碍状态不符：%+v", name, node)
				}
				return node
			}
			assertEvidence := func(raw string, visible bool) {
				t.Helper()
				accessible := slices.ContainsFunc(tt.AccessAll(), func(info ui.AccessInfo) bool {
					return info.Name == raw || info.Value == raw
				})
				if tt.HasExactText(raw) != visible || accessible != visible {
					t.Fatalf("证据应按原文%s：%q（access=%v，texts=%q）", map[bool]string{true: "显示", false: "隐藏"}[visible], raw, accessible, tt.Texts())
				}
			}
			assertDisclosure(name1, false)
			assertDisclosure(name2, false)
			assertEvidence(ev1, false)
			assertEvidence(ev2, false)
			if !tt.HasExactText(text) || !tt.HasText("待站长验收") || !tt.HasExactText(first.Text) {
				t.Fatal("默认视图应保留进度和完整审查正文，不得重写正文里的相同字样或提交号")
			}
			if err := tt.Focus(name2); err != nil {
				t.Fatal(err)
			}
			tt.Key(0, ui.KeyEnter)
			tt.Frame()
			if node := assertDisclosure(name2, true); !node.Focused || !slices.Equal(node.Controls, []string{name2 + "原文"}) {
				t.Fatalf("展开后焦点或证据区域关联丢失：%+v", node)
			}
			assertDisclosure(name1, false)
			assertEvidence(ev1, true)
			assertEvidence(ev2, false)
			if node, ok := tt.AccessNamed(ev1); !ok || node.UnclippedBounds.W > size.w-20 {
				t.Fatalf("长证据超出窗口：%+v", node)
			}
			refresh.Set(1)
			tt.Frame()
			assertDisclosure(name2, true)
			// Neither the same step ID in another task nor the same task ID
			// in another project inherits an expanded disclosure.
			active.Set("task-b")
			tt.Frame()
			assertDisclosure(name2, false)
			assertEvidence(ev1, false)
			active.Set("task-a")
			project.Set("project-b")
			tt.Frame()
			assertDisclosure(name2, false)
			project.Set("project-a")
			tt.Frame()
			assertDisclosure(name2, true)
			if err := tt.Click(name2); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			assertDisclosure(name2, false)
			assertEvidence(ev1, false)
			if err := tt.Click(name1); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			assertDisclosure(name1, true)
			assertEvidence(ev2, true)
			assertEvidence(ev1, false)
		})
	}
}
