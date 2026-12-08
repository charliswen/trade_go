package logic

import (
	"fmt"
	"strings"
	"time"

	sq "github.com/Masterminds/squirrel"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// parseAuditTimeBound 解析审计日志筛选起止时间（支持 RFC3339、"2006-01-02 15:04:05" 与 "2006-01-02"）。
func parseAuditTimeBound(raw string, isEnd bool) (time.Time, bool, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return time.Time{}, false, nil
	}
	if t, err := time.Parse(time.RFC3339, trimmed); err == nil {
		return t.UTC(), true, nil
	}
	if t, err := time.ParseInLocation("2006-01-02 15:04:05", trimmed, time.UTC); err == nil {
		return t.UTC(), true, nil
	}
	if t, err := time.ParseInLocation("2006-01-02", trimmed, time.UTC); err == nil {
		if isEnd {
			return t.UTC().Add(23*time.Hour + 59*time.Minute + 59*time.Second), true, nil
		}
		return t.UTC(), true, nil
	}
	return time.Time{}, false, fmt.Errorf("invalid datetime format %q (expected RFC3339 or YYYY-MM-DD[ HH:MM:SS])", trimmed)
}

func appendAuditTimeConds(cond sq.And, col, startRaw, endRaw string) (sq.And, error) {
	if st, ok, err := parseAuditTimeBound(startRaw, false); err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	} else if ok {
		cond = append(cond, sq.GtOrEq{col: st})
	}
	if et, ok, err := parseAuditTimeBound(endRaw, true); err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	} else if ok {
		cond = append(cond, sq.LtOrEq{col: et})
	}
	return cond, nil
}
