package timex_test

import (
	"testing"
	"time"

	"github.com/charliswen/trade_go/pkg/timex"
)

// TestParseAndFormatMultiLayouts 验证多种常见日期时间格式、纯数字秒/毫秒时间戳解析，
// 以及按指定 IANA 时区将上游本地时间准确转换为 UTC。
func TestParseAndFormatMultiLayouts(t *testing.T) {
	// 1. 标准 UTC 日期时间与 RFC3339 互转
	tm, err := timex.Parse("2026-12-02 18:30:45")
	if err != nil {
		t.Fatalf("Parse datetime failed: %v", err)
	}
	if timex.FormatDateTime(tm) != "2026-12-02 18:30:45" ||
		timex.FormatDate(tm) != "2026-12-02" ||
		timex.FormatCompactDate(tm) != "20261202" ||
		timex.FormatRFC3339(tm) != "2026-12-02T18:30:45Z" {
		t.Fatalf("unexpected formatted values for %v", tm)
	}

	// 2. 紧凑日期与时间戳自动识别（秒 / 毫秒）
	d, err := timex.Parse("20261202")
	if err != nil || timex.FormatDate(d) != "2026-12-02" {
		t.Fatalf("Parse compact date failed: d=%v err=%v", d, err)
	}
	sec := tm.Unix()
	ms := tm.UnixMilli()
	if !timex.FromUnixAuto(sec).Equal(tm) || !timex.FromUnixAuto(ms).Equal(tm) {
		t.Fatalf("FromUnixAuto mismatch: sec=%v ms=%v want=%v", timex.FromUnixAuto(sec), timex.FromUnixAuto(ms), tm)
	}

	// 3. 上游本地时区时间转 UTC（例如上海 UTC+8 18:30:45 -> UTC 10:30:45）
	shUTC, err := timex.ParseInZone("2026-12-02 18:30:45", "Asia/Shanghai")
	if err != nil || timex.FormatDateTime(shUTC) != "2026-12-02 10:30:45" {
		t.Fatalf("ParseInZone Asia/Shanghai failed: got=%v err=%v", shUTC, err)
	}
	formattedSH, err := timex.FormatInZone(shUTC, "Asia/Shanghai", timex.LayoutDateTime)
	if err != nil || formattedSH != "2026-12-02 18:30:45" {
		t.Fatalf("FormatInZone failed: got=%q err=%v", formattedSH, err)
	}
}

// TestDayBoundariesInZone 验证按不同 IANA 时区计算的当日零点与末纳秒边界（用于日限额重置与对账日切）。
func TestDayBoundariesInZone(t *testing.T) {
	// UTC 2026-12-02 01:00:00 在 Asia/Shanghai 是 2026-12-02 09:00:00 -> 当日零点应为 UTC 2026-12-01 16:00:00
	ref := time.Date(2026, 12, 2, 1, 0, 0, 0, time.UTC)
	start, err := timex.StartOfDayInZone(ref, "Asia/Shanghai")
	if err != nil || timex.FormatDateTime(start) != "2026-12-01 16:00:00" {
		t.Fatalf("StartOfDayInZone failed: got=%v err=%v", start, err)
	}
	end, err := timex.EndOfDayInZone(ref, "Asia/Shanghai")
	if err != nil || timex.FormatDateTime(end) != "2026-12-02 15:59:59" {
		t.Fatalf("EndOfDayInZone failed: got=%v err=%v", end, err)
	}
}
