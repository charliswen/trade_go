package dbx_test

import (
	"errors"
	"strings"
	"testing"

	sq "github.com/Masterminds/squirrel"

	"trade_go/pkg/dbx"
)

type fakeResult struct{ rows int64 }

func (f fakeResult) LastInsertId() (int64, error) { return 0, nil }
func (f fakeResult) RowsAffected() (int64, error) { return f.rows, nil }

// TestDynamicQueryAndOrderByAllowlist 验证分页边界钳位、排序白名单拦截恶意 SQL 注入以及 CAS 影响行数校验。
func TestDynamicQueryAndOrderByAllowlist(t *testing.T) {
	page, size, offset := (dbx.PageReq{Page: 0, PageSize: 500}).Normalize()
	if page != 1 || size != uint64(dbx.MaxPageSize) || offset != 0 {
		t.Fatalf("unexpected normalized page: %d %d %d", page, size, offset)
	}

	sb := dbx.Builder().
		Select("id", "order_no", "status").
		From("t_payin_order").
		Where(sq.Eq{"merchant_id": 1001}).
		Where(sq.GtOrEq{"created_at": "2026-12-01 00:00:00"}).
		Limit(size).
		Offset(offset)

	allow := map[string]string{
		"created_at": "created_at",
		"amount":     "amount",
	}
	sb = dbx.ApplyOrderBy(sb, "amount; DROP TABLE t_payin_order", "asc", allow, "id DESC")
	sqlStr, args, err := sb.ToSql()
	if err != nil {
		t.Fatalf("ToSql failed: %v", err)
	}
	if !strings.Contains(sqlStr, "ORDER BY id DESC") || len(args) != 2 {
		t.Fatalf("unexpected sql=%q args=%v", sqlStr, args)
	}

	errConflict := errors.New("conflict")
	if err := dbx.RequireRowsAffected(fakeResult{rows: 0}, 1, errConflict); !errors.Is(err, errConflict) {
		t.Fatalf("expected conflict error, got %v", err)
	}
	if err := dbx.RequireRowsAffected(fakeResult{rows: 1}, 1, errConflict); err != nil {
		t.Fatalf("expected nil, got %v", err)
	}

	if got := dbx.EscapeLike(`100%_a\b`); got != `100\%\_a\\b` {
		t.Fatalf("EscapeLike = %q, want %q", got, `100\%\_a\\b`)
	}
}
