// Package governor 提供通道域的核心稳定性与限额治理引擎：
//   - 定时维护/营业时段评估（支持每日/每周/一次性窗口、IANA 时区自动夏令时、跨午夜时段）；
//   - 滑动窗口自动熔断与半开探活器（纯整数与 decimal 精确计算，零 float64）；
//   - 按通道限额时区自动切日/切月的日/月累计限额管控（支持 Redis 原子累加与内存回退）。
package governor

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// 计划生效对象类型常量（与 t_channel_schedule.scope_type 严格对齐）。
const (
	ScheduleScopeChannel   int64 = 1 // 通道主表 t_channel
	ScheduleScopeAccount   int64 = 2 // 通道账户/MID t_channel_account
	ScheduleScopeProduct   int64 = 3 // 通道产品 t_channel_product
	ScheduleScopeRouteRule int64 = 4 // 路由规则 t_route_rule
)

// 窗口动作类型常量（与 t_channel_schedule.action_type 严格对齐）。
const (
	ScheduleActionSkip         int64 = 1 // 窗口内停用跳过/切备通道
	ScheduleActionDegrade      int64 = 2 // 窗口内降权至 TargetWeight
	ScheduleActionOnlyInWindow int64 = 3 // 仅窗口内生效（窗口外自动跳过）
)

// 周期类型常量（与 t_channel_schedule.schedule_type 严格对齐）。
const (
	ScheduleTypeDaily   int64 = 1 // 每日循环
	ScheduleTypeWeekly  int64 = 2 // 每周循环（1=周一..7=周日）
	ScheduleTypeOneTime int64 = 3 // 一次性 UTC 时间段
)

// ScheduleSpec 描述一条启用中的通道定时维护或营业窗口配置。
type ScheduleSpec struct {
	ScheduleCode string
	ScheduleName string
	ScopeType    int64
	ScopeID      int64
	ActionType   int64
	TargetWeight int64
	ScheduleType int64
	Timezone     string
	Weekdays     string // 周几生效（1=周一..7=周日，逗号分隔）
	StartTime    string // HH:mm（支持 StartTime > EndTime 跨午夜）
	EndTime      string // HH:mm
	StartAt      *time.Time
	EndAt        *time.Time
}

// ScheduleDecision 表示针对指定候选通道/账号/产品评估所有计划窗口后的最终裁决。
type ScheduleDecision struct {
	Blocked       bool     // true 表示当前时刻处于维护停用窗口或不在限定营业窗口内
	DegradeWeight *int64   // 非 nil 时表示当前处于降权窗口，需将候选权重覆写为此值
	MatchedCodes  []string // 命中的计划编码（便于日志与排错）
}

// ValidateScheduleSpec 校验计划窗口配置的合法性，防止非法时区或时间格式写入数据库。
func ValidateScheduleSpec(s ScheduleSpec) error {
	if s.ScopeType < ScheduleScopeChannel || s.ScopeType > ScheduleScopeRouteRule {
		return fmt.Errorf("governor: invalid schedule scope_type %d", s.ScopeType)
	}
	if s.ScopeID <= 0 {
		return fmt.Errorf("governor: schedule scope_id must be positive")
	}
	if s.ActionType < ScheduleActionSkip || s.ActionType > ScheduleActionOnlyInWindow {
		return fmt.Errorf("governor: invalid schedule action_type %d", s.ActionType)
	}
	if s.ActionType == ScheduleActionDegrade && s.TargetWeight < 0 {
		return fmt.Errorf("governor: target_weight cannot be negative")
	}

	tz := strings.TrimSpace(s.Timezone)
	if tz == "" {
		tz = "UTC"
	}
	if _, err := time.LoadLocation(tz); err != nil {
		return fmt.Errorf("governor: invalid timezone %q: %w", tz, err)
	}

	switch s.ScheduleType {
	case ScheduleTypeDaily:
		if _, err := parseHHMM(s.StartTime); err != nil {
			return fmt.Errorf("governor: invalid start_time: %w", err)
		}
		if _, err := parseHHMM(s.EndTime); err != nil {
			return fmt.Errorf("governor: invalid end_time: %w", err)
		}
	case ScheduleTypeWeekly:
		if _, err := parseHHMM(s.StartTime); err != nil {
			return fmt.Errorf("governor: invalid start_time: %w", err)
		}
		if _, err := parseHHMM(s.EndTime); err != nil {
			return fmt.Errorf("governor: invalid end_time: %w", err)
		}
		days, err := parseWeekdays(s.Weekdays)
		if err != nil || len(days) == 0 {
			return fmt.Errorf("governor: valid weekdays (1..7) are required for weekly schedule")
		}
	case ScheduleTypeOneTime:
		if s.StartAt == nil || s.EndAt == nil || !s.EndAt.After(*s.StartAt) {
			return fmt.Errorf("governor: valid start_at < end_at are required for one-time schedule")
		}
	default:
		return fmt.Errorf("governor: invalid schedule_type %d", s.ScheduleType)
	}
	return nil
}

// IsInWindow 判断给定时刻 now 是否命中单条计划的时间窗口（自动处理 IANA 夏令时与跨午夜）。
func IsInWindow(now time.Time, s ScheduleSpec) bool {
	switch s.ScheduleType {
	case ScheduleTypeOneTime:
		if s.StartAt == nil || s.EndAt == nil {
			return false
		}
		utc := now.UTC()
		return !utc.Before(s.StartAt.UTC()) && utc.Before(s.EndAt.UTC())

	case ScheduleTypeDaily, ScheduleTypeWeekly:
		startMin, err1 := parseHHMM(s.StartTime)
		endMin, err2 := parseHHMM(s.EndTime)
		if err1 != nil || err2 != nil {
			return false
		}
		loc := loadLocationOrUTC(s.Timezone)
		local := now.In(loc)
		curMin := local.Hour()*60 + local.Minute()

		var weekdaySet map[int]struct{}
		if s.ScheduleType == ScheduleTypeWeekly {
			var err error
			weekdaySet, err = parseWeekdays(s.Weekdays)
			if err != nil || len(weekdaySet) == 0 {
				return false
			}
		}

		// 同日窗口：StartTime == EndTime 或 00:00~23:59 视为全天 24 小时有效；其余为左闭右开 [start, end)
		if startMin == endMin || (startMin == 0 && endMin == 23*60+59) {
			if s.ScheduleType == ScheduleTypeWeekly {
				_, ok := weekdaySet[isoWeekday(local.Weekday())]
				return ok
			}
			return true
		}
		if startMin < endMin {
			if curMin < startMin || curMin >= endMin {
				return false
			}
			if s.ScheduleType == ScheduleTypeWeekly {
				_, ok := weekdaySet[isoWeekday(local.Weekday())]
				return ok
			}
			return true
		}

		// 跨午夜窗口（如 23:30 -> 00:30）：
		// - 若 curMin >= startMin，归属当天触发；
		// - 若 curMin < endMin，归属前一天触发（每周计划须检查昨日是否为生效周几）。
		if curMin >= startMin {
			if s.ScheduleType == ScheduleTypeWeekly {
				_, ok := weekdaySet[isoWeekday(local.Weekday())]
				return ok
			}
			return true
		}
		if curMin < endMin {
			if s.ScheduleType == ScheduleTypeWeekly {
				yesterday := local.AddDate(0, 0, -1)
				_, ok := weekdaySet[isoWeekday(yesterday.Weekday())]
				return ok
			}
			return true
		}
		return false
	default:
		return false
	}
}

// EvaluateCandidateSchedules 评估某候选「通道 + MID 账号 + 产品」在当前时刻是否受定时维护/营业窗口影响：
//   - 命中任意 ActionType=1（停用跳过）窗口立即 Blocked=true；
//   - 若某对象配置了 ActionType=3（仅窗口内生效），则当前时刻必须命中其中至少一条窗口（多条取并集），否则 Blocked=true；
//   - 命中多条 ActionType=2（降权）窗口时取最低权重。
func EvaluateCandidateSchedules(now time.Time, schedules []ScheduleSpec, channelID, accountID, productID int64) ScheduleDecision {
	var dec ScheduleDecision
	if len(schedules) == 0 {
		return dec
	}

	// 按 scope 维度记录是否配置了「仅窗口内生效(3)」以及是否命中其中任一窗口
	type scopeKey struct {
		scopeType int64
		scopeID   int64
	}
	onlyWindowConfigured := make(map[scopeKey]bool)
	onlyWindowMatched := make(map[scopeKey]bool)

	for _, s := range schedules {
		if !scheduleAppliesToCandidate(s, channelID, accountID, productID) {
			continue
		}
		inWin := IsInWindow(now, s)
		switch s.ActionType {
		case ScheduleActionSkip:
			if inWin {
				dec.Blocked = true
				dec.MatchedCodes = append(dec.MatchedCodes, s.ScheduleCode)
			}
		case ScheduleActionDegrade:
			if inWin {
				w := s.TargetWeight
				if dec.DegradeWeight == nil || w < *dec.DegradeWeight {
					dec.DegradeWeight = &w
				}
				dec.MatchedCodes = append(dec.MatchedCodes, s.ScheduleCode)
			}
		case ScheduleActionOnlyInWindow:
			sk := scopeKey{scopeType: s.ScopeType, scopeID: s.ScopeID}
			onlyWindowConfigured[sk] = true
			if inWin {
				onlyWindowMatched[sk] = true
				dec.MatchedCodes = append(dec.MatchedCodes, s.ScheduleCode)
			}
		}
	}

	for sk := range onlyWindowConfigured {
		if !onlyWindowMatched[sk] {
			dec.Blocked = true
		}
	}
	return dec
}

// IsRouteRuleBlockedBySchedules 判断指定路由规则在当前时刻是否因计划窗口被停用或不在生效时段内。
func IsRouteRuleBlockedBySchedules(now time.Time, schedules []ScheduleSpec, ruleID int64) bool {
	if len(schedules) == 0 || ruleID <= 0 {
		return false
	}
	hasOnlyWindow := false
	matchedOnlyWindow := false
	for _, s := range schedules {
		if s.ScopeType != ScheduleScopeRouteRule || s.ScopeID != ruleID {
			continue
		}
		inWin := IsInWindow(now, s)
		switch s.ActionType {
		case ScheduleActionSkip:
			if inWin {
				return true
			}
		case ScheduleActionOnlyInWindow:
			hasOnlyWindow = true
			if inWin {
				matchedOnlyWindow = true
			}
		}
	}
	return hasOnlyWindow && !matchedOnlyWindow
}

func scheduleAppliesToCandidate(s ScheduleSpec, channelID, accountID, productID int64) bool {
	switch s.ScopeType {
	case ScheduleScopeChannel:
		return channelID > 0 && s.ScopeID == channelID
	case ScheduleScopeAccount:
		return accountID > 0 && s.ScopeID == accountID
	case ScheduleScopeProduct:
		return productID > 0 && s.ScopeID == productID
	default:
		return false
	}
}

func parseHHMM(raw string) (int, error) {
	parts := strings.Split(strings.TrimSpace(raw), ":")
	if len(parts) != 2 {
		return 0, fmt.Errorf("expected HH:mm, got %q", raw)
	}
	h, err := strconv.Atoi(parts[0])
	if err != nil || h < 0 || h > 23 {
		return 0, fmt.Errorf("invalid hour in %q", raw)
	}
	m, err := strconv.Atoi(parts[1])
	if err != nil || m < 0 || m > 59 {
		return 0, fmt.Errorf("invalid minute in %q", raw)
	}
	return h*60 + m, nil
}

func parseWeekdays(csv string) (map[int]struct{}, error) {
	out := make(map[int]struct{}, 7)
	for _, tok := range strings.Split(csv, ",") {
		tok = strings.TrimSpace(tok)
		if tok == "" {
			continue
		}
		d, err := strconv.Atoi(tok)
		if err != nil || d < 1 || d > 7 {
			return nil, fmt.Errorf("invalid weekday %q (must be 1..7)", tok)
		}
		out[d] = struct{}{}
	}
	return out, nil
}

func isoWeekday(w time.Weekday) int {
	if w == time.Sunday {
		return 7
	}
	return int(w)
}

func loadLocationOrUTC(tz string) *time.Location {
	tz = strings.TrimSpace(tz)
	if strings.EqualFold(tz, "Local") {
		return time.Local
	}
	if tz == "" || strings.EqualFold(tz, "UTC") {
		return time.UTC
	}
	loc, err := time.LoadLocation(tz)
	if err != nil {
		return time.UTC
	}
	return loc
}
