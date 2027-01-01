package main

// 快捷键登记、录制校验和实时分发。真实模式只读写客户端偏好，
// Demo 模式继续使用独立工作台扩展。

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/egoist/mygo/ui"
)

const (
	// 快捷键动作的稳定标识，供设置页、命令面板、工具提示和测试共用。
	shortcutActionFoldSidebar   = "fold-sidebar"
	shortcutActionOpenPalette   = "open-palette"
	shortcutActionToggleBrowser = "toggle-browser"
	shortcutActionNewBot        = "new-bot"
	shortcutActionOpenSettings  = "open-settings"
	shortcutActionCloseOverlay  = "close-overlay"

	shortcutLocalKey      = "shortcuts.store"
	shortcutLiveLocalKey  = "shortcuts.live.store"
	shortcutClientFile    = "shortcuts.json"
	shortcutExtKey        = "shortcuts"
	shortcutSchemaVersion = 1
)

// shortcutAction 是一个可登记、可显示绑定的快捷键动作。
type shortcutAction struct {
	ID      string
	Label   string
	Default ui.KeyShortcut
	// Fixed 为 true 时只展示并参与冲突检查，不允许修改或清除。
	Fixed bool
	// SkipInText 为 true 时，文本输入框聚焦（包括中文组词）期间不触发，
	// 例如折叠侧栏不能打断正在输入的草稿。
	SkipInText bool
}

var (
	shortcutActionMu     sync.RWMutex
	shortcutActionOrder  []string
	shortcutActionByName = map[string]shortcutAction{}
)

func normalizeShortcutAction(act shortcutAction) shortcutAction {
	act.ID = strings.TrimSpace(act.ID)
	act.Label = strings.TrimSpace(act.Label)
	if act.ID == "" {
		panic("shortcut action: id is empty")
	}
	if act.Label == "" {
		panic("shortcut action: label is empty")
	}
	if !act.Fixed && act.Default.IsZero() {
		panic("shortcut action: default binding is empty")
	}
	return act
}

// registerShortcutActionDefault 登记一个内置动作；已存在同名动作时不覆盖，
// 方便测试或其他模块按需替换。
func registerShortcutActionDefault(act shortcutAction) {
	act = normalizeShortcutAction(act)
	shortcutActionMu.Lock()
	defer shortcutActionMu.Unlock()
	if _, exists := shortcutActionByName[act.ID]; exists {
		return
	}
	shortcutActionOrder = append(shortcutActionOrder, act.ID)
	shortcutActionByName[act.ID] = act
}

// registerShortcutAction 登记或替换一个动作，保持原有顺序。
func registerShortcutAction(act shortcutAction) {
	act = normalizeShortcutAction(act)
	shortcutActionMu.Lock()
	defer shortcutActionMu.Unlock()
	if _, exists := shortcutActionByName[act.ID]; !exists {
		shortcutActionOrder = append(shortcutActionOrder, act.ID)
	}
	shortcutActionByName[act.ID] = act
}

// unregisterShortcutAction 移除测试注册的动作。
func unregisterShortcutAction(id string) bool {
	id = strings.TrimSpace(id)
	shortcutActionMu.Lock()
	defer shortcutActionMu.Unlock()
	if _, exists := shortcutActionByName[id]; !exists {
		return false
	}
	delete(shortcutActionByName, id)
	for i, key := range shortcutActionOrder {
		if key == id {
			shortcutActionOrder = append(shortcutActionOrder[:i], shortcutActionOrder[i+1:]...)
			break
		}
	}
	return true
}

func shortcutActionsSnapshot() []shortcutAction {
	shortcutActionMu.RLock()
	defer shortcutActionMu.RUnlock()
	out := make([]shortcutAction, 0, len(shortcutActionOrder))
	for _, id := range shortcutActionOrder {
		if act, ok := shortcutActionByName[id]; ok {
			out = append(out, act)
		}
	}
	return out
}

func shortcutActionByID(id string) (shortcutAction, bool) {
	shortcutActionMu.RLock()
	defer shortcutActionMu.RUnlock()
	act, ok := shortcutActionByName[strings.TrimSpace(id)]
	return act, ok
}

func shortcutActionLabel(id string) string {
	if act, ok := shortcutActionByID(id); ok {
		return act.Label
	}
	return id
}

func init() {
	registerShortcutActionDefault(shortcutAction{
		ID:         shortcutActionFoldSidebar,
		Label:      "折叠或展开侧栏",
		Default:    ui.KeyShortcut{Mods: ui.Cmd, Key: ui.KeyBackslash},
		SkipInText: true,
	})
	registerShortcutActionDefault(shortcutAction{
		ID:      shortcutActionOpenPalette,
		Label:   "命令面板",
		Default: ui.KeyShortcut{Mods: ui.Cmd, Key: ui.KeyK},
	})
	registerShortcutActionDefault(shortcutAction{
		ID:      shortcutActionToggleBrowser,
		Label:   "切换内置浏览器",
		Default: ui.KeyShortcut{Mods: ui.Cmd, Key: ui.KeyB},
	})
	registerShortcutActionDefault(shortcutAction{
		ID:      shortcutActionNewBot,
		Label:   "新建项目 Bot",
		Default: ui.KeyShortcut{Mods: ui.Cmd, Key: ui.KeyN},
	})
	registerShortcutActionDefault(shortcutAction{
		ID:      shortcutActionOpenSettings,
		Label:   "进入设置",
		Default: ui.KeyShortcut{Mods: ui.Cmd, Key: ui.KeyComma},
	})
	registerShortcutActionDefault(shortcutAction{
		ID:      shortcutActionCloseOverlay,
		Label:   "关闭浮层",
		Default: ui.KeyShortcut{Key: ui.KeyEscape},
		Fixed:   true,
	})
}

// shortcutBindingRecordable 报告组合键能否登记为全局快捷键：未绑定（零值）
// 或功能键 F1–F12，或带 Ctrl/Alt/Win 中至少一个修饰键的组合。单独字母、
// 数字或只有 Shift 的组合会与文本输入和中文组词冲突，不允许登记。
func shortcutBindingRecordable(k ui.KeyShortcut) bool {
	if k.IsZero() {
		return true
	}
	if k.Mods&^(ui.Ctrl|ui.Alt|ui.Super|ui.Shift) != 0 {
		return false
	}
	if k.Accelerator() == "" {
		return false
	}
	if k.Key >= ui.KeyF1 && k.Key <= ui.KeyF12 {
		return true
	}
	return k.Mods&(ui.Ctrl|ui.Alt|ui.Super) != 0
}

func shortcutValidateBinding(k ui.KeyShortcut) error {
	if k.IsZero() {
		return nil
	}
	if !shortcutBindingRecordable(k) {
		return errors.New("需要 Ctrl、Alt 或 Win 加一个按键，或使用 F1–F12")
	}
	return nil
}

func shortcutBindingText(k ui.KeyShortcut) string {
	if k.IsZero() {
		return "未绑定"
	}
	txt := k.String()
	if k.Key == ui.KeyEscape {
		txt = strings.TrimSuffix(txt, "Escape") + "Esc"
	}
	return txt
}

// shortcutSnapshot 是扩展 "shortcuts" 的持久化格式，只记录相对默认值改过的
// 动作；空字符串表示用户主动取消了该动作的绑定。
type shortcutSnapshot struct {
	Version  int               `json:"version"`
	Bindings map[string]string `json:"bindings,omitempty"`
}

// ShortcutStore 是一个 App 内的快捷键登记与覆盖状态。
type ShortcutStore struct {
	app     *App
	version *ui.Signal[uint64]
	signals map[string]*ui.Signal[ui.KeyShortcut]

	overrides    map[string]ui.KeyShortcut
	notes        []string
	clientPath   string
	loadErr      error
	initializing bool
}

// shortcutStoreFor 返回当前 App 唯一的快捷键存储；首次初始化时创建默认状态
// 并注册一次工作台扩展，不在每次绘制或每次修改时重复注册。
func shortcutStoreFor(a *App) *ShortcutStore {
	if lc := liveFor(a); lc != nil {
		return a.Local(shortcutLiveLocalKey, func() any {
			return newClientShortcutStore(lc.clientDir)
		}).(*ShortcutStore)
	}
	if a == nil {
		return newShortcutStore(nil)
	}
	st, _ := a.Local(shortcutLocalKey, func() any { return newShortcutStore(a) }).(*ShortcutStore)
	if st == nil {
		st = newShortcutStore(a)
	}
	return st
}

func newShortcutStore(a *App) *ShortcutStore {
	s := &ShortcutStore{
		app:       a,
		version:   ui.NewSignal(uint64(0)),
		signals:   map[string]*ui.Signal[ui.KeyShortcut]{},
		overrides: map[string]ui.KeyShortcut{},
	}
	if a == nil {
		return s
	}
	s.initializing = true
	err := a.RegisterWorkspaceExtension(WorkspaceExtension{
		Key: shortcutExtKey,
		Save: func() (any, error) {
			return s.snapshot(), nil
		},
		Load: func(raw json.RawMessage) error {
			return s.restore(raw)
		},
		Reset: func() {
			s.resetDefaults()
		},
	})
	s.initializing = false
	if err != nil {
		s.loadErr = err
	}
	return s
}

// newClientShortcutStore loads before the first shortcut is registered. It
// has no App/WorkspaceStore reference, even when persistence is unavailable.
func newClientShortcutStore(clientDir string) *ShortcutStore {
	st := newShortcutStore(nil)
	if clientDir == "" {
		return st
	}
	st.clientPath = filepath.Join(clientDir, shortcutClientFile)
	data, err := os.ReadFile(st.clientPath)
	if os.IsNotExist(err) {
		return st
	}
	if err == nil {
		st.initializing = true
		err = st.restore(data)
		st.initializing = false
	}
	if err != nil {
		// Preserve a damaged or newer file rather than replacing it with defaults.
		st.loadErr = errors.New("无法读取快捷键设置，暂用默认绑定")
	}
	return st
}

func (s *ShortcutStore) Version() *ui.Signal[uint64] {
	if s == nil || s.version == nil {
		return ui.NewSignal(uint64(0))
	}
	return s.version
}

func (s *ShortcutStore) bump() {
	if s != nil && s.version != nil {
		s.version.Set(s.version.Peek() + 1)
	}
}

func (s *ShortcutStore) Touch() error {
	if s == nil || s.app == nil {
		return nil
	}
	return s.app.WorkspaceStore().Touch()
}

func (s *ShortcutStore) bindingNow(actionID string) ui.KeyShortcut {
	if s == nil {
		return ui.KeyShortcut{}
	}
	if k, ok := s.overrides[actionID]; ok {
		return k
	}
	if act, ok := shortcutActionByID(actionID); ok {
		return act.Default
	}
	return ui.KeyShortcut{}
}

// Binding 返回动作当前生效的绑定；在绑定中调用会跟随修改重绘。
func (s *ShortcutStore) Binding(actionID string) ui.KeyShortcut {
	if s != nil && s.version != nil {
		_ = s.version.Get()
	}
	return s.bindingNow(actionID)
}

// BindingText 返回动作当前绑定的显示文本（未绑定时为「未绑定」），
// 在绑定中调用会跟随修改重绘。
func (s *ShortcutStore) BindingText(actionID string) string {
	return shortcutBindingText(s.Binding(actionID))
}

// BindingTextNow 返回动作当前绑定的显示文本，不读取版本信号；用于事件处理。
func (s *ShortcutStore) BindingTextNow(actionID string) string {
	return shortcutBindingText(s.bindingNow(actionID))
}

// IsCustom 报告动作是否有别于默认值的用户修改（包括主动取消绑定）。
func (s *ShortcutStore) IsCustom(actionID string) bool {
	if s == nil {
		return false
	}
	_, ok := s.overrides[actionID]
	return ok
}

// IsCustomLive 是 IsCustom 的绑定版本，跟随快捷键版本信号重绘。
func (s *ShortcutStore) IsCustomLive(actionID string) bool {
	if s != nil && s.version != nil {
		_ = s.version.Get()
	}
	return s.IsCustom(actionID)
}

// HasCustom 报告是否存在任何用户修改。
func (s *ShortcutStore) HasCustom() bool {
	return s != nil && len(s.overrides) > 0
}

// HasCustomLive 是 HasCustom 的绑定版本。
func (s *ShortcutStore) HasCustomLive() bool {
	if s != nil && s.version != nil {
		_ = s.version.Get()
	}
	return s.HasCustom()
}

// ConflictNotes 返回恢复存档时忽略的冲突或固定项说明。
func (s *ShortcutStore) ConflictNotes() []string {
	if s == nil {
		return nil
	}
	return append([]string(nil), s.notes...)
}

// SignalFor 返回某个动作在设置页录制控件上绑定的信号。
func (s *ShortcutStore) SignalFor(actionID string) *ui.Signal[ui.KeyShortcut] {
	if s == nil {
		return ui.NewSignal(ui.KeyShortcut{})
	}
	if sig, ok := s.signals[actionID]; ok {
		return sig
	}
	sig := ui.NewSignal(s.bindingNow(actionID))
	s.signals[actionID] = sig
	return sig
}

func (s *ShortcutStore) syncSignals() {
	if s == nil {
		return
	}
	for _, act := range shortcutActionsSnapshot() {
		sig := s.SignalFor(act.ID)
		want := s.bindingNow(act.ID)
		if sig.Peek() != want {
			sig.Set(want)
		}
	}
}

func (s *ShortcutStore) syncSignal(actionID string) {
	if s == nil {
		return
	}
	sig, ok := s.signals[actionID]
	if !ok {
		return
	}
	want := s.bindingNow(actionID)
	if sig.Peek() != want {
		sig.Set(want)
	}
}

// SyncSignals 把设置页控件信号同步到当前生效绑定，用于取消未生效的修改。
func (s *ShortcutStore) SyncSignals() {
	s.syncSignals()
}

// ConflictError 返回 k 与除 actionID 以外动作（含固定快捷键）的冲突错误，
// 没有冲突时返回 nil。错误文本用于设置页录制控件的行内提示。
func (s *ShortcutStore) ConflictError(actionID string, k ui.KeyShortcut) error {
	if s == nil || k.IsZero() {
		return nil
	}
	for _, act := range shortcutActionsSnapshot() {
		if act.ID == actionID {
			continue
		}
		if s.bindingNow(act.ID) == k {
			return fmt.Errorf("与「%s」冲突", act.Label)
		}
	}
	return nil
}

// SetBinding 设置动作绑定。传零值表示取消绑定；传默认值表示恢复该项默认。
// 冲突、固定动作、空 ID 或不可录制的组合键会被拒绝且不修改现有状态。
func (s *ShortcutStore) SetBinding(actionID string, k ui.KeyShortcut) error {
	if s == nil {
		return errors.New("快捷键存储不可用")
	}
	act, ok := shortcutActionByID(actionID)
	if !ok {
		return fmt.Errorf("未知的快捷键动作 %q", actionID)
	}
	if act.Fixed {
		return fmt.Errorf("「%s」是固定快捷键，不能修改", act.Label)
	}
	if err := shortcutValidateBinding(k); err != nil {
		return err
	}
	if err := s.ConflictError(actionID, k); err != nil {
		return err
	}
	if s.bindingNow(actionID) == k {
		return nil
	}
	next := maps.Clone(s.overrides)
	if k == act.Default {
		delete(next, actionID)
	} else {
		next[actionID] = k
	}
	if err := s.saveClientBindings(next); err != nil {
		return err
	}
	s.overrides = next
	s.syncSignal(actionID)
	s.bump()
	_ = s.Touch()
	return nil
}

func (s *ShortcutStore) saveClientBindings(next map[string]ui.KeyShortcut) error {
	if s.clientPath == "" {
		return nil
	}
	if s.loadErr != nil {
		return s.loadErr
	}
	if err := writeClientPrefsFile(s.clientPath, shortcutSnapshotOf(next)); err != nil {
		return errors.New("无法保存快捷键设置，请检查客户端目录是否可写")
	}
	return nil
}

// ResetDefaults restores all default bindings and clears recovery warnings.
func (s *ShortcutStore) ResetDefaults() bool {
	changed, _ := s.resetUserBindings()
	return changed
}

func (s *ShortcutStore) resetUserBindings() (bool, error) {
	if s == nil || len(s.overrides) == 0 && len(s.notes) == 0 {
		return false, nil
	}
	if err := s.saveClientBindings(nil); err != nil {
		return false, err
	}
	changed := len(s.overrides) > 0
	s.overrides = map[string]ui.KeyShortcut{}
	s.notes = nil
	s.syncSignals()
	s.bump()
	_ = s.Touch()
	return changed, nil
}

func (s *ShortcutStore) resetDefaults() {
	if s == nil {
		return
	}
	changed := len(s.overrides) > 0 || len(s.notes) > 0
	s.overrides = map[string]ui.KeyShortcut{}
	s.notes = nil
	s.loadErr = nil
	s.syncSignals()
	if changed && !s.initializing {
		s.bump()
	}
}

func (s *ShortcutStore) snapshot() shortcutSnapshot {
	return shortcutSnapshotOf(s.overrides)
}

func shortcutSnapshotOf(overrides map[string]ui.KeyShortcut) shortcutSnapshot {
	snap := shortcutSnapshot{Version: shortcutSchemaVersion}
	if len(overrides) > 0 {
		snap.Bindings = make(map[string]string, len(overrides))
		for id, k := range overrides {
			snap.Bindings[id] = k.Accelerator()
		}
	}
	return snap
}

func (s *ShortcutStore) restore(raw json.RawMessage) error {
	var snap shortcutSnapshot
	if err := json.Unmarshal(raw, &snap); err != nil {
		return fmt.Errorf("快捷键配置格式无效: %w", err)
	}
	if snap.Version != shortcutSchemaVersion {
		return fmt.Errorf("快捷键配置版本 %d 不受支持", snap.Version)
	}
	actions := shortcutActionsSnapshot()
	overrides := map[string]ui.KeyShortcut{}
	var notes []string
	for _, act := range actions {
		rawBinding, ok := snap.Bindings[act.ID]
		if !ok {
			continue
		}
		k, err := ui.ParseKeyShortcut(strings.TrimSpace(rawBinding))
		if err != nil {
			return fmt.Errorf("快捷键 %s 无法解析: %w", act.ID, err)
		}
		if !shortcutBindingRecordable(k) {
			return fmt.Errorf("快捷键 %s 的绑定 %q 不可录制", act.ID, rawBinding)
		}
		if act.Fixed {
			notes = append(notes, "已忽略固定命令「"+act.Label+"」的自定义绑定。")
			continue
		}
		if k != act.Default {
			overrides[act.ID] = k
		}
	}
	// Compare final bindings, not intermediate defaults. A user can move an
	// action away from its default, then give that old key to another action.
	// If the file really contains duplicates, prefer a default over an override
	// and otherwise prefer registry order. Restart after dropping an override
	// because the default it falls back to can introduce another collision.
	for {
		seen := make(map[ui.KeyShortcut]shortcutAction, len(actions))
		dropped := false
		for _, act := range actions {
			k, custom := overrides[act.ID]
			if !custom {
				k = act.Default
			}
			if k.IsZero() {
				continue
			}
			prev, duplicate := seen[k]
			if !duplicate {
				seen[k] = act
				continue
			}
			loser, winner := act, prev
			if !custom {
				if _, prevCustom := overrides[prev.ID]; !prevCustom {
					continue
				}
				loser, winner = prev, act
			}
			delete(overrides, loser.ID)
			notes = append(notes, "已忽略与「"+winner.Label+"」冲突的绑定："+shortcutBindingText(k))
			dropped = true
			break
		}
		if !dropped {
			break
		}
	}
	s.overrides = overrides
	s.notes = notes
	s.loadErr = nil
	s.syncSignals()
	if !s.initializing {
		s.bump()
	}
	return nil
}

// shortcutBind 在当前视图作用域登记动作的实时快捷键；绑定改变后自动重新登记。
// SkipInText 的动作在文本输入或中文组词期间不触发；模态弹层由 MyGo 的层
// 机制优先处理，窗口快捷键不会穿透弹层。
func shortcutBind(a *App, actionID string, fn func()) {
	if a == nil || fn == nil {
		return
	}
	if _, ok := shortcutActionByID(actionID); !ok {
		return
	}
	st := shortcutStoreFor(a)
	ui.DynamicOn(func() ui.KeyShortcut {
		if st.version != nil {
			_ = st.version.Get()
		}
		return st.bindingNow(actionID)
	}, func(k ui.KeyShortcut) {
		if k.IsZero() {
			return
		}
		ui.Shortcut(k.Mods, k.Key, func() {
			act, ok := shortcutActionByID(actionID)
			if ok && act.SkipInText && ui.Current().FocusTakesText() {
				return
			}
			fn()
		})
	})
}

// shortcutBindingOptionalFunc 返回可用于绑定（文字、提示）的实际绑定文本，
// 动作被取消绑定时返回空字符串，避免界面继续显示旧按键。
func shortcutBindingOptionalFunc(a *App, actionID string) func() string {
	st := shortcutStoreFor(a)
	return func() string {
		if st == nil {
			return ""
		}
		if st.version != nil {
			_ = st.version.Get()
		}
		k := st.bindingNow(actionID)
		if k.IsZero() {
			return ""
		}
		return shortcutBindingText(k)
	}
}

// shortcutBindingOptionalNow 返回不订阅变化的实际绑定文本，未绑定时为空。
func shortcutBindingOptionalNow(a *App, actionID string) string {
	st := shortcutStoreFor(a)
	if st == nil {
		return ""
	}
	k := st.bindingNow(actionID)
	if k.IsZero() {
		return ""
	}
	return shortcutBindingText(k)
}

// shortcutBindingDisplayNow 返回不含未绑定语的实际显示文本；面板行需要
// 明确告诉用户没有绑定，因此使用 BindingTextNow 的「未绑定」。
func shortcutBindingDisplayNow(a *App, actionID string) string {
	st := shortcutStoreFor(a)
	if st == nil {
		return ""
	}
	return shortcutBindingText(st.bindingNow(actionID))
}

// shortcutChipLabelFunc 返回带实际快捷键后缀的按钮/提示标签函数。
func shortcutChipLabelFunc(a *App, actionID, label string) func() string {
	binding := shortcutBindingOptionalFunc(a, actionID)
	return func() string {
		if k := binding(); k != "" {
			return label + " " + k
		}
		return label
	}
}

// shortcutToolLabelFunc 返回「动作（实际绑定）」形式的提示文本函数。
func shortcutToolLabelFunc(a *App, actionID, label string) func() string {
	binding := shortcutBindingOptionalFunc(a, actionID)
	return func() string {
		if k := binding(); k != "" {
			return label + "（" + k + "）"
		}
		return label
	}
}

// openSettings keeps the real rail, narrow bar and shortcut on the same
// usable settings destination. The isolated v12 samples keep page 07.
func (a *App) openSettings() {
	if liveFor(a) != nil {
		a.GoTo(prefsPage)
		return
	}
	a.GoTo(7)
}

// shortcutRunCommand 通过 #146 的全局命令注册表执行命令，命令缺失时忽略。
func shortcutRunCommand(a *App, id string) {
	if a == nil {
		return
	}
	if liveFor(a) != nil {
		switch id {
		case "cmd:new-bot":
			shellOpenLiveProject(a, "")
		case "cmd:settings":
			a.openSettings()
		}
		return
	}
	if cmd, ok := commandByID(id); ok && cmd.Run != nil {
		cmd.Run(a)
	}
}

// shortcutToggleBrowser 切换当前会话右栏到内置浏览器工具，保留页面、会话和
// 草稿；若全宽安全终端正打开则先收起。
func shortcutToggleBrowser(a *App) {
	if a == nil {
		return
	}
	if lc := liveFor(a); lc != nil {
		lc.SetActivePanelTab(PaneBrowser)
		if a.HasPanel() {
			st := shellStateFor(a)
			if st.lastWidth > 0 && st.lastWidth <= shellNarrowMax {
				if _, available := a.routes.livePanels[PaneBrowser]; available {
					st.toolViewOpen.Set(true)
				}
			} else if !a.PanelOpen() {
				a.TogglePanel()
			}
		}
		return
	}
	if st := p09StateOf(a); st != nil && st.expanded != nil && st.expanded.Peek() {
		st.setExpanded(false)
	}
	projectToolsSelectTool(a, PaneBrowser)
}
