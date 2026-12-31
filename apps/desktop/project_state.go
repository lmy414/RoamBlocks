package main

// 身份与会话模型的恢复归一化（#129）。
//
// 持久化直接使用 encoding/json 保存 Demo 的导出字段（#130），不维护第二套存储格式。
// 从旧数据恢复后调用 NormalizeProjectState 可补齐缺失的项目资料、角色、目录列表、
// 稳定编号游标和当前会话；重复调用无副作用。

import (
	"strconv"
	"strings"
)

// NormalizeProjectState 补齐旧数据中缺失的项目资料、角色、目录列表、父会话关系、
// 编号游标与当前会话。它不改变已有合法值和草稿，也不递增 Revision。
func (d *Demo) NormalizeProjectState() {
	if d == nil {
		return
	}
	d.initProjectModel()
	d.NormalizeModelState()
	for _, c := range d.Contacts {
		if c == nil || c.Kind != ContactKindBot || c.Profile == nil {
			continue
		}
		c.Profile = normalizeProjectProfile(c.Profile, c.Profile.Dir)
	}
	if maxProject := maxProjectNumber(d.Contacts); d.NextProject <= maxProject {
		d.NextProject = maxProject + 1
	}
	if d.NextProject < 1 {
		d.NextProject = 1
	}
	if maxSession := maxSessionNumber(d.Sessions); d.NextSession <= maxSession {
		d.NextSession = maxSession + 1
	}
	if d.NextSession < 1 {
		d.NextSession = 1
	}
	if s := d.Session(d.SessionID); s == nil || s.Archived || sessionProjectArchived(d, s) {
		d.SessionID = d.fallbackActiveSessionID("")
	}
	if !validNav(d.Nav) {
		d.Nav = NavChat
	}
	if !validBoardFilter(d.BoardFilter) {
		d.BoardFilter = FilterAll
	}
	if d.BoardPage < 1 {
		d.BoardPage = 1
	}
	if d.HistoryScope != HistoryScopeCurrentBot && d.HistoryScope != HistoryScopeAll {
		d.HistoryScope = HistoryScopeCurrentBot
	}
	if d.HistoryPage < 1 {
		d.HistoryPage = 1
	}
}

func maxProjectNumber(contacts []*Contact) int {
	max := 0
	for _, c := range contacts {
		if c == nil || !strings.HasPrefix(c.ID, "project-") {
			continue
		}
		n, err := strconv.Atoi(strings.TrimPrefix(c.ID, "project-"))
		if err == nil && n > max {
			max = n
		}
	}
	return max
}

func maxSessionNumber(sessions []*Session) int {
	max := 0
	for _, s := range sessions {
		if s == nil || !strings.HasPrefix(s.ID, "session-") {
			continue
		}
		n, err := strconv.Atoi(strings.TrimPrefix(s.ID, "session-"))
		if err == nil && n > max {
			max = n
		}
	}
	return max
}
