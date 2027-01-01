package main

import (
	"encoding/json"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode/utf16"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const liveTaskMaxFiles = 32
const liveTaskFilePageSize = 8
const liveTaskMaxFileSize = 256 * 1024

// These filters mirror the worker's projectFile rules for the picker. The
// service still checks the current grant, file identity and contents on assign.
var liveTaskFileName = regexp.MustCompile(`^[\p{L}\p{N}_@-][\p{L}\p{N}._@ -]*$`)
var liveTaskBlockedName = regexp.MustCompile(`(?i)^(node_modules|dist|build|out|coverage|secrets?|credentials?|con|nul|aux|prn|lpt[0-9]|com[0-9])(\.|$)`)
var liveTaskTextFile = regexp.MustCompile(`(?i)\.(md|txt|json|js|ts|tsx|mjs|cjs|css|go|py|rs|html)$`)

func liveTaskValidName(name string) bool {
	return liveTaskFileName.MatchString(name) && !strings.HasSuffix(name, ".") &&
		!strings.HasSuffix(name, " ") && !liveTaskBlockedName.MatchString(name)
}

func liveTaskValidPath(relative string, file bool) bool {
	if len(utf16.Encode([]rune(relative))) > 1024 || (file && !liveTaskTextFile.MatchString(relative)) {
		return false
	}
	for _, part := range strings.Split(relative, "/") {
		if !liveTaskValidName(part) {
			return false
		}
	}
	return true
}

func (p liveTaskProject) canAssign() bool {
	return p.State == "active" && slices.Contains(p.Permissions, "execute")
}

func (p liveTaskProject) canChooseFiles() bool {
	return p.canAssign() && len(p.Roots) == 1 && slices.Contains(p.Permissions, "write") &&
		slices.Contains(p.Permissions, "review") && slices.Contains(p.Permissions, "workspace.files.read")
}

func liveTaskProjectFor(projects []liveTaskProject, id string) liveTaskProject {
	for _, p := range projects {
		if p.ID == id {
			return p
		}
	}
	return liveTaskProject{}
}

type liveTaskFileEntry struct {
	Name string `json:"name"`
	Kind string `json:"kind"`
	Size int64  `json:"size"`
}

type liveTaskFilePicker struct {
	gen          uint64
	grantVersion int64
	rootID       string
	dir          string
	entries      []liveTaskFileEntry
	selected     []string
	busy         bool
	errorText    string
	page         int
}

type liveTaskFileSignal struct {
	*ui.Signal[*liveTaskFilePicker]
}

func (sig liveTaskFileSignal) Get() liveTaskFilePicker  { return *sig.Signal.Get() }
func (sig liveTaskFileSignal) Peek() liveTaskFilePicker { return *sig.Signal.Peek() }
func (sig liveTaskFileSignal) Set(v liveTaskFilePicker) { sig.Signal.Set(&v) }

func (f *liveTaskFormSignals) clearTaskFiles() {
	f.files.Set(liveTaskFilePicker{gen: f.files.Peek().gen + 1})
}

func (st *liveTaskStore) currentFileGrant(p liveTaskProject) bool {
	st.mu.Lock()
	defer st.mu.Unlock()
	current := liveTaskProjectFor(st.projects, p.ID)
	return current.canChooseFiles() && current.GrantVersion == p.GrantVersion && slices.Equal(current.Roots, p.Roots)
}

func (st *liveTaskStore) loadTaskFiles(p liveTaskProject, f *liveTaskFormSignals, dir string) {
	lc := liveFor(st.app)
	if lc == nil || !st.currentFileGrant(p) || !f.write.Peek() || (dir != "" && !liveTaskValidPath(dir, false)) {
		return
	}
	v := f.files.Peek()
	if v.grantVersion != p.GrantVersion {
		v = liveTaskFilePicker{gen: v.gen, grantVersion: p.GrantVersion}
	}
	v.gen++
	v.busy, v.dir, v.page, v.entries, v.errorText = true, dir, 0, nil, ""
	f.files.Set(v)
	finish := func(current liveTaskFilePicker, message string) {
		current.busy = false
		current.errorText = message
		f.files.Set(current)
	}
	list := func(rootID string) {
		lc.Call("workspace.files.list", p.ID, map[string]any{"rootId": rootID, "path": dir}, "", func(raw json.RawMessage, err error) {
			current := f.files.Peek()
			if current.gen != v.gen || !st.currentFileGrant(p) {
				return
			}
			var entries []liveTaskFileEntry
			if err != nil || json.Unmarshal(raw, &entries) != nil || entries == nil {
				finish(current, "无法读取目录，请重试。")
				return
			}
			current.rootID = rootID
			for _, entry := range entries {
				if !liveTaskValidName(entry.Name) {
					continue
				}
				rel := taskFileJoin(dir, entry.Name)
				if (entry.Kind == "directory" && liveTaskValidPath(rel, false)) ||
					(entry.Kind == "file" && entry.Size >= 0 && entry.Size <= liveTaskMaxFileSize && liveTaskValidPath(rel, true)) {
					current.entries = append(current.entries, entry)
				}
			}
			finish(current, "")
		})
	}
	if v.rootID != "" {
		list(v.rootID)
		return
	}
	lc.Call("workspace.roots", p.ID, map[string]any{}, "", func(raw json.RawMessage, err error) {
		current := f.files.Peek()
		if current.gen != v.gen || !st.currentFileGrant(p) {
			return
		}
		var roots []struct {
			RootID string `json:"rootId"`
		}
		if err != nil || json.Unmarshal(raw, &roots) != nil || len(roots) != 1 || roots[0].RootID == "" {
			finish(current, "无法读取授权目录，请重试。")
			return
		}
		list(roots[0].RootID)
	})
}

func taskFileJoin(dir, name string) string {
	if dir == "" {
		return name
	}
	return dir + "/" + name
}

func (st *liveTaskStore) toggleTaskFile(p liveTaskProject, f *liveTaskFormSignals, relative string) {
	lc := liveFor(st.app)
	v := f.files.Peek()
	if lc == nil || !st.currentFileGrant(p) || !f.write.Peek() || v.grantVersion != p.GrantVersion || v.busy || v.rootID == "" {
		return
	}
	if i := slices.Index(v.selected, relative); i >= 0 {
		v.selected = slices.Delete(slices.Clone(v.selected), i, i+1)
		v.errorText = ""
		f.files.Set(v)
		return
	}
	if len(v.selected) >= liveTaskMaxFiles || !liveTaskValidPath(relative, true) ||
		!slices.ContainsFunc(v.entries, func(e liveTaskFileEntry) bool {
			return e.Kind == "file" && taskFileJoin(v.dir, e.Name) == relative
		}) {
		return
	}
	v.gen++
	v.busy, v.errorText = true, ""
	f.files.Set(v)
	lc.Call("workspace.files.read", p.ID, map[string]any{"rootId": v.rootID, "path": relative}, "", func(raw json.RawMessage, err error) {
		current := f.files.Peek()
		if current.gen != v.gen || !st.currentFileGrant(p) {
			return
		}
		var file struct {
			Size *int64  `json:"size"`
			Text *string `json:"text"`
		}
		current.busy = false
		if err == nil && json.Unmarshal(raw, &file) == nil && file.Size != nil && *file.Size >= 0 &&
			*file.Size <= liveTaskMaxFileSize && file.Text != nil && !strings.ContainsRune(*file.Text, 0) {
			current.selected = append(slices.Clone(current.selected), relative)
		} else {
			current.errorText = "无法选择此文件。请选择现有的文本文件。"
		}
		f.files.Set(current)
	})
}

func liveTaskFilePickerDraw(st *liveTaskStore, p liveTaskProject, f *liveTaskFormSignals, c Colors, blocked bool) {
	v := f.files.Get()
	if !p.canChooseFiles() || v.grantVersion != p.GrantVersion {
		liveTaskText(c, "目录授权已变更，请重新选择文件。", c.Muted)
		if p.canChooseFiles() {
			liveTaskButton(c, "重新选择文件", false, blocked, func() { st.loadTaskFiles(p, f, "") })
		}
		return
	}
	liveTaskText(c, fmt.Sprintf("本次写入文件 · %d/%d", len(v.selected), liveTaskMaxFiles), c.Ink)
	for _, name := range v.selected {
		ui.Row().Style(s.Of(s.Width(s.Fill), s.Align(s.Center), s.Gap(8))).Children(func() {
			ui.Text(name).Style(s.Width(0), s.Grow(1), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(c.Ink))
			liveTaskButton(c, "移除", false, blocked || v.busy, func() { st.toggleTaskFile(p, f, name) }).Label("移除 " + name)
		})
	}
	if v.dir != "" {
		liveTaskButton(c, "上一级", false, blocked || v.busy, func() {
			dir := path.Dir(v.dir)
			if dir == "." {
				dir = ""
			}
			st.loadTaskFiles(p, f, dir)
		})
		liveTaskText(c, v.dir, c.Muted)
	}
	if v.busy && len(v.entries) == 0 {
		liveTaskText(c, "正在读取文件…", c.Muted)
	} else if v.errorText != "" {
		liveTaskText(c, v.errorText, c.Ink)
		if len(v.entries) == 0 {
			liveTaskButton(c, "重试读取", false, blocked || v.busy, func() { st.loadTaskFiles(p, f, v.dir) })
		}
	} else if len(v.entries) == 0 {
		liveTaskText(c, "此目录没有可选文件。", c.Muted)
	}
	start := v.page * liveTaskFilePageSize
	end := min(start+liveTaskFilePageSize, len(v.entries))
	for _, entry := range v.entries[start:end] {
		rel := taskFileJoin(v.dir, entry.Name)
		if entry.Kind == "directory" {
			liveTaskButton(c, entry.Name+" /", false, blocked || v.busy, func() { st.loadTaskFiles(p, f, rel) })
			continue
		}
		selected := slices.Contains(v.selected, rel)
		check := ui.NewSignal(selected)
		ui.Checkbox(check, entry.Name).Disabled(blocked || v.busy || (!selected && len(v.selected) >= liveTaskMaxFiles)).
			Style(s.Of(s.Width(s.Fill), s.MinHeight(32), s.Padding(4, 8), s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(c.Ink))).
			OnChange(func() { st.toggleTaskFile(p, f, rel) })
	}
	if len(v.entries) > liveTaskFilePageSize {
		ui.Row().Style(s.Of(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(8))).Children(func() {
			page := func(delta int) {
				current := f.files.Peek()
				next := current.page + delta
				if current.gen == v.gen && next >= 0 && next*liveTaskFilePageSize < len(current.entries) {
					current.page = next
					f.files.Set(current)
				}
			}
			liveTaskButton(c, "上一页", false, blocked || v.busy || v.page == 0, func() { page(-1) })
			liveTaskButton(c, "下一页", false, blocked || v.busy || end == len(v.entries), func() { page(1) })
		})
	}
}
