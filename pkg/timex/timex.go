// Package timex 提供跨境支付平台统一的时间日期格式化、多格式兼容解析、Unix 秒/毫秒时间戳转换
// 以及按 IANA 时区计算日切区间（日限额零点重置、T+1 对账日切、海外本地回调时间转 UTC）的通用工具。
package timex

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"
)

// 支付与对账场景常用时间日期格式常量。
const (
	LayoutDateTime        = "2006-01-02 15:04:05"
	LayoutDateTimeMillis  = "2006-01-02 15:04:05.000"
	LayoutDate            = "2006-01-02"
	LayoutCompactDate     = "20060102"
	LayoutCompactDateTime = "20060102150405"
	LayoutISO8601NoZone   = "2006-01-02T15:04:05"
	LayoutRFC3339         = time.RFC3339
	LayoutRFC3339Nano     = time.RFC3339Nano
)

var (
	// ErrInvalidTime 表示输入的时间字符串无法匹配任何受支持的日期时间格式。
	ErrInvalidTime = errors.New("timex: unrecognized date/time format")

	// commonLayouts 按精度从高到低排列，用于 Parse / ParseInZone 自动识别异构上游时间格式。
	commonLayouts = []string{
		time.RFC3339Nano,
		time.RFC3339,
		LayoutDateTimeMillis,
		LayoutDateTime,
		LayoutISO8601NoZone,
		"2006/01/02 15:04:05",
		LayoutCompactDateTime,
		LayoutDate,
		"2006/01/02",
		LayoutCompactDate,
	}

	locCache sync.Map // map[string]*time.Location
)

// NowUTC 返回当前 UTC 时间。
func NowUTC() time.Time {
	return time.Now().UTC()
}

// LoadLocation 加载并缓存 IANA 时区对象（如 "UTC"、"Asia/Shanghai"、"America/New_York"）；空串默认返回 UTC。
func LoadLocation(ianaTZ string) (*time.Location, error) {
	name := strings.TrimSpace(ianaTZ)
	if name == "" || strings.EqualFold(name, "UTC") {
		return time.UTC, nil
	}
	if cached, ok := locCache.Load(name); ok {
		return cached.(*time.Location), nil
	}
	loc, err := time.LoadLocation(name)
	if err != nil {
		return nil, fmt.Errorf("timex: invalid timezone %q: %w", name, err)
	}
	locCache.Store(name, loc)
	return loc, nil
}

// FormatDateTime 将时间按 UTC 格式化为 "2006-01-02 15:04:05"；零值返回空串。
func FormatDateTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(LayoutDateTime)
}

// FormatDate 将时间按 UTC 格式化为 "2006-01-02"；零值返回空串。
func FormatDate(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(LayoutDate)
}

// FormatCompactDate 将时间按 UTC 格式化为 "20060102"（对账文件、批次号常用）；零值返回空串。
func FormatCompactDate(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(LayoutCompactDate)
}

// FormatRFC3339 将时间按 UTC 格式化为 RFC3339；零值返回空串。
func FormatRFC3339(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}

// FormatPtr 按指定 layout 格式化可空 UTC 时间指针；nil 或零值返回空串。
func FormatPtr(t *time.Time, layout string) string {
	if t == nil || t.IsZero() {
		return ""
	}
	if layout == "" {
		layout = LayoutDateTime
	}
	return t.UTC().Format(layout)
}

// FormatInZone 将时间转换到指定 IANA 时区后按 layout 格式化（用于运营报表与前端本地时间展示）。
func FormatInZone(t time.Time, ianaTZ, layout string) (string, error) {
	if t.IsZero() {
		return "", nil
	}
	loc, err := LoadLocation(ianaTZ)
	if err != nil {
		return "", err
	}
	if layout == "" {
		layout = LayoutDateTime
	}
	return t.In(loc).Format(layout), nil
}

// Parse 智能解析常见日期时间字符串或纯数字 Unix 时间戳（自动识别秒/毫秒/微秒），统一返回 UTC 时间。
func Parse(raw string) (time.Time, error) {
	return ParseInZone(raw, "UTC")
}

// ParseInZone 按指定 IANA 时区解析不带时区偏移的上游本地时间（如 HaiPay 回调的本地 yyyy-MM-dd HH:mm:ss），
// 若字符串本身已包含 RFC3339 时区或为 Unix 时间戳则按其自身时区解析，最终统一转换为 UTC 返回。
func ParseInZone(raw, ianaTZ string) (time.Time, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return time.Time{}, fmt.Errorf("%w: empty string", ErrInvalidTime)
	}

	// 支持纯数字 Unix 时间戳（10 位秒 / 13 位毫秒 / 16 位微秒）
	if isAllDigits(s) && len(s) >= 9 && len(s) != 8 && len(s) != 14 {
		if n, err := strconv.ParseInt(s, 10, 64); err == nil {
			return FromUnixAuto(n), nil
		}
	}

	loc, err := LoadLocation(ianaTZ)
	if err != nil {
		return time.Time{}, err
	}

	for _, layout := range commonLayouts {
		// 带时区布局优先直接 Parse，避免覆盖原文自带的时区偏移
		if layout == time.RFC3339Nano || layout == time.RFC3339 {
			if t, pErr := time.Parse(layout, s); pErr == nil {
				return t.UTC(), nil
			}
			continue
		}
		if t, pErr := time.ParseInLocation(layout, s, loc); pErr == nil {
			return t.UTC(), nil
		}
	}
	return time.Time{}, fmt.Errorf("%w: %q", ErrInvalidTime, raw)
}

// FromUnixAuto 根据数量级自动识别 Unix 秒（<1e11）、毫秒（<1e14）或微秒时间戳，返回 UTC 时间。
func FromUnixAuto(ts int64) time.Time {
	switch {
	case ts == 0:
		return time.Time{}
	case ts >= 1_000_000_000_000_000 || ts <= -1_000_000_000_000_000:
		return time.UnixMicro(ts).UTC()
	case ts >= 100_000_000_000 || ts <= -100_000_000_000:
		return time.UnixMilli(ts).UTC()
	default:
		return time.Unix(ts, 0).UTC()
	}
}

// StartOfDayInZone 计算时间 t 在指定 IANA 时区下的当日零点（00:00:00），并转换为 UTC 返回。
// 适用于通道日限额零点重置（t_channel_account.limit_timezone）与多时区财务日切统计。
func StartOfDayInZone(t time.Time, ianaTZ string) (time.Time, error) {
	loc, err := LoadLocation(ianaTZ)
	if err != nil {
		return time.Time{}, err
	}
	local := t.In(loc)
	start := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, loc)
	return start.UTC(), nil
}

// EndOfDayInZone 计算时间 t 在指定 IANA 时区下的当日最后一纳秒（23:59:59.999999999），并转换为 UTC 返回。
func EndOfDayInZone(t time.Time, ianaTZ string) (time.Time, error) {
	start, err := StartOfDayInZone(t, ianaTZ)
	if err != nil {
		return time.Time{}, err
	}
	loc, _ := LoadLocation(ianaTZ)
	local := start.In(loc)
	nextDay := time.Date(local.Year(), local.Month(), local.Day()+1, 0, 0, 0, 0, loc)
	return nextDay.Add(-time.Nanosecond).UTC(), nil
}

func isAllDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}
