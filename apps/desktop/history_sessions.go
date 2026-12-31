package main

// 历史条目与会话的稳定关联（#139）。
//
// 一期 144 条模拟历史（当前 Bot 128 条 + Mio 16 条）中只有前 3 条显式关联
// 到固定示例会话，其余条目的 SessionID 为空。本文件按原始条目懒建立独立
// 会话并把新会话 ID 写回原条目的 SessionID，不把原始条目映射到任何固定
// 会话（mio-main/bot-main/coord/dev/review），也不把已删除会话的 ID 回收给
// 其他条目。已显式关联的 h-001/h-002/h-003 继续沿用原会话，避免破坏一期回归。
//
// 用户新建的会话生成一条稳定历史条目 hc-<sessionID>，因此新建会话也能被
// 历史搜索、分页和打开入口找到，并且改名、归档、恢复、删除都围绕同一个
// 稳定 Session.ID 联动。所有状态只存在 Demo 内存/本地演示存储中，不读取
// 真实文件、会话、网络或服务。

import (
	"errors"
	"fmt"
	"strings"
)

const (
	sessionHistoryPrefix   = "hc-"
	historySessionFallback = "Claude Sonnet 4"
	historyEffortFallback  = "中"
)

// SessionHistoryEntryID 返回用户新建会话自动生成的历史条目 ID。
func SessionHistoryEntryID(sessionID string) string {
	return sessionHistoryPrefix + strings.TrimSpace(sessionID)
}

// historyRoleForEntry 根据模拟历史标题推断会话角色；只用于演示展示与
// 模型/档位默认值，不改变原始历史条目的 ID 或文本。
func historyRoleForEntry(e HistoryEntry) string {
	title := strings.TrimSpace(e.Title)
	switch {
	case strings.HasPrefix(title, "独立审查"):
		return RoleReviewer
	case strings.HasPrefix(title, "统筹"):
		return RolePlanner
	case strings.HasPrefix(title, "开发"):
		return RoleExecutor
	case strings.HasPrefix(title, "监听"):
		return RoleListener
	}
	return RoleExecutor
}

func historyEntryAuthor(contactID string) string {
	if contactID == ContactMioID {
		return "Mio"
	}
	return "RoamBlocks 工程 Bot"
}

// chatAuthorName 以会话所属联系人决定模拟回复的署名，不按页面固定映射。
func chatAuthorName(d *Demo, s *Session) string {
	if s == nil {
		return "RoamBlocks 工程 Bot"
	}
	if s.ContactID == ContactMioID {
		return "Mio"
	}
	if d != nil {
		if c := d.Contact(s.ContactID); c != nil && strings.TrimSpace(c.Name) != "" {
			return c.Name
		}
	}
	if s.Kind == SessionKindMio {
		return "Mio"
	}
	return "RoamBlocks 工程 Bot"
}

// historyEntryByID 返回指向 Demo.History 中条目的指针；找不到返回 nil。
func (d *Demo) historyEntryByID(entryID string) *HistoryEntry {
	if d == nil {
		return nil
	}
	for i := range d.History {
		if d.History[i].ID == entryID {
			return &d.History[i]
		}
	}
	return nil
}

// EnsureHistorySession 为一条历史记录准备可继续对话的会话，返回会话和
// 是否本次新建。已有关联且可见时直接复用；归档会话返回错误且不改状态。
func (d *Demo) EnsureHistorySession(entryID string) (*Session, bool, error) {
	if d == nil {
		return nil, false, errors.New("演示状态不可用")
	}
	entryID = strings.TrimSpace(entryID)
	if entryID == "" {
		return nil, false, errors.New("历史条目不存在")
	}
	entry := d.historyEntryByID(entryID)
	if entry == nil {
		return nil, false, errors.New("历史条目不存在")
	}
	if sid := strings.TrimSpace(entry.SessionID); sid != "" {
		if existing := d.Session(sid); existing != nil {
			if existing.Archived || sessionProjectArchived(d, existing) {
				return nil, false, errors.New("会话已归档，不能打开")
			}
			return existing, false, nil
		}
		// 悬空关联（例如被删除的会话）清掉，再按原始条目 ID 恢复稳定关联。
		entry.SessionID = ""
	}

	contactID := strings.TrimSpace(entry.ContactID)
	if contactID == "" {
		contactID = ContactBotID
	}
	contact := d.Contact(contactID)
	if contact == nil {
		// 明确的所属联系人缺失时绝不兜底到默认项目 Bot，避免跨项目串话。
		// 只有原本未填 ContactID 的旧条目才归到默认项目 Bot。
		if strings.TrimSpace(entry.ContactID) != "" {
			return nil, false, fmt.Errorf("历史条目所属联系人 %q 不存在，不能打开", contactID)
		}
		contactID = ContactBotID
		contact = d.Contact(contactID)
		if contact == nil {
			return nil, false, errors.New("缺少默认项目 Bot 联系人")
		}
	}
	if contact.Kind == ContactKindBot && d.ProjectArchived(contactID) {
		return nil, false, errors.New("项目已归档，不能打开会话")
	}

	// 每个原始历史条目都分配新的稳定 Session.ID；删除后的 ID 绝不回收给
	// 其他条目或重新打开的同一条目复用。
	id := d.nextSessionID()

	role := historyRoleForEntry(*entry)
	if contact != nil && contact.Kind == ContactKindMio && role == RolePlanner {
		// Mio 历史条目没有项目角色配置，仍使用独立会话，不映射到 mio-main。
		role = RoleExecutor
	}
	kind := kindForRole(role)
	if kind == "" {
		kind = SessionKindDev
		role = RoleExecutor
	}
	model := historySessionFallback
	effort := historyEffortFallback
	if contact != nil && contact.Kind == ContactKindBot {
		if rc, ok := d.ProjectRole(contactID, role); ok {
			if strings.TrimSpace(rc.Model) != "" {
				model = rc.Model
			}
			if strings.TrimSpace(rc.Effort) != "" {
				effort = EffortLabel(rc.Effort)
			}
		}
	}
	title := strings.TrimSpace(entry.Title)
	if title == "" {
		title = "历史会话"
	}
	text := strings.TrimSpace(entry.Desc)
	if text == "" {
		text = title
	}
	msg := &Message{
		ID:     d.nextMessageID(),
		Origin: OriginSeed,
		Author: historyEntryAuthor(contactID),
		Time:   entry.Time,
		Blocks: []Block{prose(text)},
	}
	sess := &Session{
		ID:          id,
		ContactID:   contactID,
		Kind:        kind,
		Role:        role,
		Title:       title,
		RoleLabel:   roleSessionLabels[role],
		Model:       model,
		Effort:      effort,
		Placeholder: "发消息，@ 或 /",
		Messages:    []*Message{msg},
	}
	d.Sessions = append(d.Sessions, sess)
	entry.SessionID = id
	d.bump()
	return sess, true, nil
}
