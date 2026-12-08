package integration_test

import (
	"context"
	"database/sql"
	"testing"
	"time"

	goredis "github.com/redis/go-redis/v9"
)

// cleanMerchantLedgerRows 清理指定商户在 trade_ledger 中的全部测试账务行（使用真实表名 t_account），
// 防止 MySQL 5.7 重启复用自增 merchant_id 时残留历史测试余额。
func cleanMerchantLedgerRows(dbLedger *sql.DB, merchantID uint64) {
	if dbLedger == nil || merchantID == 0 {
		return
	}
	_, _ = dbLedger.Exec("DELETE FROM t_ledger_freeze_record WHERE owner_id = ? AND owner_type = 1", merchantID)
	_, _ = dbLedger.Exec("DELETE FROM t_ledger_pending_deduct WHERE merchant_id = ?", merchantID)
	_, _ = dbLedger.Exec("DELETE FROM t_ledger_entry WHERE owner_id = ? AND owner_type = 1", merchantID)
	_, _ = dbLedger.Exec("DELETE FROM t_ledger_journal WHERE merchant_id = ?", merchantID)
	_, _ = dbLedger.Exec("DELETE FROM t_account_policy WHERE owner_id = ? AND owner_type = 1", merchantID)
	_, _ = dbLedger.Exec("DELETE FROM t_account WHERE owner_id = ? AND owner_type = 1", merchantID)
}

// evictGoZeroTestCaches 清理本地联调 Redis 中残留的 go-zero 表行缓存（cache:t*），
// 避免 MySQL 5.7 重启后 InnoDB AUTO_INCREMENT 复用旧 ID 命中前次测试删除行遗留的脏缓存。
func evictGoZeroTestCaches(t *testing.T, redisAddr string) {
	t.Helper()
	cli := goredis.NewClient(&goredis.Options{Addr: redisAddr})
	defer cli.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	var cursor uint64
	for {
		keys, next, err := cli.Scan(ctx, cursor, "cache:t*", 200).Result()
		if err != nil {
			t.Logf("warn: scan test redis cache keys: %v", err)
			return
		}
		if len(keys) > 0 {
			_ = cli.Del(ctx, keys...).Err()
		}
		cursor = next
		if cursor == 0 {
			break
		}
	}
}
