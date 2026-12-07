// Package dbx 封装基于 Masterminds/squirrel 的动态 SQL 构建辅助工具，
// 统一分页边界校验、排序字段白名单防注入以及 CAS 受影响行数检查。
package dbx

import (
	"database/sql"
	"fmt"
	"strings"

	sq "github.com/Masterminds/squirrel"
)

// 全局默认分页边界常量。
const (
	DefaultPage     int64 = 1   // 默认第 1 页
	DefaultPageSize int64 = 20  // 默认每页 20 条
	MaxPageSize     int64 = 200 // 单次分页查询上限，防止大查询拖垮数据库
)

// PageReq 跨 admin_api、portal 和 RPC 服务的通用分页请求参数。
type PageReq struct {
	Page     int64 `json:"page"`      // 页码（从 1 开始）
	PageSize int64 `json:"page_size"` // 每页条数
}

// Normalize 规范化分页参数：页码最小为 1，每页条数限制在 [1, MaxPageSize]，并返回 LIMIT/OFFSET 所需的无符号整数。
func (p PageReq) Normalize() (page, pageSize, offset uint64) {
	pg := p.Page
	if pg < 1 {
		pg = DefaultPage
	}
	sz := p.PageSize
	if sz < 1 {
		sz = DefaultPageSize
	}
	if sz > MaxPageSize {
		sz = MaxPageSize
	}
	return uint64(pg), uint64(sz), uint64((pg - 1) * sz)
}

// Builder 返回使用 MySQL 问号占位符（?）的 squirrel StatementBuilder。
func Builder() sq.StatementBuilderType {
	return sq.StatementBuilder.PlaceholderFormat(sq.Question)
}

// ApplyOrderBy 通过显式白名单校验 sortField 后再追加 ORDER BY 子句，
// 防止后台动态排序查询引入 SQL 注入风险；未命中白名单时回退到 defaultOrder。
func ApplyOrderBy(sb sq.SelectBuilder, sortField, sortOrder string, allowlist map[string]string, defaultOrder string) sq.SelectBuilder {
	col, ok := allowlist[strings.TrimSpace(sortField)]
	if !ok {
		if defaultOrder != "" {
			return sb.OrderBy(defaultOrder)
		}
		return sb
	}
	dir := "DESC"
	if strings.EqualFold(strings.TrimSpace(sortOrder), "asc") {
		dir = "ASC"
	}
	return sb.OrderBy(col + " " + dir)
}

// RequireRowsAffected 校验乐观锁 CAS 更新或余额扣减语句的实际受影响行数是否严格等于 expected，
// 不匹配时返回调用方指定的业务错误（如状态冲突、余额不足）。
func RequireRowsAffected(res sql.Result, expected int64, onMismatch error) error {
	if res == nil {
		return onMismatch
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("dbx: read rows affected: %w", err)
	}
	if affected != expected {
		return onMismatch
	}
	return nil
}

// EscapeLike 转义 MySQL LIKE 查询中的反斜杠与通配符（%、_），防止用户输入触发意外全表模糊匹配。
func EscapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}
