//go:build integration

package integration_test

import (
	"context"
	"database/sql"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	_ "github.com/go-sql-driver/mysql"
	"github.com/shopspring/decimal"
	zredis "github.com/zeromicro/go-zero/core/stores/redis"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"

	"trade_go/app/channel/governor"
	"trade_go/app/channel/rpc/pb"
)

// TestCircuitWithMySQLAndRedis 验证全局规则写入、旧规则更新、四维监控、人工审计和真实 Pub/Sub。
// 只接收已导入基线 DDL 的一次性测试数据库和独立 Redis。
func TestCircuitWithMySQLAndRedis(t *testing.T) {
	dsn, redisAddr := os.Getenv("CIRCUIT_TEST_MYSQL_DSN"), os.Getenv("CIRCUIT_TEST_REDIS_ADDR")
	if dsn == "" || redisAddr == "" {
		t.Skip("disposable MySQL and Redis endpoints are required")
	}
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(t.TempDir(), "channel_rpc")
	build := exec.Command("go", "build", "-o", bin, "./app/channel/rpc")
	build.Dir = root
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build channel RPC: %v\n%s", err, output)
	}
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	redisClient, err := zredis.NewRedis(zredis.RedisConf{Host: redisAddr, Type: zredis.NodeType})
	if err != nil {
		t.Fatal(err)
	}
	quota := governor.NewQuotaTracker(governor.NewRedisQuotaStore(redisClient), nil)
	bus := fmt.Sprintf("firefish:test:circuit:%d", time.Now().UnixNano())
	first := startCircuitTestRPC(t, bin, dsn, redisAddr, bus)
	peer := startCircuitTestRPC(t, bin, dsn, redisAddr, bus)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	exec := func(query string, args ...any) int64 {
		t.Helper()
		res, err := db.ExecContext(ctx, query, args...)
		if err != nil {
			t.Fatal(err)
		}
		id, err := res.LastInsertId()
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	defaults, err := first.GetGlobalCircuitConfig(ctx, &pb.GetGlobalCircuitConfigReq{})
	if err != nil || defaults.GetConfig().GetRecoverRate() != "0.80" || defaults.GetConfig().GetUpdatedAt() != "" {
		t.Fatalf("unexpected in-memory defaults: %v, %v", defaults, err)
	}
	defaults.Config.TimeoutThresholdMs = 9000
	for i := 0; i < 2; i++ {
		defaults.Config.MinSamples = int64(20 + i)
		resp, err := first.SaveGlobalCircuitConfig(ctx, &pb.SaveGlobalCircuitConfigReq{Config: defaults.Config, OperatorId: 7})
		if err != nil || resp.GetConfig().GetMinSamples() != defaults.Config.MinSamples ||
			resp.GetConfig().GetTimeoutThresholdMs() != 9000 || resp.GetConfig().GetUpdatedAt() == "" {
			t.Fatalf("unexpected saved thresholds: %v, %v", resp, err)
		}
	}
	var windowSeconds int64
	var recoverRate decimal.Decimal
	if err := db.QueryRowContext(ctx, "SELECT window_seconds, recover_rate FROM t_channel_circuit_rule WHERE rule_code = 'CB_GLOBAL_DEFAULT'").
		Scan(&windowSeconds, &recoverRate); err != nil || windowSeconds != 300 || !recoverRate.Equal(decimal.RequireFromString("0.8")) {
		t.Fatalf("unexpected persisted global thresholds: %d, %s, %v", windowSeconds, recoverRate, err)
	}
	for _, invalid := range []struct {
		cooldown int64
		rate     string
	}{{180, "1.01"}, {180, "0.800000001"}, {1 << 32, "0.80"}} {
		config := &pb.GlobalCircuitConfig{WindowMinutes: 5, MinSamples: 20, MinSuccessRate: "0.75",
			MaxConsecFailures: 8, TimeoutThresholdMs: 8000, CooldownSeconds: invalid.cooldown, HalfOpenProbes: 5, RecoverRate: invalid.rate}
		if _, err := first.SaveGlobalCircuitConfig(ctx, &pb.SaveGlobalCircuitConfigReq{Config: config}); status.Code(err) != codes.InvalidArgument {
			t.Fatalf("expected validation error for %v, got %v", config, err)
		}
	}

	channelID := exec("INSERT INTO t_channel (channel_code, channel_name, adapter_code) VALUES ('TEST_CB_CH', '测试通道', 'CB_TEST')")
	accountID := exec("INSERT INTO t_channel_account (account_code, channel_id, channel_code, account_name, status) VALUES ('TEST_CB_AC', ?, 'TEST_CB_CH', '测试账号', 2)", channelID)
	firstID := exec("INSERT INTO t_channel_product (product_code, channel_id, channel_code, channel_account_id, account_code, biz_type, method_code, currency, daily_limit) VALUES ('CB_TIER_A', ?, 'TEST_CB_CH', ?, 'TEST_CB_AC', 1, 'CARD', 'USD', 100)", channelID, accountID)
	exec("INSERT INTO t_channel_product (product_code, channel_id, channel_code, channel_account_id, account_code, biz_type, method_code, currency, daily_limit) VALUES ('CB_TIER_B', ?, 'TEST_CB_CH', ?, 'TEST_CB_AC', 1, 'CARD', 'USD', 300)", channelID, accountID)
	if err := quota.RecordUsage(ctx, governor.QuotaScopeProduct, firstID, "UTC", decimal.NewFromInt(250)); err != nil {
		t.Fatal(err)
	}
	req := &pb.UpsertCircuitRuleReq{RuleCode: "TEST_CB_CUSTOM", RuleName: "自定义规则", BizType: 2,
		ChannelCode: "TEST_CB_CH", TimeoutThresholdMs: 4000, RecoverRate: "0.8"}
	if _, err := first.UpsertCircuitRule(ctx, req); err != nil {
		t.Fatal(err)
	}
	req.TimeoutThresholdMs = 5000
	if resp, err := first.UpsertCircuitRule(ctx, req); err != nil || resp.GetRule().GetTimeoutThresholdMs() != 5000 {
		t.Fatalf("unexpected updated rule: %v, %v", resp, err)
	}
	res, err := first.ListCircuitStates(ctx, &pb.ListCircuitStatesReq{BizType: 1, Currency: "usd", Keyword: "测试通道"})
	if err != nil || res.GetTotalCount() != 1 || res.GetItems()[0].GetProductCount() != 2 ||
		res.GetItems()[0].GetDailyUsedPct() != "62.5" || res.GetItems()[0].GetMatchedRuleCode() != "CB_GLOBAL_DEFAULT" {
		t.Fatalf("unexpected monitor response: %v, %v", res, err)
	}
	cmd := &pb.SetCircuitStateReq{BizType: 1, ChannelCode: "TEST_CB_CH", ChannelAccountId: uint64(accountID),
		MethodCode: "CARD", Currency: "USD", TargetState: "OPEN", OperatorId: 7}
	transitioned := false
	for i := 0; i < 20; i++ {
		if _, err := first.SetCircuitState(ctx, cmd); err != nil {
			t.Fatal(err)
		}
		res, err := peer.ListCircuitStates(ctx, &pb.ListCircuitStatesReq{BizType: 1, Currency: "USD", State: "OPEN", Keyword: "TEST_CB_CH"})
		if err != nil {
			t.Fatal(err)
		}
		if res.GetOpenCount() == 1 {
			transitioned = true
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if !transitioned {
		t.Fatal("Redis subscriber did not receive manual state")
	}
	cmd.TargetState, cmd.RecoverAccountStatus = "CLOSED", true
	if _, err := first.SetCircuitState(ctx, cmd); err != nil {
		t.Fatal(err)
	}
	var accountStatus int32
	if err := db.QueryRowContext(ctx, "SELECT status FROM t_channel_account WHERE id = ?", accountID).Scan(&accountStatus); err != nil || accountStatus != 1 {
		t.Fatalf("account was not restored: %d, %v", accountStatus, err)
	}
	var n int64
	const audit = "SELECT COUNT(*) FROM t_channel_audit_log WHERE target_type = 5 AND action = 'CIRCUIT_RECOVER' " +
		"AND operator_id = 7 AND JSON_UNQUOTE(JSON_EXTRACT(after_data, '$.currency')) = 'USD' " +
		"AND JSON_UNQUOTE(JSON_EXTRACT(after_data, '$.previous_state')) = 'OPEN'"
	if err := db.QueryRowContext(ctx, audit).Scan(&n); err != nil || n != 1 {
		t.Fatalf("expected exactly one restore audit: %d, %v", n, err)
	}
}

func startCircuitTestRPC(t *testing.T, bin, dsn, redisAddr, bus string) pb.ChannelClient {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := listener.Addr().String()
	_ = listener.Close()
	path := filepath.Join(t.TempDir(), "channel.yaml")
	cfg := fmt.Sprintf("Name: channel.rpc.test\nMode: test\nListenOn: %s\nDB:\n  DataSource: %q\nCache:\n  - Host: %q\n    Type: node\nHotCache:\n  PubSubChannel: %q\n",
		addr, dsn, redisAddr, bus)
	if err := os.WriteFile(path, []byte(cfg), 0o600); err != nil {
		t.Fatal(err)
	}
	logFile, err := os.Create(filepath.Join(t.TempDir(), "channel.log"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = logFile.Close() })
	cmd := exec.Command(bin, "-f", path)
	cmd.Stdout, cmd.Stderr = logFile, logFile
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		if t.Failed() {
			output, _ := os.ReadFile(logFile.Name())
			t.Logf("channel RPC logs:\n%s", output)
		}
	})
	conn, err := grpc.NewClient(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	client := pb.NewChannelClient(conn)
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if _, err := client.GetGlobalCircuitConfig(ctx, &pb.GetGlobalCircuitConfigReq{}, grpc.WaitForReady(true)); err != nil {
		t.Fatalf("channel RPC did not become ready: %v", err)
	}
	return client
}
