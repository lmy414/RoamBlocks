package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/internal/wait"
	"github.com/egoist/mygo/ui"
)

// Exercise the same input, stream and virtual list together at Mio desktop widths.
func TestMioWindowsChat(t *testing.T) {
	app := newChat()
	app.stream = true
	tt := ui.NewTester(app.view, 1280, 800)
	defer tt.Close()
	if active, disabled := tt.TextInputActive(); !active || disabled {
		t.Fatal("the composer should accept input methods on launch")
	}

	// With a non-empty draft, an Enter that escapes the IME would send it.
	tt.Type("草稿")
	tt.Compose("ni", 2)
	tt.Key(0, ui.KeyEnter)
	if len(app.messages.Peek()) != 0 || app.input.Peek() != "草稿" {
		t.Fatal("Enter during composition changed or sent the draft")
	}
	tt.Type("你好")
	tt.Resize(956, 720)
	tt.Frame()
	if got := app.input.Peek(); got != "草稿你好" {
		t.Fatalf("draft after resize: %q", got)
	}
	if err := tt.Click("Send"); err != nil {
		t.Fatal(err)
	}
	if len(app.messages.Peek()) != 2 || app.input.Peek() != "" {
		t.Fatal("expected one message, one reply and an empty composer")
	}
	reply := app.messages.Peek()[1]
	wait.Until(t, "the first streamed token", func() bool {
		tt.Frame()
		return reply.text.Peek() != ""
	})
	if err := tt.Click("Stop"); err != nil {
		t.Fatal(err)
	}
	stopped := reply.text.Peek()
	if !reply.done.Peek() || stopped == replies[0] {
		t.Fatal("Stop should finish a partial reply")
	}

	// Populate the remaining turns synchronously so the test does not depend
	// on the random pace of the example's token generator.
	app.stream = false
	for range 100 {
		app.input.Set("核对长对话滚动")
		app.send()
		tt.Frame()
	}
	for _, width := range []float32{1280, 1196, 956, 900, 1440} {
		tt.Resize(width, 800)
		tt.Advance(80 * time.Millisecond)
		first, end := app.list.Visible()
		if first < 1 || end <= first || end != 202 {
			t.Errorf("width %.0f: visible [%d,%d), want the last of 202 messages", width, first, end)
		}
	}
	if reply.text.Peek() != stopped {
		t.Error("a late token changed the stopped reply")
	}
}
