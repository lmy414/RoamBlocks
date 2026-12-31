package main

// 本地模拟计划的 Cron 解析与下次时间计算。
// 只支持标准 5 段（分 时 日 月 周），不访问系统时钟或启动定时器。
// 周期计划的“当前时间”来自 ScheduleStore.Now（本地模拟时钟）。

import (
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
)

// scheduleZone 固定为东八区，避免测试与显示依赖本机时区。
var scheduleZone = time.FixedZone("CST", 8*60*60)

type cronField struct {
	values []int
	set    map[int]bool
	all    bool
}

type cronSpec struct {
	minute cronField
	hour   cronField
	dom    cronField
	month  cronField
	dow    cronField
}

// parseCron 解析 5 段 Cron 表达式，支持 *、数字、列表、范围和步长。
func parseCron(expr string) (*cronSpec, error) {
	fields := strings.Fields(strings.TrimSpace(expr))
	if len(fields) != 5 {
		return nil, errors.New("Cron 表达式需要 5 段：分 时 日 月 周")
	}
	minute, err := parseCronField(fields[0], 0, 59, false)
	if err != nil {
		return nil, fmt.Errorf("分钟段无效：%v", err)
	}
	hour, err := parseCronField(fields[1], 0, 23, false)
	if err != nil {
		return nil, fmt.Errorf("小时段无效：%v", err)
	}
	dom, err := parseCronField(fields[2], 1, 31, false)
	if err != nil {
		return nil, fmt.Errorf("日期段无效：%v", err)
	}
	month, err := parseCronField(fields[3], 1, 12, false)
	if err != nil {
		return nil, fmt.Errorf("月份段无效：%v", err)
	}
	dow, err := parseCronField(fields[4], 0, 7, true)
	if err != nil {
		return nil, fmt.Errorf("周段无效：%v", err)
	}
	return &cronSpec{minute: minute, hour: hour, dom: dom, month: month, dow: dow}, nil
}

func parseCronField(expr string, min, max int, wrapSunday bool) (cronField, error) {
	expr = strings.TrimSpace(expr)
	if expr == "" {
		return cronField{}, errors.New("为空")
	}
	out := cronField{set: map[int]bool{}}
	add := func(v int) error {
		if v < min || v > max {
			return fmt.Errorf("值 %d 超出 %d..%d", v, min, max)
		}
		if wrapSunday && v == 7 {
			v = 0
		}
		if !out.set[v] {
			out.set[v] = true
			out.values = append(out.values, v)
		}
		return nil
	}
	for _, part := range strings.Split(expr, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			return cronField{}, errors.New("存在空项")
		}
		base := part
		step := 1
		if i := strings.Index(part, "/"); i >= 0 {
			base = part[:i]
			n, err := strconv.Atoi(strings.TrimSpace(part[i+1:]))
			if err != nil || n <= 0 {
				return cronField{}, fmt.Errorf("步长无效：%q", part)
			}
			step = n
			if base != "*" && !strings.Contains(base, "-") {
				return cronField{}, fmt.Errorf("单值不支持步长：%q，请使用 * 或范围", part)
			}
		}
		switch {
		case base == "*":
			if step == 1 && len(strings.Split(expr, ",")) == 1 && !strings.Contains(expr, "/") {
				out.all = true
			}
			for v := min; v <= max; v += step {
				if err := add(v); err != nil {
					return cronField{}, err
				}
			}
		case strings.Contains(base, "-"):
			ends := strings.SplitN(base, "-", 2)
			start, err1 := strconv.Atoi(strings.TrimSpace(ends[0]))
			end, err2 := strconv.Atoi(strings.TrimSpace(ends[1]))
			if err1 != nil || err2 != nil || start > end {
				return cronField{}, fmt.Errorf("范围无效：%q", base)
			}
			if start < min || start > max || end < min || end > max {
				return cronField{}, fmt.Errorf("范围 %d-%d 超出 %d..%d", start, end, min, max)
			}
			for v := start; v <= end; v += step {
				if err := add(v); err != nil {
					return cronField{}, err
				}
			}
		default:
			v, err := strconv.Atoi(base)
			if err != nil {
				return cronField{}, fmt.Errorf("无效值：%q", base)
			}
			if err := add(v); err != nil {
				return cronField{}, err
			}
		}
	}
	sort.Ints(out.values)
	return out, nil
}

func (f cronField) match(v int) bool { return f.set[v] }

// nextCronAfter 返回严格晚于 after 的下一次匹配时间。
func nextCronAfter(spec *cronSpec, after time.Time) (time.Time, bool) {
	a := after.In(scheduleZone)
	start := time.Date(a.Year(), a.Month(), a.Day(), 0, 0, 0, 0, scheduleZone)
	const maxDays = 366 * 5
	for offset := 0; offset <= maxDays; offset++ {
		day := start.AddDate(0, 0, offset)
		if !spec.month.match(int(day.Month())) {
			continue
		}
		domOK := spec.dom.match(day.Day())
		dowOK := spec.dow.match(int(day.Weekday()))
		var dayOK bool
		switch {
		case spec.dom.all && spec.dow.all:
			dayOK = true
		case spec.dom.all:
			dayOK = dowOK
		case spec.dow.all:
			dayOK = domOK
		default:
			dayOK = domOK || dowOK
		}
		if !dayOK {
			continue
		}
		for _, h := range spec.hour.values {
			for _, m := range spec.minute.values {
				t := time.Date(day.Year(), day.Month(), day.Day(), h, m, 0, 0, scheduleZone)
				if t.After(a) {
					return t, true
				}
			}
		}
	}
	return time.Time{}, false
}

func nextCronAfterExpr(expr string, after time.Time) (time.Time, bool) {
	spec, err := parseCron(expr)
	if err != nil {
		return time.Time{}, false
	}
	return nextCronAfter(spec, after)
}

// parseScheduleTime 解析用户输入的本地模拟时间（YYYY-MM-DD HH:MM）。
func parseScheduleTime(s string) (time.Time, error) {
	t, err := time.ParseInLocation("2006-01-02 15:04", strings.TrimSpace(s), scheduleZone)
	if err != nil {
		return time.Time{}, errors.New("时间格式应为 YYYY-MM-DD HH:MM，例如 2026-12-31 10:00")
	}
	return t, nil
}

func formatScheduleTimeInput(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.In(scheduleZone).Format("2006-01-02 15:04")
}

func formatScheduleClock(t time.Time) string {
	return t.In(scheduleZone).Format("01-02 15:04")
}

var scheduleWeekdays = [...]string{"日", "一", "二", "三", "四", "五", "六"}

// formatScheduleLabel 把模拟时间显示为相对标签（今天/昨天/明天/上周X/日期）。
func formatScheduleLabel(t, now time.Time) string {
	if t.IsZero() {
		return ""
	}
	t = t.In(scheduleZone)
	now = now.In(scheduleZone)
	td := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, scheduleZone)
	nd := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, scheduleZone)
	days := int(td.Sub(nd) / (24 * time.Hour))
	hm := t.Format("15:04")
	switch {
	case days == 0:
		return "今天 " + hm
	case days == -1:
		return "昨天 " + hm
	case days == 1:
		return "明天 " + hm
	case days < -1:
		ws := nd.AddDate(0, 0, -((int(nd.Weekday()) + 6) % 7))
		wd := scheduleWeekdays[int(t.Weekday())]
		if !td.Before(ws) && td.Before(nd) {
			return "周" + wd
		}
		if !td.Before(ws.AddDate(0, 0, -7)) && td.Before(ws) {
			return "上周" + wd
		}
		return fmt.Sprintf("%d月%d日", int(t.Month()), t.Day())
	default:
		if days <= 7 {
			return "周" + scheduleWeekdays[int(t.Weekday())] + " " + hm
		}
		return fmt.Sprintf("%d月%d日 %s", int(t.Month()), t.Day(), hm)
	}
}
