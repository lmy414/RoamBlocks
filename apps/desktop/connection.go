package main

// 工作台共享模拟连接状态与发送请求去重（#138）。
//
// 断线和重连由本模块统一维护，所有模拟会话（mio-main / bot-main / coord /
// dev / review）与所有聊天页共用同一份状态：离线时各聊天都不能发送，但草稿、
// 附件和当前现场保留；重连可以按模拟开关失败一次，再重试恢复。切换右栏工具、
// 编辑历史筛选都不改变连接状态，也不会改掉用户当前的筛选。
//
// 发送请求用稳定请求标识记录，断线重试或重复点击发送只产生一条用户消息和
// 一条模拟回复；发送中途断线会中断流式输出并保留已输出内容，不会挂起或重复。
// 本模块只保存本地模拟值（连接状态、失败开关、请求标识与消息编号），不保存
// 真实凭据、终端输入或任何真实会话数据。
//
// 状态通过 #130 的 WorkspaceExtension（Key "connection"）在模块首次初始化时
// 注册一次，修改后调用 WorkspaceStore().Touch() 合并落盘；ResetWorkspace()
// 会恢复为默认在线状态并清空请求记录。

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
)

const (
	connectionLocalKey      = "connection.store"
	connectionExtKey        = "connection"
	connectionSchemaVersion = 1

	// 连接状态：在线可发送；离线等待重连；重连失败后可重试恢复。
	connectionOnline  = "online"
	connectionOffline = "offline"
	connectionFailed  = "failed"

	// 发送请求在本次演示中的阶段。
	connectionReqPending     = "pending"
	connectionReqSent        = "sent"
	connectionReqInterrupted = "interrupted"
)

// connectionRequest 是一次本地模拟发送请求的去重记录。Signature 只保存
// 会话、正文与附件名的摘要，不额外复制草稿原文。
type connectionRequest struct {
	ID        string `json:"id"`
	SessionID string `json:"sessionId"`
	Signature string `json:"signature"`
	Status    string `json:"status"` // pending | sent | interrupted
	UserMsgID string `json:"userMsgId,omitempty"`
	ReplyID   string `json:"replyMsgId,omitempty"`
}

type connectionSnapshot struct {
	Version     int                  `json:"version"`
	State       string               `json:"state"`
	FailNext    bool                 `json:"failNext,omitempty"`
	Seeded      bool                 `json:"seeded,omitempty"`
	NextRequest int                  `json:"nextRequest"`
	Requests    []*connectionRequest `json:"requests,omitempty"`
}

// ConnectionStore 是一个 App 内共享的模拟连接与发送去重状态。
type ConnectionStore struct {
	app     *App
	version *ui.Signal[uint64]
	offline *ui.Signal[bool]

	State       string
	FailNext    bool // 下次重连模拟失败一次，重试即恢复
	Seeded      bool // 页面 17 首次进入的离线示例是否已播放，或用户已手动切换
	NextRequest int
	Requests    []*connectionRequest

	loaded       bool
	initializing bool
	loadErr      error
}

// connectionStoreFor 返回当前 App 唯一的连接状态；首次调用时创建默认在线
// 状态并注册一次工作台扩展（不在每次绘制时重复注册）。
func connectionStoreFor(a *App) *ConnectionStore {
	if a == nil {
		return newConnectionStore(nil)
	}
	return a.Local(connectionLocalKey, func() any { return newConnectionStore(a) }).(*ConnectionStore)
}

func newConnectionStore(a *App) *ConnectionStore {
	c := &ConnectionStore{
		app:     a,
		version: ui.NewSignal(uint64(0)),
		offline: ui.NewSignal(false),
	}
	c.initializing = true
	c.applyDefaults()
	if a != nil {
		err := a.RegisterWorkspaceExtension(WorkspaceExtension{
			Key: connectionExtKey,
			Save: func() (any, error) {
				return c.snapshot(), nil
			},
			Load: func(raw json.RawMessage) error {
				return c.restore(raw)
			},
			Reset: func() {
				c.resetDefaults()
			},
		})
		if err != nil {
			c.loadErr = err
		}
	}
	c.initializing = false
	return c
}

func (c *ConnectionStore) applyDefaults() {
	c.State = connectionOnline
	c.FailNext = false
	c.Seeded = false
	c.NextRequest = 1
	c.Requests = nil
}

func (c *ConnectionStore) resetDefaults() {
	c.applyDefaults()
	c.loaded = false
	if c.offline.Peek() {
		c.offline.Set(false)
	}
	if !c.initializing {
		c.version.Set(c.version.Peek() + 1)
	}
}

// Version 订阅连接状态和失败开关的变化。
func (c *ConnectionStore) Version() *ui.Signal[uint64] { return c.version }

// OfflineSignal 是共享的不可发送信号：离线、重连失败都为 true。
func (c *ConnectionStore) OfflineSignal() *ui.Signal[bool] { return c.offline }

// Online 表示当前连接可以发送。
func (c *ConnectionStore) Online() bool { return c.State == connectionOnline }

// Offline 表示当前不可发送（离线或重连失败）。
func (c *ConnectionStore) Offline() bool { return !c.Online() }

// Touch 通知工作台存储状态已改动。
func (c *ConnectionStore) Touch() {
	if c == nil || c.app == nil || c.initializing {
		return
	}
	_ = c.app.WorkspaceStore().Touch()
}

func (c *ConnectionStore) publish(touch bool) {
	offline := c.State != connectionOnline
	if c.offline.Peek() != offline {
		c.offline.Set(offline)
	}
	if !c.initializing {
		c.version.Set(c.version.Peek() + 1)
	}
	if touch {
		c.Touch()
	}
}

// SeedOfflineOnce 在页面 17 首次进入时把共享状态置为离线，保留 v12 的
// 离线示例；用户手动切换过连接或存档恢复后不会再次覆盖。
func (c *ConnectionStore) SeedOfflineOnce() {
	if c.Seeded {
		return
	}
	c.Seeded = true
	changed := false
	if c.State == connectionOnline {
		c.State = connectionOffline
		changed = true
	}
	if changed {
		c.interruptStreams()
	}
	c.publish(true)
}

// SimulateOffline 模拟全局断线：所有会话共享同一离线状态，正在生成的
// 模拟回复中断并保留已输出内容，草稿与附件不动。
func (c *ConnectionStore) SimulateOffline() bool {
	c.Seeded = true
	if c.State == connectionOffline {
		c.Touch()
		return false
	}
	c.State = connectionOffline
	c.interruptStreams()
	c.publish(true)
	return true
}

// ForceOnline 直接恢复在线（用于测试或显式重新连接，不消费失败开关）。
func (c *ConnectionStore) ForceOnline() bool {
	if c.State == connectionOnline {
		return false
	}
	c.State = connectionOnline
	c.reconcile()
	c.publish(true)
	return true
}

// SetFailNext 设置下一次模拟重连是否失败一次；失败后开关自动清除，
// 再点重试即可恢复在线。
func (c *ConnectionStore) SetFailNext(fail bool) {
	if c.FailNext == fail {
		return
	}
	c.FailNext = fail
	c.publish(true)
}

// Reconnect 模拟一次重连：在线时重复调用无副作用；FailNext 为真时
// 转入失败状态并消耗开关，否则恢复在线并读回当前状态。
func (c *ConnectionStore) Reconnect() bool {
	if c.State == connectionOnline {
		return true
	}
	c.Seeded = true
	if c.FailNext {
		c.FailNext = false
		c.State = connectionFailed
		c.publish(true)
		return false
	}
	c.State = connectionOnline
	c.reconcile()
	c.publish(true)
	return true
}

// reconcile 在重连成功后核对正在进行的请求与消息状态：已经不再流式的
// 回复标为中断，保留现场等待用户重试；不会自动重发或重复追加消息。
func (c *ConnectionStore) reconcile() {
	if c.app == nil {
		return
	}
	d := c.app.Demo()
	changed := false
	for _, r := range c.Requests {
		if r == nil || r.Status != connectionReqSent {
			continue
		}
		sess := d.Session(r.SessionID)
		if sess == nil {
			continue
		}
		m := connectionFindMessage(sess, r.ReplyID)
		if m == nil || !m.Streaming {
			r.Status = connectionReqInterrupted
			changed = true
		}
	}
	if changed {
		c.Touch()
	}
}

// interruptStreams 在断线时中断所有聊天页正在生成的模拟回复：取消计时器、
// 保留已追加文本并标记连接中断；不修改草稿、附件或其他会话消息。
func (c *ConnectionStore) interruptStreams() {
	if c.app == nil || c.app.locals == nil {
		return
	}
	for key, value := range c.app.locals {
		if !strings.HasPrefix(key, "composer/") {
			continue
		}
		conv, ok := value.(*composerConv)
		if !ok || conv == nil || conv.stream == nil {
			continue
		}
		requestID := conv.stream.requestID
		conv.cancelStream()
		c.app.Demo().interruptGeneration(conv.session)
		if requestID != "" {
			c.markInterrupted(requestID)
		}
	}
}

// interruptGeneration 把会话当前流式回复标为连接中断并保留已输出内容。
// 只改本地演示消息状态，不追加任何消息。
func (d *Demo) interruptGeneration(sessionID string) bool {
	if d == nil {
		return false
	}
	s := d.Session(sessionID)
	if s == nil {
		return false
	}
	changed := false
	if s.Running {
		s.Running = false
		changed = true
	}
	for _, m := range s.Messages {
		if m != nil && m.Streaming {
			m.Streaming = false
			m.Stopped = true
			m.Interrupted = true
			changed = true
		}
	}
	if changed {
		d.bump()
	}
	return changed
}

func (c *ConnectionStore) markInterrupted(id string) {
	for _, r := range c.Requests {
		if r != nil && r.ID == id {
			if r.Status != connectionReqInterrupted {
				r.Status = connectionReqInterrupted
				c.Touch()
			}
			return
		}
	}
}

// connectionSendSignature 把一次发送的会话、正文与附件名折算成稳定摘要，
// 用于同一次请求的重连去重。
func connectionSendSignature(sessionID, text string, attachments []string) string {
	h := sha256.New()
	h.Write([]byte(sessionID))
	h.Write([]byte{0})
	h.Write([]byte(strings.TrimSpace(text)))
	for _, name := range attachments {
		h.Write([]byte{0})
		h.Write([]byte(name))
	}
	return hex.EncodeToString(h.Sum(nil))
}

// RequestForDraft 返回当前草稿对应的发送请求：只有尚未送达的 pending
// （离线或重连失败时拦下的同一次发送）与仍在生成中的 sent 会按同一会话
// 同一摘要复用，保证重复点击与断线重发去重；中断和已结束的请求不复用，
// 用户之后重新输入相同文本会作为新的发送。草稿变化时只淘汰旧草稿尚未发送的
// pending 请求，保留同会话的 interrupted 请求供原中断消息重试。
func (c *ConnectionStore) RequestForDraft(sessionID, signature string) *connectionRequest {
	for _, r := range c.Requests {
		if r != nil && r.SessionID == sessionID && r.Signature == signature &&
			(r.Status == connectionReqPending || r.Status == connectionReqSent) {
			return r
		}
	}
	kept := c.Requests[:0]
	for _, r := range c.Requests {
		if r == nil {
			continue
		}
		if r.SessionID == sessionID && r.Status == connectionReqPending {
			continue
		}
		kept = append(kept, r)
	}
	c.Requests = kept
	if c.NextRequest < 1 {
		c.NextRequest = 1
	}
	r := &connectionRequest{
		ID:        fmt.Sprintf("req-%d", c.NextRequest),
		SessionID: sessionID,
		Signature: signature,
		Status:    connectionReqPending,
	}
	c.NextRequest++
	c.Requests = append(c.Requests, r)
	c.trimRequests()
	return r
}

func (c *ConnectionStore) trimRequests() {
	if len(c.Requests) <= 64 {
		return
	}
	c.Requests = c.Requests[len(c.Requests)-64:]
}

// RequestByID 返回请求记录，供发送流程和测试核对去重结果。
func (c *ConnectionStore) RequestByID(id string) *connectionRequest {
	for _, r := range c.Requests {
		if r != nil && r.ID == id {
			return r
		}
	}
	return nil
}

// CompleteRequest 在回复正常结束或用户主动停止后关闭请求记录。
func (c *ConnectionStore) CompleteRequest(id string) {
	if id == "" {
		return
	}
	removed := false
	kept := c.Requests[:0]
	for _, r := range c.Requests {
		if r == nil {
			continue
		}
		if r.ID == id {
			removed = true
			continue
		}
		kept = append(kept, r)
	}
	if removed {
		c.Requests = kept
		c.Touch()
	}
}

func connectionFindMessage(sess *Session, id string) *Message {
	if sess == nil || id == "" {
		return nil
	}
	for _, m := range sess.Messages {
		if m != nil && m.ID == id {
			return m
		}
	}
	return nil
}

// connectionRecordUserMessage 记录已送达的用户消息编号；同一请求再次调用
// 直接返回已有编号，不重复追加。
func (c *ConnectionStore) connectionRecordUserMessage(req *connectionRequest, id string) {
	if req == nil || id == "" {
		return
	}
	if req.UserMsgID == "" {
		req.UserMsgID = id
		c.Touch()
	}
}

// connectionRecordReply 记录该请求触发的模拟回复编号。
func (c *ConnectionStore) connectionRecordReply(req *connectionRequest, id string) {
	if req == nil || id == "" {
		return
	}
	if req.ReplyID == "" {
		req.ReplyID = id
		req.Status = connectionReqSent
		c.Touch()
	}
}

// InterruptedRequestForSession 返回该会话最近一条因断线中断的请求；
// 仅供没有具体消息的旧重试入口使用，页面上的消息重试按回复编号匹配。
func (c *ConnectionStore) InterruptedRequestForSession(sessionID string) *connectionRequest {
	var found *connectionRequest
	for _, r := range c.Requests {
		if r != nil && r.SessionID == sessionID && r.Status == connectionReqInterrupted {
			found = r
		}
	}
	return found
}

// InterruptedRequestForReply 返回该会话中正好对应这条中断回复的请求；
// 多条中断消息并存时，旧消息的重试按钮不会误消耗另一条中断请求。
func (c *ConnectionStore) InterruptedRequestForReply(sessionID, replyID string) *connectionRequest {
	if replyID == "" {
		return nil
	}
	for _, r := range c.Requests {
		if r != nil && r.SessionID == sessionID && r.Status == connectionReqInterrupted && r.ReplyID == replyID {
			return r
		}
	}
	return nil
}

// connectionBindRetry 把中断请求绑定到新的模拟回复，便于成功或再次断线时
// 继续沿用同一请求标识。
func (c *ConnectionStore) connectionBindRetry(req *connectionRequest, replyID string) {
	if req == nil || replyID == "" {
		return
	}
	req.ReplyID = replyID
	req.Status = connectionReqSent
	c.Touch()
}

func (c *ConnectionStore) snapshot() connectionSnapshot {
	snap := connectionSnapshot{
		Version:     connectionSchemaVersion,
		State:       c.State,
		FailNext:    c.FailNext,
		Seeded:      c.Seeded,
		NextRequest: c.NextRequest,
	}
	for _, r := range c.Requests {
		if r == nil || r.ID == "" || r.SessionID == "" {
			continue
		}
		cp := *r
		snap.Requests = append(snap.Requests, &cp)
	}
	return snap
}

func validConnectionRequestStatus(status string) bool {
	switch status {
	case connectionReqPending, connectionReqSent, connectionReqInterrupted:
		return true
	}
	return false
}

func (c *ConnectionStore) restore(raw json.RawMessage) error {
	var snap connectionSnapshot
	if err := json.Unmarshal(raw, &snap); err != nil {
		return fmt.Errorf("connection: decode: %w", err)
	}
	if snap.Version != connectionSchemaVersion {
		return fmt.Errorf("connection: unsupported version %d", snap.Version)
	}
	switch snap.State {
	case connectionOnline, connectionOffline, connectionFailed:
	default:
		return fmt.Errorf("connection: invalid state %q", snap.State)
	}
	if snap.NextRequest < 1 {
		snap.NextRequest = 1
	}
	seen := map[string]bool{}
	for _, r := range snap.Requests {
		if r == nil || strings.TrimSpace(r.ID) == "" || strings.TrimSpace(r.SessionID) == "" {
			return errors.New("connection: invalid request record")
		}
		if !validConnectionRequestStatus(r.Status) {
			return fmt.Errorf("connection: invalid request status %q", r.Status)
		}
		if seen[r.ID] {
			return fmt.Errorf("connection: duplicate request id %q", r.ID)
		}
		seen[r.ID] = true
	}
	c.State = snap.State
	c.FailNext = snap.FailNext
	c.Seeded = snap.Seeded
	c.NextRequest = snap.NextRequest
	c.Requests = snap.Requests
	c.loaded = true
	c.publish(false)
	return nil
}

// ---------------------------------------------------------------------------
// App / composer 共用连接入口

func connectionSimulateOffline(a *App) {
	connectionStoreFor(a).SimulateOffline()
}

func connectionReconnect(a *App) bool {
	return connectionStoreFor(a).Reconnect()
}

func connectionSetFailNext(a *App, fail bool) {
	connectionStoreFor(a).SetFailNext(fail)
}

func connectionOnlineNow(a *App) bool {
	return connectionStoreFor(a).Online()
}
