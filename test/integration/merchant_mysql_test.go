package integration_test

import (
	"context"
	"database/sql"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	_ "github.com/go-sql-driver/mysql"
	"github.com/zeromicro/go-zero/zrpc"

	"github.com/charliswen/trade_go/app/merchant/rpc/merchant"
	"github.com/charliswen/trade_go/app/merchant/rpc/pb"
)

// TestMerchantRPCEndToEndWithMySQL 启动真实 merchant_rpc 连接本地 trade_merchant 实库与 Redis，
// 端到端验证：三级主体建档（总代 -> 二级代理 -> 商户）-> 商户组绑定 -> 介绍人绑定与 ListReferrers
// -> VerifyMerchantAccess（返回 Allowed、group_ids、由近及远 agent_chain 及禁用拦截），并在结束后自动清理数据。
// 当未设置 TRADE_MERCHANT_TEST_DSN 环境变量时自动跳过。
func TestMerchantRPCEndToEndWithMySQL(t *testing.T) {
	dsn := os.Getenv("TRADE_MERCHANT_TEST_DSN")
	if dsn == "" {
		t.Skip("TRADE_MERCHANT_TEST_DSN not set; skipping real MySQL merchant integration test")
	}

	db, err := sql.Open("mysql", dsn)
	if err != nil {
		t.Fatalf("open mysql: %v", err)
	}
	defer db.Close()
	if err := db.Ping(); err != nil {
		t.Fatalf("ping mysql: %v", err)
	}

	runTag := fmt.Sprintf("%d", time.Now().UnixNano()%1000000)
	noRoot := "IT_AG1_" + runTag
	noSub := "IT_AG2_" + runTag
	noRef := "IT_REF_" + runTag
	noMerch := "IT_MCH_" + runTag
	grpCode := "IT_GRP_" + runTag

	cleanup := func() {
		_, _ = db.Exec("DELETE FROM t_merchant_status_log WHERE merchant_id IN (SELECT id FROM t_merchant WHERE merchant_no LIKE 'IT_%')")
		_, _ = db.Exec("DELETE FROM t_merchant_referrer WHERE merchant_id IN (SELECT id FROM t_merchant WHERE merchant_no LIKE 'IT_%')")
		_, _ = db.Exec("DELETE FROM t_merchant_group_rel WHERE merchant_id IN (SELECT id FROM t_merchant WHERE merchant_no LIKE 'IT_%')")
		_, _ = db.Exec("DELETE FROM t_merchant_group WHERE group_code LIKE 'IT_GRP_%'")
		_, _ = db.Exec("DELETE FROM t_outbox_event WHERE payload LIKE '%IT_%'")
		_, _ = db.Exec("DELETE FROM t_merchant WHERE merchant_no LIKE 'IT_%'")
	}
	cleanup()
	defer cleanup()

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
	binPath := filepath.Join(repoRoot, "bin", "merchant_rpc")
	if _, err := os.Stat(binPath); err != nil {
		t.Fatalf("bin/merchant_rpc not found (run make build-all first): %v", err)
	}

	redisHost := strings.TrimSpace(os.Getenv("TRADE_CHANNEL_TEST_REDIS"))
	if redisHost == "" {
		redisHost = "127.0.0.1:6379"
	}

	cfgFile := filepath.Join(t.TempDir(), "merchant_test.yaml")
	cfgYAML := fmt.Sprintf(`Name: merchant.rpc.test
ListenOn: %s
DB:
  DataSource: %q
Cache:
  - Host: %s
    Type: node
`, addr, dsn, redisHost)
	if err := os.WriteFile(cfgFile, []byte(cfgYAML), 0o600); err != nil {
		t.Fatalf("write temp config: %v", err)
	}

	cmdCtx, cancelCmd := context.WithCancel(context.Background())
	defer cancelCmd()
	cmd := exec.CommandContext(cmdCtx, binPath, "-f", cfgFile)
	cmd.Dir = repoRoot
	if err := cmd.Start(); err != nil {
		t.Fatalf("start merchant_rpc: %v", err)
	}
	defer func() {
		cancelCmd()
		_ = cmd.Wait()
	}()

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		conn, dialErr := net.DialTimeout("tcp", addr, 100*time.Millisecond)
		if dialErr == nil {
			_ = conn.Close()
			break
		}
		time.Sleep(50 * time.Millisecond)
	}

	cli := merchant.NewMerchant(zrpc.MustNewClient(zrpc.RpcClientConf{
		Endpoints: []string{addr},
		NonBlock:  true,
		Timeout:   5000,
	}))
	ctx := context.Background()

	// 1. 创建总代 -> 二级代理 -> 介绍人 -> 下级商户
	rootAg, err := cli.CreateMerchant(ctx, &pb.CreateMerchantReq{
		MerchantNo: noRoot, MerchantName: "IT Root Agent", MerchantType: 1, PayinEnabled: true, PayoutEnabled: true, OperatorId: 1001,
	})
	if err != nil {
		t.Fatalf("CreateMerchant root agent: %v", err)
	}
	subAg, err := cli.CreateMerchant(ctx, &pb.CreateMerchantReq{
		MerchantNo: noSub, MerchantName: "IT Sub Agent", MerchantType: 1, AgentId: rootAg.Merchant.Id, PayinEnabled: true, PayoutEnabled: true, OperatorId: 1001,
	})
	if err != nil {
		t.Fatalf("CreateMerchant sub agent: %v", err)
	}
	refBody, err := cli.CreateMerchant(ctx, &pb.CreateMerchantReq{
		MerchantNo: noRef, MerchantName: "IT Referrer", MerchantType: 3, OperatorId: 1001,
	})
	if err != nil {
		t.Fatalf("CreateMerchant referrer: %v", err)
	}
	mch, err := cli.CreateMerchant(ctx, &pb.CreateMerchantReq{
		MerchantNo: noMerch, MerchantName: "IT Sub Merchant", MerchantType: 2, AgentId: subAg.Merchant.Id,
		PayinEnabled: true, PayoutEnabled: false, OperatorId: 1001,
	})
	if err != nil {
		t.Fatalf("CreateMerchant sub merchant: %v", err)
	}

	// 2. 创建启用商户组并关联商户 + 绑定介绍人
	grpRes, err := db.Exec("INSERT INTO t_merchant_group (group_code, group_name, status) VALUES (?, 'IT VIP Group', 1)", grpCode)
	if err != nil {
		t.Fatalf("seed t_merchant_group: %v", err)
	}
	grpID, _ := grpRes.LastInsertId()
	if _, err := db.Exec("INSERT INTO t_merchant_group_rel (merchant_id, group_id) VALUES (?, ?)", mch.Merchant.Id, grpID); err != nil {
		t.Fatalf("seed t_merchant_group_rel: %v", err)
	}

	if _, err := cli.BindReferrer(ctx, &pb.BindReferrerReq{
		MerchantId: mch.Merchant.Id, ReferrerId: refBody.Merchant.Id, CoopMode: 2, OperatorId: 1001,
	}); err != nil {
		t.Fatalf("BindReferrer failed: %v", err)
	}

	// 3. 验证 ListReferrers 与 GetMerchant 返回 group_ids
	refs, err := cli.ListReferrers(ctx, &pb.ListReferrersReq{MerchantId: mch.Merchant.Id, OnlyActive: true})
	if err != nil || len(refs.Items) != 1 || refs.Items[0].ReferrerId != refBody.Merchant.Id {
		t.Fatalf("ListReferrers failed: resp=%+v err=%v", refs, err)
	}
	gotMch, err := cli.GetMerchant(ctx, &pb.GetMerchantReq{Id: mch.Merchant.Id})
	if err != nil || len(gotMch.GroupIds) != 1 || gotMch.GroupIds[0] != uint64(grpID) {
		t.Fatalf("GetMerchant expected group_id %d, got resp=%+v err=%v", grpID, gotMch, err)
	}

	// 4. 验证 VerifyMerchantAccess：代收放行并返回 group_ids 与由近及远 agent_chain=[subAg, rootAg]；代付被关拒绝
	vaPI, err := cli.VerifyMerchantAccess(ctx, &pb.VerifyMerchantAccessReq{
		MerchantNo: noMerch, BizType: 1,
	})
	if err != nil || !vaPI.Allowed || len(vaPI.GroupIds) != 1 || vaPI.GroupIds[0] != uint64(grpID) ||
		len(vaPI.AgentChain) != 2 || vaPI.AgentChain[0] != subAg.Merchant.Id || vaPI.AgentChain[1] != rootAg.Merchant.Id {
		t.Fatalf("VerifyMerchantAccess payin unexpected: resp=%+v err=%v", vaPI, err)
	}

	vaPO, err := cli.VerifyMerchantAccess(ctx, &pb.VerifyMerchantAccessReq{
		MerchantNo: noMerch, BizType: 2,
	})
	if err != nil || vaPO.Allowed || vaPO.DenyReason != "PAYOUT_DISABLED" {
		t.Fatalf("expected PAYOUT_DISABLED, got resp=%+v err=%v", vaPO, err)
	}

	// 5. 禁用商户后 VerifyMerchantAccess 返回 MERCHANT_STATUS_RESTRICTED
	if _, err := cli.UpdateMerchantStatus(ctx, &pb.UpdateMerchantStatusReq{
		MerchantId: mch.Merchant.Id, TargetStatus: 2, Reason: "it disable", OperatorId: 1001,
	}); err != nil {
		t.Fatalf("UpdateMerchantStatus failed: %v", err)
	}
	vaDis, err := cli.VerifyMerchantAccess(ctx, &pb.VerifyMerchantAccessReq{
		MerchantId: mch.Merchant.Id, BizType: 1,
	})
	if err != nil || vaDis.Allowed || vaDis.DenyReason != "MERCHANT_STATUS_RESTRICTED" {
		t.Fatalf("expected MERCHANT_STATUS_RESTRICTED, got resp=%+v err=%v", vaDis, err)
	}
}
