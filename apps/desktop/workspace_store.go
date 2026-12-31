package main

// 本地演示工作台存储（#130）。
//
// 本文件只负责桌面端本地模拟数据的版本化持久化：把 Demo 的可导出字段、
// 未导出的 nextMsg/archived 以及附属模块显式注册的 JSON 扩展保存到用户
// 配置目录下的独立文件，重启后恢复。普通启动使用
// %AppData%\Mio\desktop-demo.json（或其他平台 os.UserConfigDir()/Mio/
// desktop-demo.json），MIO_DEMO_PATH 可为隔离运行指定别的文件。NewApp()、
// 测试二进制和 -capture 不解析也不读写任何工作台文件。
//
// 不保存真实凭据、终端按键或密码，不连接真实模型、终端、文件、后端或会话。
// 存储只保留 Demo 状态与显式注册的扩展；终端输入等页面局部状态不在 Demo 中，
// 也不会被注册为扩展。
//
// 接口（package main，供页面和附属模块使用）：
//
//	st := a.WorkspaceStore()                       // 每个 App 一个存储；NewApp 里是纯内存
//	err := a.RegisterWorkspaceExtension(WorkspaceExtension{...}) // 注册可存取 JSON 扩展
//	_ = st.Touch()                                 // 扩展状态修改后通知合并落盘（默认 250ms 去抖）
//	err := st.Flush()                              // 立即原子落盘（窗口关闭时也会调用）
//	err := a.ResetWorkspace() / st.Reset()         // 安全重置：先备份旧文件，再恢复初始数据
//	status := st.Status()                          // 路径、只读、最后错误、备份路径和写入次数
//
// 扩展的 Key 不能为空或重复；Save 返回可 JSON 序列化的值（nil 表示省略该键），
// Load 收到保存的原始 JSON，Reset 恢复模块默认状态。Save/Load/Reset 都不能为空。
// 文件损坏或版本高于当前版本时进入只读诊断状态：继续使用内存默认值，绝不覆盖
// 原文件，直到显式 Reset 把原文件改名为 .bak 后再写入新的初始数据。

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	// WorkspaceVersion 是当前工作台文件格式版本。
	WorkspaceVersion = 1
	// WorkspaceFileName 是用户配置目录 Mio 下的默认文件名。
	WorkspaceFileName = "desktop-demo.json"

	workspaceLocalKey        = "workspace.store"
	workspaceDefaultDebounce = 250 * time.Millisecond
)

// ErrWorkspaceReadOnly 表示存储正处于只读诊断状态（文件损坏、版本过新或
// 扩展加载失败）。只有显式 Reset() 才能恢复写入。
var ErrWorkspaceReadOnly = errors.New("workspace store: read-only")

// WorkspaceExtension 是一段嵌入工作台文件的 JSON 扩展状态。
type WorkspaceExtension struct {
	// Key 是 extensions 对象里的唯一键，例如 "memory"。
	Key string
	// Save 返回可 JSON 序列化的当前状态；返回 (nil, nil) 表示省略该键。
	Save func() (any, error)
	// Load 恢复保存的 JSON；只有文件里存在该键时才会调用。
	Load func(data json.RawMessage) error
	// Reset 恢复模块初始状态；安全重置一定会调用。
	Reset func()
}

// WorkspaceStatus 是可诊断的存储状态快照。
type WorkspaceStatus struct {
	Path       string // 文件路径；内存模式为空
	Memory     bool   // true 表示只在内存中，不读写文件
	ReadOnly   bool   // true 表示拒绝覆盖现有文件，等待 Reset
	Loaded     bool   // true 表示本次启动成功读取了已有文件
	Version    int    // 已读取或写入的文件版本；无文件时为 0
	LastError  string // 最近一次存储诊断信息；正常为空
	BackupPath string // 最近一次 Reset 保留下来的旧文件路径
	Writes     int    // 成功写盘次数
}

type workspaceDocument struct {
	Version    int                        `json:"version"`
	Demo       *workspaceDemoRecord       `json:"demo"`
	Extensions map[string]json.RawMessage `json:"extensions,omitempty"`
}

type workspaceDemoRecord struct {
	State    json.RawMessage `json:"state"`
	NextMsg  int             `json:"nextMsg"`
	Archived []HistoryEntry  `json:"archived,omitempty"`
}

// WorkspaceStore 是一个 App 的本地演示工作台存储。
type WorkspaceStore struct {
	mu sync.Mutex

	app  *App
	demo *Demo
	path string
	// debounce 默认 250ms；测试可缩短。
	debounce time.Duration

	resetting bool
	readOnly  bool
	loaded    bool
	version   int
	lastErr   error
	backup    string
	writes    int

	pending  []byte
	dirty    bool
	timer    *time.Timer
	timerGen uint64
	// postMain, when set by the production window view, posts the debounced
	// snapshot to the UI main thread. Without it (tests/headless) Touch
	// captures the snapshot immediately in memory.
	postMain func(func())

	extensions map[string]WorkspaceExtension
	loadedExt  map[string]json.RawMessage
}

// workspaceDataPath 解析普通启动的工作台文件路径。测试二进制、-capture 和
// 显式隔离运行返回空字符串：不读也不写用户文件。MIO_DEMO_PATH 只在普通启动
// 生效，用来给隔离验证或并行演示指定独立文件。
func workspaceDataPath(args []string) string {
	if shellIsTestBinary() || shellArgsCapture(args) {
		return ""
	}
	dir := ""
	if d, err := os.UserConfigDir(); err == nil {
		dir = d
	}
	return workspacePathFor(os.Getenv("MIO_DEMO_PATH"), false, dir)
}

// workspacePathFor 是路径解析的纯函数，方便核对隔离与覆盖规则。
func workspacePathFor(envPath string, isolated bool, configDir string) string {
	if isolated {
		return ""
	}
	if p := strings.TrimSpace(envPath); p != "" {
		return filepath.Clean(p)
	}
	if strings.TrimSpace(configDir) == "" {
		return ""
	}
	return filepath.Join(configDir, "Mio", WorkspaceFileName)
}

func workspaceStoreIfPresent(a *App) *WorkspaceStore {
	if a == nil || a.locals == nil {
		return nil
	}
	if st, ok := a.locals[workspaceLocalKey].(*WorkspaceStore); ok {
		return st
	}
	return nil
}

func newWorkspaceStore(a *App, d *Demo, path string) *WorkspaceStore {
	return &WorkspaceStore{
		app:        a,
		demo:       d,
		path:       path,
		debounce:   workspaceDefaultDebounce,
		extensions: map[string]WorkspaceExtension{},
		loadedExt:  map[string]json.RawMessage{},
	}
}

// attachWorkspaceStore 给普通启动挂上文件存储。它在 App 创建后、窗口创建前
// 调用；测试和 -capture 不会调用它。path 为空时等同内存存储。
func attachWorkspaceStore(a *App, path string) *WorkspaceStore {
	var carried []WorkspaceExtension
	if old := workspaceStoreIfPresent(a); old != nil {
		carried = old.extensionList()
		old.stopTimer()
	}
	d := a.Demo()
	st := newWorkspaceStore(a, d, path)
	for _, ext := range carried {
		// 已登记过的扩展从旧内存存储迁移过来；重复键仍然按注册冲突处理。
		if err := st.register(ext, false); err != nil {
			panic(err.Error())
		}
	}
	a.locals[workspaceLocalKey] = st
	if path != "" {
		st.loadFromDisk()
	}
	return st
}

// WorkspaceStore 返回当前 App 唯一的本地演示工作台存储。NewApp() 创建的 App
// 初始是内存模式，不解析 MIO_DEMO_PATH；只有普通窗口启动会挂上文件路径。
func (a *App) WorkspaceStore() *WorkspaceStore {
	if st := workspaceStoreIfPresent(a); st != nil {
		return st
	}
	d := a.Demo()
	st := newWorkspaceStore(a, d, "")
	a.locals[workspaceLocalKey] = st
	return st
}

// RegisterWorkspaceExtension 在当前 App 的工作台存储上注册一个 JSON 扩展。
// 空 Key、空回调或重复 Key 会 panic；读取磁盘数据失败会返回错误并把存储标为
// 只读，避免覆盖无法解析的旧数据。
func (a *App) RegisterWorkspaceExtension(ext WorkspaceExtension) error {
	return a.WorkspaceStore().RegisterExtension(ext)
}

// ResetWorkspace 安全重置当前 App 的工作台：先备份已有文件，再恢复 Demo
// 初始数据和所有已注册扩展的默认状态，最后原子写入新的初始文件。
func (a *App) ResetWorkspace() error {
	return a.WorkspaceStore().Reset()
}

// RegisterExtension 注册 JSON 扩展。允许在挂载文件前或读取文件后调用：
// 如果文件里已有该 Key 的数据，注册时立即 Load；Load 失败则转只读诊断状态。
func (s *WorkspaceStore) RegisterExtension(ext WorkspaceExtension) error {
	return s.register(ext, true)
}

func (s *WorkspaceStore) register(ext WorkspaceExtension, applyPending bool) error {
	if err := validateWorkspaceExtension(ext); err != nil {
		panic("workspace extension: " + err.Error())
	}
	s.mu.Lock()
	if _, dup := s.extensions[ext.Key]; dup {
		s.mu.Unlock()
		panic(fmt.Sprintf("workspace extension %q is already registered", ext.Key))
	}
	s.extensions[ext.Key] = ext
	raw, hasRaw := s.loadedExt[ext.Key]
	loaded := s.loaded
	s.mu.Unlock()
	if !applyPending || !hasRaw || !loaded {
		return nil
	}
	if err := callWorkspaceLoad(ext, raw); err != nil {
		_ = callWorkspaceReset(ext)
		wrapped := fmt.Errorf("workspace extension %q: load: %w", ext.Key, err)
		s.failReadOnly(wrapped)
		return wrapped
	}
	return nil
}

func validateWorkspaceExtension(ext WorkspaceExtension) error {
	if strings.TrimSpace(ext.Key) == "" {
		return errors.New("key is empty")
	}
	if ext.Save == nil {
		return fmt.Errorf("key %q: Save is nil", ext.Key)
	}
	if ext.Load == nil {
		return fmt.Errorf("key %q: Load is nil", ext.Key)
	}
	if ext.Reset == nil {
		return fmt.Errorf("key %q: Reset is nil", ext.Key)
	}
	return nil
}

// Status 返回当前存储状态快照。
func (s *WorkspaceStore) Status() WorkspaceStatus {
	if s == nil {
		return WorkspaceStatus{Memory: true}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	st := WorkspaceStatus{
		Path:       s.path,
		Memory:     s.path == "",
		ReadOnly:   s.readOnly,
		Loaded:     s.loaded,
		Version:    s.version,
		BackupPath: s.backup,
		Writes:     s.writes,
	}
	if s.lastErr != nil {
		st.LastError = s.lastErr.Error()
	}
	return st
}

// Path 返回存储文件路径；内存模式返回空字符串。
func (s *WorkspaceStore) Path() string {
	if s == nil {
		return ""
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.path
}

// setMainPost installs the production UI main-thread poster used by debounced
// saves, so rapid typing never serializes Demo on every keystroke. Tests leave
// it nil and capture synchronously in memory.
func (s *WorkspaceStore) setMainPost(post func(func())) {
	if s == nil {
		return
	}
	s.mu.Lock()
	s.postMain = post
	s.mu.Unlock()
}

// Touch 通知扩展或 Demo 状态已修改：合并到一次去抖写盘（默认 250ms），
// 避免逐帧或逐键写文件。普通窗口里由 UI 主线程在定时器到点后再序列化，
// 连续输入期间不做 JSON 编码；无窗口的测试或隔离存储则在内存里立即生成快照。
// 只读、重置中或内存模式直接返回，不产生额外开销。
func (s *WorkspaceStore) Touch() error {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	if s.resetting {
		s.mu.Unlock()
		return nil
	}
	if s.path == "" {
		s.mu.Unlock()
		return nil
	}
	if s.readOnly {
		err := s.readOnlyErrorLocked()
		s.mu.Unlock()
		return err
	}
	if s.postMain != nil {
		s.dirty = true
		if s.timer == nil {
			s.scheduleTimerLocked()
		}
		s.mu.Unlock()
		return nil
	}
	s.mu.Unlock()

	data, err := s.encode()
	if err != nil {
		s.recordError(err)
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.resetting || s.path == "" || s.readOnly {
		return nil
	}
	s.pending = data
	s.dirty = true
	if s.timer == nil {
		s.scheduleTimerLocked()
	}
	return nil
}

func (s *WorkspaceStore) scheduleTimerLocked() {
	s.timerGen++
	gen := s.timerGen
	d := s.debounce
	if d <= 0 {
		d = workspaceDefaultDebounce
	}
	s.timer = time.AfterFunc(d, func() { s.onTimer(gen) })
}

func (s *WorkspaceStore) onTimer(gen uint64) {
	s.mu.Lock()
	if gen != s.timerGen {
		s.mu.Unlock()
		return
	}
	s.timer = nil
	if s.resetting || s.path == "" || s.readOnly {
		s.pending = nil
		s.dirty = false
		s.mu.Unlock()
		return
	}
	if s.postMain != nil {
		post := s.postMain
		// Serialize on the UI main thread, not on this timer goroutine: Demo
		// stays main-thread-only and fast typing pays no per-keystroke cost.
		s.mu.Unlock()
		post(s.flushDebounced)
		return
	}
	data := s.pending
	s.pending = nil
	s.dirty = false
	if len(data) == 0 {
		s.mu.Unlock()
		return
	}
	path := s.path
	if err := writeWorkspaceFile(path, data); err != nil {
		s.lastErr = fmt.Errorf("workspace: write %s: %w", path, err)
		s.mu.Unlock()
		return
	}
	s.writes++
	s.version = WorkspaceVersion
	s.lastErr = nil
	s.mu.Unlock()
}

// flushDebounced runs on the UI main thread for the production debounced save.
func (s *WorkspaceStore) flushDebounced() {
	s.mu.Lock()
	if s.resetting || s.path == "" || s.readOnly {
		s.pending = nil
		s.dirty = false
		s.mu.Unlock()
		return
	}
	s.stopTimerLocked()
	s.pending = nil
	s.dirty = false
	s.mu.Unlock()

	data, err := s.encode()
	if err != nil {
		s.recordError(err)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.resetting || s.path == "" || s.readOnly {
		return
	}
	// A newer Touch that arrived while encoding schedules its own timer; stop
	// it because this write already includes the latest state.
	s.stopTimerLocked()
	s.pending = nil
	s.dirty = false
	if err := writeWorkspaceFile(s.path, data); err != nil {
		s.lastErr = fmt.Errorf("workspace: write %s: %w", s.path, err)
		return
	}
	s.writes++
	s.version = WorkspaceVersion
	s.lastErr = nil
}

// Flush 立即把当前状态原子写入磁盘。内存模式返回 nil；只读模式返回
// ErrWorkspaceReadOnly 且不覆盖原文件。
func (s *WorkspaceStore) Flush() error {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	s.stopTimerLocked()
	s.pending = nil
	s.dirty = false
	if s.path == "" {
		s.mu.Unlock()
		return nil
	}
	if s.readOnly {
		err := s.readOnlyErrorLocked()
		s.mu.Unlock()
		return err
	}
	path := s.path
	s.mu.Unlock()

	data, err := s.encode()
	if err != nil {
		s.recordError(err)
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if s.readOnly {
		return s.readOnlyErrorLocked()
	}
	s.stopTimerLocked()
	s.pending = nil
	s.dirty = false
	if err := writeWorkspaceFile(path, data); err != nil {
		s.lastErr = fmt.Errorf("workspace: write %s: %w", path, err)
		return s.lastErr
	}
	s.writes++
	s.version = WorkspaceVersion
	s.lastErr = nil
	return nil
}

// Reset 安全重置工作台。扩展 Reset 全部成功后，才把已有文件（有效、损坏
// 或版本过新）改名到唯一备份路径保留现场；任一步失败都返回错误，不伪装成功。
// 随后恢复 Demo 初始数据并写入新的版本 1 初始文件。
func (s *WorkspaceStore) Reset() error {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	s.resetting = true
	s.stopTimerLocked()
	s.pending = nil
	s.dirty = false
	path := s.path
	exts := s.extensionListLocked()
	s.mu.Unlock()

	finish := func(err error) error {
		s.mu.Lock()
		s.resetting = false
		if err != nil {
			s.lastErr = err
		}
		s.mu.Unlock()
		return err
	}

	// Reset extension modules first: if any fails, leave the file and Demo
	// untouched and report the failure.
	var resetErrs []string
	for _, ext := range exts {
		if err := callWorkspaceReset(ext); err != nil {
			resetErrs = append(resetErrs, fmt.Sprintf("%s: %v", ext.Key, err))
		}
	}
	if len(resetErrs) > 0 {
		err := fmt.Errorf("workspace: reset extensions: %s", strings.Join(resetErrs, "; "))
		s.mu.Lock()
		s.readOnly = true
		s.mu.Unlock()
		return finish(err)
	}

	backup, err := quarantineWorkspaceFile(path)
	if err != nil {
		return finish(fmt.Errorf("workspace: reset preserve existing file: %w", err))
	}

	s.mu.Lock()
	s.loadedExt = map[string]json.RawMessage{}
	s.readOnly = false
	s.loaded = false
	s.version = 0
	s.lastErr = nil
	s.backup = backup
	s.mu.Unlock()

	if s.demo != nil {
		resetDemoState(s.demo)
		// 通知已订阅的界面读取初始数据；resetting 期间不会触发保存。
		s.demo.Touch()
	}

	if path != "" {
		data, err := s.encode()
		if err != nil {
			return finish(fmt.Errorf("workspace: reset encode: %w", err))
		}
		s.mu.Lock()
		if err := writeWorkspaceFile(path, data); err != nil {
			s.lastErr = fmt.Errorf("workspace: reset write %s: %w", path, err)
			werr := s.lastErr
			s.mu.Unlock()
			return finish(werr)
		}
		s.writes++
		s.version = WorkspaceVersion
		s.lastErr = nil
		s.mu.Unlock()
	}
	return finish(nil)
}

func (s *WorkspaceStore) extensionList() []WorkspaceExtension {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.extensionListLocked()
}

func (s *WorkspaceStore) extensionListLocked() []WorkspaceExtension {
	exts := make([]WorkspaceExtension, 0, len(s.extensions))
	for _, ext := range s.extensions {
		exts = append(exts, ext)
	}
	sort.Slice(exts, func(i, j int) bool { return exts[i].Key < exts[j].Key })
	return exts
}

func (s *WorkspaceStore) stopTimer() {
	s.mu.Lock()
	s.stopTimerLocked()
	s.mu.Unlock()
}

func (s *WorkspaceStore) stopTimerLocked() {
	if s.timer != nil {
		s.timer.Stop()
		s.timer = nil
	}
	s.timerGen++
}

func (s *WorkspaceStore) recordError(err error) {
	s.mu.Lock()
	s.lastErr = err
	s.mu.Unlock()
}

func (s *WorkspaceStore) failReadOnly(err error) {
	s.mu.Lock()
	s.readOnly = true
	s.lastErr = err
	s.mu.Unlock()
}

func (s *WorkspaceStore) readOnlyErrorLocked() error {
	if s.lastErr != nil {
		return fmt.Errorf("%w: %v", ErrWorkspaceReadOnly, s.lastErr)
	}
	return ErrWorkspaceReadOnly
}

// encode 在内存里生成完整 JSON 文档。Demo 的导出字段用 json.Marshal 自动
// 捕获，因此后续向 Demo 增加的导出字段会自然纳入持久化；nextMsg 与 archived
// 两个未导出字段单独放进 demo 记录。
func (s *WorkspaceStore) encode() ([]byte, error) {
	s.mu.Lock()
	if s.path == "" {
		s.mu.Unlock()
		return nil, nil
	}
	if s.readOnly {
		err := s.readOnlyErrorLocked()
		s.mu.Unlock()
		return nil, err
	}
	demo := s.demo
	exts := s.extensionListLocked()
	rawBase := cloneRawMap(s.loadedExt)
	s.mu.Unlock()
	if demo == nil {
		return nil, errors.New("workspace: no demo state")
	}

	state, err := json.Marshal(demo)
	if err != nil {
		return nil, fmt.Errorf("workspace: encode demo: %w", err)
	}
	for _, ext := range exts {
		val, err := callWorkspaceSave(ext)
		if err != nil {
			return nil, fmt.Errorf("workspace extension %q save: %w", ext.Key, err)
		}
		if val == nil {
			delete(rawBase, ext.Key)
			continue
		}
		raw, err := json.Marshal(val)
		if err != nil {
			return nil, fmt.Errorf("workspace extension %q encode: %w", ext.Key, err)
		}
		rawBase[ext.Key] = raw
	}

	doc := workspaceDocument{
		Version: WorkspaceVersion,
		Demo: &workspaceDemoRecord{
			State:    state,
			NextMsg:  demo.nextMsg,
			Archived: append([]HistoryEntry(nil), demo.archived...),
		},
	}
	if len(rawBase) > 0 {
		doc.Extensions = rawBase
	}
	data, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("workspace: encode document: %w", err)
	}
	return append(data, '\n'), nil
}

func (s *WorkspaceStore) loadFromDisk() {
	data, err := os.ReadFile(s.path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return
		}
		s.setLoadFailure(fmt.Errorf("workspace: read %s: %w", s.path, err), 0)
		return
	}
	var head struct {
		Version int `json:"version"`
	}
	if err := json.Unmarshal(data, &head); err != nil {
		s.setLoadFailure(fmt.Errorf("workspace: corrupt file: invalid JSON: %w", err), 0)
		return
	}
	if head.Version > WorkspaceVersion {
		s.setLoadFailure(fmt.Errorf("workspace: future version %d is newer than supported version %d", head.Version, WorkspaceVersion), head.Version)
		return
	}
	if head.Version != WorkspaceVersion {
		s.setLoadFailure(fmt.Errorf("workspace: invalid version %d (want %d)", head.Version, WorkspaceVersion), 0)
		return
	}
	var doc workspaceDocument
	if err := json.Unmarshal(data, &doc); err != nil {
		s.setLoadFailure(fmt.Errorf("workspace: corrupt file: %w", err), WorkspaceVersion)
		return
	}
	if doc.Demo == nil || len(doc.Demo.State) == 0 || strings.TrimSpace(string(doc.Demo.State)) == "null" {
		s.setLoadFailure(errors.New("workspace: corrupt file: missing demo state"), WorkspaceVersion)
		return
	}
	// Decode into a zero-value Demo, never a seeded one: a sparse or empty
	// state object must not inherit sample contacts, messages, history or
	// update data, and must fail structural validation instead of being
	// silently rewritten as defaults on close.
	fresh := &Demo{}
	if err := json.Unmarshal(doc.Demo.State, fresh); err != nil {
		s.setLoadFailure(fmt.Errorf("workspace: corrupt demo state: %w", err), WorkspaceVersion)
		return
	}
	fresh.nextMsg = doc.Demo.NextMsg
	fresh.archived = append([]HistoryEntry(nil), doc.Demo.Archived...)
	if err := validateWorkspaceDemo(fresh); err != nil {
		s.setLoadFailure(fmt.Errorf("workspace: invalid demo state: %w", err), WorkspaceVersion)
		return
	}
	normalizeWorkspaceDemo(fresh)

	s.applyLoadedDemo(fresh)
	s.mu.Lock()
	s.loaded = true
	s.version = WorkspaceVersion
	s.readOnly = false
	s.lastErr = nil
	s.loadedExt = cloneRawMap(doc.Extensions)
	s.mu.Unlock()

	if err := s.applyPendingExtensions(); err != nil {
		// applyPendingExtensions 已记录只读诊断；Demo 仍可在内存中使用。
		return
	}
}

func (s *WorkspaceStore) setLoadFailure(err error, version int) {
	s.mu.Lock()
	s.readOnly = true
	s.loaded = false
	s.lastErr = err
	if version != 0 {
		s.version = version
	}
	s.mu.Unlock()
}

func (s *WorkspaceStore) applyLoadedDemo(fresh *Demo) {
	d := s.demo
	if d == nil {
		return
	}
	replaceDemoState(d, fresh)
	d.rev++
	if s.app != nil {
		s.app.DemoVersion().Set(d.rev)
	}
}

func (s *WorkspaceStore) applyPendingExtensions() error {
	s.mu.Lock()
	exts := s.extensionListLocked()
	raws := cloneRawMap(s.loadedExt)
	s.mu.Unlock()
	var firstErr error
	for _, ext := range exts {
		raw, ok := raws[ext.Key]
		if !ok || len(raw) == 0 {
			continue
		}
		if err := callWorkspaceLoad(ext, raw); err != nil {
			_ = callWorkspaceReset(ext)
			wrapped := fmt.Errorf("workspace extension %q: load: %w", ext.Key, err)
			if firstErr == nil {
				firstErr = wrapped
				s.failReadOnly(wrapped)
			}
		}
	}
	return firstErr
}

func cloneRawMap(in map[string]json.RawMessage) map[string]json.RawMessage {
	out := make(map[string]json.RawMessage, len(in))
	for k, v := range in {
		out[k] = append(json.RawMessage(nil), v...)
	}
	return out
}

func callWorkspaceSave(ext WorkspaceExtension) (val any, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("panic: %v", r)
		}
	}()
	return ext.Save()
}

func callWorkspaceLoad(ext WorkspaceExtension, raw json.RawMessage) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("panic: %v", r)
		}
	}()
	return ext.Load(append(json.RawMessage(nil), raw...))
}

func callWorkspaceReset(ext WorkspaceExtension) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("panic: %v", r)
		}
	}()
	ext.Reset()
	return nil
}

// replaceDemoState 用 fresh 替换 d 的全部状态，同时保留观察者与版本计数。
func replaceDemoState(d *Demo, fresh *Demo) {
	if d == nil || fresh == nil {
		return
	}
	obs := d.observer
	rev := d.rev
	*d = *fresh
	d.observer = obs
	d.rev = rev
}

func resetDemoState(d *Demo) {
	replaceDemoState(d, newDemo())
}

func validateWorkspaceDemo(d *Demo) error {
	if d == nil {
		return errors.New("nil demo")
	}
	if len(d.Contacts) == 0 {
		return errors.New("contacts empty")
	}
	contactIDs := make(map[string]bool, len(d.Contacts))
	for i, c := range d.Contacts {
		if c == nil || c.ID == "" {
			return fmt.Errorf("contact %d invalid", i)
		}
		if contactIDs[c.ID] {
			return fmt.Errorf("duplicate contact id %q", c.ID)
		}
		contactIDs[c.ID] = true
	}
	for _, required := range []string{ContactMioID, ContactBotID} {
		if !contactIDs[required] {
			return fmt.Errorf("missing required contact %q", required)
		}
	}
	if len(d.Sessions) == 0 {
		return errors.New("sessions empty")
	}
	sessionIDs := make(map[string]bool, len(d.Sessions))
	messageIDs := map[string]bool{}
	for i, sess := range d.Sessions {
		if sess == nil || sess.ID == "" {
			return fmt.Errorf("session %d invalid", i)
		}
		if sessionIDs[sess.ID] {
			return fmt.Errorf("duplicate session id %q", sess.ID)
		}
		sessionIDs[sess.ID] = true
		if sess.ContactID == "" || !contactIDs[sess.ContactID] {
			return fmt.Errorf("session %q references missing contact %q", sess.ID, sess.ContactID)
		}
		for j, m := range sess.Messages {
			if m == nil || m.ID == "" {
				return fmt.Errorf("session %q message %d invalid", sess.ID, j)
			}
			if messageIDs[m.ID] {
				return fmt.Errorf("duplicate message id %q", m.ID)
			}
			messageIDs[m.ID] = true
		}
	}
	for _, required := range []string{SessionMioMain, SessionBotMain, SessionCoord, SessionDev, SessionReview} {
		if !sessionIDs[required] {
			return fmt.Errorf("missing required session %q", required)
		}
	}
	if len(d.Tasks) == 0 {
		return errors.New("tasks empty")
	}
	taskIDs := make(map[string]bool, len(d.Tasks))
	for i, task := range d.Tasks {
		if task == nil || task.ID == "" {
			return fmt.Errorf("task %d invalid", i)
		}
		if taskIDs[task.ID] {
			return fmt.Errorf("duplicate task id %q", task.ID)
		}
		taskIDs[task.ID] = true
		if task.SessionID != "" && !sessionIDs[task.SessionID] {
			return fmt.Errorf("task %q references missing session %q", task.ID, task.SessionID)
		}
	}
	approvalIDs := make(map[string]bool, len(d.Approvals))
	for i, ap := range d.Approvals {
		if ap == nil || ap.ID == "" {
			return fmt.Errorf("approval %d invalid", i)
		}
		if approvalIDs[ap.ID] {
			return fmt.Errorf("duplicate approval id %q", ap.ID)
		}
		approvalIDs[ap.ID] = true
	}
	historyIDs := map[string]bool{}
	for i, e := range d.History {
		if e.ID == "" {
			return fmt.Errorf("history entry %d has no id", i)
		}
		if historyIDs[e.ID] {
			return fmt.Errorf("duplicate history id %q", e.ID)
		}
		historyIDs[e.ID] = true
	}
	for i, e := range d.archived {
		if e.ID == "" {
			return fmt.Errorf("archived history entry %d has no id", i)
		}
		if historyIDs[e.ID] {
			return fmt.Errorf("duplicate history id %q", e.ID)
		}
		historyIDs[e.ID] = true
	}
	snapshotVersions := make(map[string]bool, len(d.Update.Snapshots))
	for i, snap := range d.Update.Snapshots {
		if snap == nil || snap.Version == "" {
			return fmt.Errorf("snapshot %d invalid", i)
		}
		if snapshotVersions[snap.Version] {
			return fmt.Errorf("duplicate snapshot version %q", snap.Version)
		}
		snapshotVersions[snap.Version] = true
	}
	return nil
}

// normalizeWorkspaceDemo 把已通过结构校验的持久化状态修整到可安全渲染的
// 范围，并终止上次退出时尚未完成的模拟流，避免重启后一直显示生成中。
func normalizeWorkspaceDemo(d *Demo) {
	// #129 fills missing profiles, roles, parent links and stable number
	// cursors for data saved before the project model existed.
	d.NormalizeProjectState()
	// #131 fills missing update flow state and turns interrupted simulations into
	// clearly retryable failures after reload.
	d.NormalizeUpdateFlow()
	if !validNav(d.Nav) {
		d.Nav = NavChat
	}
	if !validBoardFilter(d.BoardFilter) {
		d.BoardFilter = FilterAll
	}
	if d.HistoryScope != HistoryScopeCurrentBot && d.HistoryScope != HistoryScopeAll {
		d.HistoryScope = HistoryScopeCurrentBot
	}
	if d.BoardPage < 1 {
		d.BoardPage = 1
	}
	if d.HistoryPage < 1 {
		d.HistoryPage = 1
	}
	// 页码按现有筛选/查询夹紧，与页面使用的派生视图一致。
	d.BoardPage = d.BoardView().Page
	d.HistoryPage = d.HistoryView().Page

	if d.SessionID == "" || d.Session(d.SessionID) == nil {
		if d.Session(SessionMioMain) != nil {
			d.SessionID = SessionMioMain
		} else if len(d.Sessions) > 0 {
			d.SessionID = d.Sessions[0].ID
		} else {
			d.SessionID = ""
		}
	}
	if d.TaskID != "" {
		id := normalizeTaskID(d.TaskID)
		if d.Task(id) != nil {
			d.TaskID = id
		} else {
			d.TaskID = ""
		}
	}

	maxMsg := d.nextMsg
	if maxMsg < 0 {
		maxMsg = 0
	}
	for _, s := range d.Sessions {
		if s == nil {
			continue
		}
		if s.PaneTab != "" && !validPaneTab(s.PaneTab) {
			s.PaneTab = ""
		}
		stoppedStream := false
		for _, m := range s.Messages {
			if m == nil {
				continue
			}
			if m.Streaming {
				m.Streaming = false
				m.Stopped = true
				stoppedStream = true
			}
			if n, ok := parseWorkspaceMsgNumber(m.ID); ok && n > maxMsg {
				maxMsg = n
			}
		}
		if stoppedStream {
			// 只有确实保存了未完成流式消息时才复位生成中，避免把定稿
			// 02 或其他阶段新增角色默认的停止按钮态误判为挂死的流。
			s.Running = false
		}
	}
	d.nextMsg = maxMsg
}

func parseWorkspaceMsgNumber(id string) (int, bool) {
	if !strings.HasPrefix(id, "msg-") {
		return 0, false
	}
	n, err := strconv.Atoi(strings.TrimPrefix(id, "msg-"))
	if err != nil || n <= 0 {
		return 0, false
	}
	return n, true
}

func quarantineWorkspaceFile(path string) (string, error) {
	if path == "" {
		return "", nil
	}
	info, err := os.Stat(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", nil
		}
		return "", err
	}
	if info.IsDir() {
		return "", fmt.Errorf("workspace path %s is a directory", path)
	}
	backup, err := nextWorkspaceBackupPath(path)
	if err != nil {
		return "", err
	}
	if err := os.Rename(path, backup); err != nil {
		return "", err
	}
	return backup, nil
}

func nextWorkspaceBackupPath(path string) (string, error) {
	base := path + ".bak"
	if _, err := os.Lstat(base); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return base, nil
		}
		return "", err
	}
	for i := 2; i < 10000; i++ {
		p := fmt.Sprintf("%s.bak.%d", path, i)
		_, err := os.Lstat(p)
		if err == nil {
			continue
		}
		if errors.Is(err, os.ErrNotExist) {
			return p, nil
		}
		return "", err
	}
	return "", fmt.Errorf("workspace: too many backups for %s", path)
}

// flushWorkspaceOnExit is the synchronous exit hook used by OnClose,
// OnWillQuit and OnQuit. It flushes even inside the 250ms debounce window;
// a read-only store reports ErrWorkspaceReadOnly and leaves the file untouched.
func flushWorkspaceOnExit(a *App) error {
	if st := workspaceStoreIfPresent(a); st != nil {
		return st.Flush()
	}
	return nil
}

// workspaceRestoredPage maps a restored Demo selection to the page an ordinary
// launch opens when -page was not given. It maps by session identity, never by
// PaneTab: #127 reads the active session's PaneTab for the right card, and
// history must not fall into the page 17 offline scenario.
func workspaceRestoredPage(a *App) int {
	if a == nil {
		return defaultPage
	}
	d := a.Demo()
	if d == nil {
		return defaultPage
	}
	if d.TaskID != "" && d.Nav == NavBoard {
		return 11
	}
	switch d.Nav {
	case NavBoard:
		return 4
	case NavSchedule:
		return 6
	case NavMemory:
		return 13
	case NavUpdate:
		return 14
	case NavSettings:
		return 7
	}
	sess := d.Session(d.SessionID)
	if sess == nil {
		return defaultPage
	}
	switch sess.ID {
	case SessionMioMain:
		return 1
	case SessionCoord:
		return 2
	case SessionReview:
		return 3
	case SessionDev:
		return 10
	case SessionBotMain:
		return 5
	}
	switch sess.Kind {
	case SessionKindMio:
		return 1
	case SessionKindCoord:
		return 2
	case SessionKindReview:
		return 3
	case SessionKindDev:
		return 10
	case SessionKindBot, SessionKindListener:
		return 5
	}
	return defaultPage
}

// openRestoredWorkspacePage routes to the restored page directly, bypassing
// startAt and any page-sample synchronization it triggers. Demo selection,
// drafts and per-session PaneTab stay as restored.
func openRestoredWorkspacePage(a *App) {
	if a == nil {
		return
	}
	page := workspaceRestoredPage(a)
	if !a.validTarget(page) {
		page = defaultPage
	}
	a.palette.Set(false)
	a.page.Set(page)
}

// writeWorkspaceFile 在同一目录写临时文件、Sync 后原子改名替换目标，避免
// 半截文件。失败时清理临时文件，原目标保持不变。
func writeWorkspaceFile(path string, data []byte) error {
	dir := filepath.Dir(path)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	tmp, err := os.CreateTemp(dir, "."+filepath.Base(path)+".*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
	}
	if _, err := tmp.Write(data); err != nil {
		cleanup()
		return err
	}
	if err := tmp.Sync(); err != nil {
		cleanup()
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	_ = os.Chmod(tmpName, 0o600)
	if err := os.Rename(tmpName, path); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	return nil
}
