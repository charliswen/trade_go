package integration_test

import (
	"context"
	"database/sql"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	_ "github.com/go-sql-driver/mysql"
	"github.com/zeromicro/go-zero/zrpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/charliswen/trade_go/app/ledger/rpc/ledger"
	"github.com/charliswen/trade_go/app/ledger/rpc/pb"
)

// TestLedgerRPCEndToEndWithMySQL 启动真实 ledger_rpc 服务连接本地 MySQL trade_ledger 实库，
// 端到端验证：代收入账（含幂等重入）-> 并发防超扣预冻结 -> UNKNOWN 拒绝 -> 部分成功两段式结算
// -> 余额不足争议扣款入待补扣队列 -> 下笔代收入账自动瀑布补扣 -> 分录流水查询，并在结束后清理测试数据。
// 当未设置 TRADE_LEDGER_TEST_DSN 环境变量时自动跳过（保障无库 CI 稳定通过）。
func TestLedgerRPCEndToEndWithMySQL(t *testing.T) {
	dsn := os.Getenv("TRADE_LEDGER_TEST_DSN")
	if dsn == "" {
		t.Skip("TRADE_LEDGER_TEST_DSN not set; skipping real MySQL integration test")
	}

	db, err := sql.Open("mysql", dsn)
	if err != nil {
		t.Fatalf("open mysql: %v", err)
	}
	defer db.Close()
	if err := db.Ping(); err != nil {
		t.Fatalf("ping mysql: %v", err)
	}

	// 使用高位隔离测试商户 ID，避免污染正常业务数据
	const testMerchantID uint64 = 990001
	const testCurrency = "TST"

	cleanup := func() {
		_, _ = db.Exec("DELETE FROM t_ledger_entry WHERE currency = ?", testCurrency)
		_, _ = db.Exec("DELETE FROM t_ledger_journal WHERE currency = ?", testCurrency)
		_, _ = db.Exec("DELETE FROM t_ledger_freeze_record WHERE currency = ?", testCurrency)
		_, _ = db.Exec("DELETE FROM t_ledger_pending_item WHERE currency = ?", testCurrency)
		_, _ = db.Exec("DELETE FROM t_ledger_reserve_record WHERE currency = ?", testCurrency)
		_, _ = db.Exec("DELETE FROM t_ledger_pending_deduct WHERE currency = ?", testCurrency)
		_, _ = db.Exec("DELETE FROM t_outbox_event WHERE payload LIKE ?", "%"+testCurrency+"%")
		_, _ = db.Exec("DELETE FROM t_account_policy WHERE currency = ?", testCurrency)
		_, _ = db.Exec("DELETE FROM t_account WHERE currency = ?", testCurrency)
	}
	cleanup()
	defer cleanup()

	// 分配空闲本地端口启动真实 ledger_rpc 二进制
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("alloc free port: %v", err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()

	repoRoot, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatalf("resolve repo root: %v", err)
	}
	binPath := filepath.Join(repoRoot, "bin", "ledger_rpc")
	if _, err := os.Stat(binPath); err != nil {
		t.Fatalf("bin/ledger_rpc not found (run make build-all first): %v", err)
	}

	cfgFile := filepath.Join(t.TempDir(), "ledger_test.yaml")
	cfgYAML := fmt.Sprintf(`Name: ledger.rpc.test
ListenOn: %s
DB:
  DataSource: %q
Cache:
  - Host: 127.0.0.1:16379
    Type: node
`, addr, dsn)
	if err := os.WriteFile(cfgFile, []byte(cfgYAML), 0o600); err != nil {
		t.Fatalf("write temp config: %v", err)
	}

	cmdCtx, cancelCmd := context.WithCancel(context.Background())
	defer cancelCmd()
	cmd := exec.CommandContext(cmdCtx, binPath, "-f", cfgFile)
	cmd.Dir = repoRoot
	if err := cmd.Start(); err != nil {
		t.Fatalf("start ledger_rpc: %v", err)
	}
	defer func() {
		cancelCmd()
		_ = cmd.Wait()
	}()

	// 等待 gRPC 端口就绪
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		conn, dialErr := net.DialTimeout("tcp", addr, 100*time.Millisecond)
		if dialErr == nil {
			_ = conn.Close()
			break
		}
		time.Sleep(50 * time.Millisecond)
	}

	cli := ledger.NewLedger(zrpc.MustNewClient(zrpc.RpcClientConf{
		Endpoints: []string{addr},
		NonBlock:  true,
		Timeout:   5000,
	}))
	ctx := context.Background()

	// 1. 首笔代收入账（100 - 手续费 3 = 97 实时入可用）+ 幂等重复调用验证
	cr1, err := cli.CreditPayin(ctx, &pb.CreditPayinReq{
		OrderNo: "PI_IT_001", MerchantId: testMerchantID, Currency: testCurrency,
		OrderAmount: "100.00", MerchantFee: "3.00", TraceId: "tr-it-1",
	})
	if err != nil {
		t.Fatalf("CreditPayin #1 failed: %v", err)
	}
	cr1Dup, err := cli.CreditPayin(ctx, &pb.CreditPayinReq{
		OrderNo: "PI_IT_001", MerchantId: testMerchantID, Currency: testCurrency,
		OrderAmount: "100.00", MerchantFee: "3.00", TraceId: "tr-it-1-dup",
	})
	if err != nil || cr1Dup.JournalNo != cr1.JournalNo {
		t.Fatalf("CreditPayin idempotency failed: first=%s dup=%+v err=%v", cr1.JournalNo, cr1Dup, err)
	}

	acc, err := cli.GetAccount(ctx, &pb.GetAccountReq{OwnerType: 1, OwnerId: testMerchantID, Currency: testCurrency})
	if err != nil || acc.Account.AvailableBalance != "97.000000" {
		t.Fatalf("expected available=97.000000, got %+v err=%v", acc, err)
	}

	// 2. 并发防超扣测试：5 个并发请求各自冻结 60，仅允许 1 个成功、其余 4 个因余额不足失败
	var okCount atomic.Int32
	var wg sync.WaitGroup
	var wonOrderNo string
	var wonMu sync.Mutex
	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			ord := fmt.Sprintf("PO_RACE_%d", idx)
			_, fErr := cli.FreezeForPayout(ctx, &pb.FreezeForPayoutReq{
				OrderNo: ord, MerchantId: testMerchantID, Currency: testCurrency,
				FreezeAmount: "60.00", TraceId: "tr-race",
			})
			if fErr == nil {
				okCount.Add(1)
				wonMu.Lock()
				wonOrderNo = ord
				wonMu.Unlock()
			}
		}(i)
	}
	wg.Wait()
	if okCount.Load() != 1 {
		t.Fatalf("expected exactly 1 concurrent freeze to win, got %d", okCount.Load())
	}

	// 3. UNKNOWN 态结算必须被严格拒绝
	if _, err := cli.SettlePayout(ctx, &pb.SettlePayoutReq{
		OrderNo: wonOrderNo, MerchantId: testMerchantID, Currency: testCurrency,
		Outcome: "UNKNOWN", UnfreezeAmount: "60.00",
	}); status.Code(err) != codes.InvalidArgument {
		t.Fatalf("expected InvalidArgument on UNKNOWN payout settle, got %v", err)
	}

	// 4. 部分成功两段式结算：sub_seq=1 实扣 40（含手续费 2）；sub_seq=2 退回 20 回可用 -> 可用 37 + 20 = 57
	if _, err := cli.SettlePayout(ctx, &pb.SettlePayoutReq{
		OrderNo: wonOrderNo, MerchantId: testMerchantID, Currency: testCurrency,
		Outcome: "PARTIAL_SUCCESS", DeductAmount: "40.00", MerchantFee: "2.00", SubSeq: 1,
	}); err != nil {
		t.Fatalf("SettlePayout partial step 1 failed: %v", err)
	}
	if _, err := cli.SettlePayout(ctx, &pb.SettlePayoutReq{
		OrderNo: wonOrderNo, MerchantId: testMerchantID, Currency: testCurrency,
		Outcome: "PARTIAL_SUCCESS", UnfreezeAmount: "20.00", SubSeq: 2,
	}); err != nil {
		t.Fatalf("SettlePayout partial step 2 failed: %v", err)
	}

	acc, _ = cli.GetAccount(ctx, &pb.GetAccountReq{OwnerType: 1, OwnerId: testMerchantID, Currency: testCurrency})
	if acc.Account.AvailableBalance != "57.000000" || acc.Account.FrozenBalance != "0.000000" {
		t.Fatalf("expected available=57 frozen=0 after partial settle, got %+v", acc.Account)
	}

	// 5. 争议扣款 70（可用 57 -> 实扣 57，缺口 13 进待补扣队列），随后下笔代收入账 50 自动瀑布补扣 13 -> 净剩可用 37
	dd, err := cli.DeductForDispute(ctx, &pb.DeductForDisputeReq{
		SourceType: 4, BizNo: "CB_IT_001", MerchantId: testMerchantID, Currency: testCurrency,
		Amount: "60.00", FeeAmount: "10.00", AllowPendingDeduct: true,
	})
	if err != nil || dd.DeductedAmount != "57.000000" || dd.PendingDeductAmount != "13.000000" {
		t.Fatalf("unexpected DeductForDispute resp=%+v err=%v", dd, err)
	}

	if _, err := cli.CreditPayin(ctx, &pb.CreditPayinReq{
		OrderNo: "PI_IT_002", MerchantId: testMerchantID, Currency: testCurrency,
		OrderAmount: "50.00", MerchantFee: "0.00", TraceId: "tr-it-2",
	}); err != nil {
		t.Fatalf("CreditPayin #2 waterfall recovery failed: %v", err)
	}

	acc, _ = cli.GetAccount(ctx, &pb.GetAccountReq{OwnerType: 1, OwnerId: testMerchantID, Currency: testCurrency})
	if acc.Account.AvailableBalance != "37.000000" {
		t.Fatalf("expected available=37.000000 after waterfall recovery, got %+v", acc.Account)
	}

	// 6. 验证分录查询接口返回非空明细
	entries, err := cli.ListLedgerEntries(ctx, &pb.ListLedgerEntriesReq{
		Page: 1, PageSize: 50, OwnerType: 1, OwnerId: testMerchantID, Currency: testCurrency,
	})
	if err != nil || entries.Total < 6 {
		t.Fatalf("expected >= 6 merchant ledger entries, got total=%d err=%v", entries.Total, err)
	}
}
