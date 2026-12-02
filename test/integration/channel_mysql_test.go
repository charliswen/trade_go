package integration_test

import (
	"context"
	"database/sql"
	"encoding/json"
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
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/charliswen/trade_go/app/channel/rpc/channel"
	"github.com/charliswen/trade_go/app/channel/rpc/pb"
)

// TestChannelRPCEndToEndWithMySQL 启动真实 channel_rpc 服务连接本地 MySQL trade_channel 实库与 Redis，
// 端到端验证：适配器元数据 -> 通道配置（支持国家/币种配置与筛选）-> 零配置子商户 MID 入库
// -> 通道产品范围一致性校验 -> 智能路由选路与排除 -> 沙盒代收(PENDING + 收银台链接)/收银台成功回调/退款
// -> 沙盒代付(PENDING)/手动部分成功回调/取消/回执单/余额全链路，并在测试结束后自动清理全部测试数据。
// 当未设置 TRADE_CHANNEL_TEST_DSN 环境变量时自动跳过（保障无库 CI 稳定通过）。
func TestChannelRPCEndToEndWithMySQL(t *testing.T) {
	dsn := os.Getenv("TRADE_CHANNEL_TEST_DSN")
	if dsn == "" {
		t.Skip("TRADE_CHANNEL_TEST_DSN not set; skipping real MySQL channel integration test")
	}

	db, err := sql.Open("mysql", dsn)
	if err != nil {
		t.Fatalf("open mysql: %v", err)
	}
	defer db.Close()
	if err := db.Ping(); err != nil {
		t.Fatalf("ping mysql: %v", err)
	}

	// 每轮使用独立后缀，避免多次重复执行 E2E 时命中上一轮残留的 Redis 行缓存
	runTag := fmt.Sprintf("%d", time.Now().UnixNano()%1000000)
	chLatam := "IT_SBX_LATAM_" + runTag
	chGlobal := "IT_SBX_GLOBAL_" + runTag
	acctLatam := "IT_SBX_MID_" + runTag
	prodPayin := "IT_PROD_PIX_IN_" + runTag
	prodPayout := "IT_PROD_PIX_OUT_" + runTag
	kwPrefix := "IT_SBX_"

	cleanup := func() {
		_, _ = db.Exec("DELETE FROM t_channel_payin_log WHERE channel_code LIKE 'IT_SBX_%'")
		_, _ = db.Exec("DELETE FROM t_channel_payout_log WHERE channel_code LIKE 'IT_SBX_%'")
		_, _ = db.Exec("DELETE FROM t_channel_audit_log WHERE channel_code LIKE 'IT_SBX_%' OR channel_code = 'GLOBAL_DOMAIN_POOL'")
		_, _ = db.Exec("DELETE FROM t_channel_domain_pool WHERE domain_name LIKE 'IT_DOM_%'")
		_, _ = db.Exec("DELETE FROM t_channel_product WHERE product_code LIKE 'IT_PROD_%'")
		_, _ = db.Exec("DELETE FROM t_channel_account WHERE account_code LIKE 'IT_SBX_%'")
		_, _ = db.Exec("DELETE FROM t_channel WHERE channel_code LIKE 'IT_SBX_%'")
	}
	cleanup()
	defer cleanup()

	// 分配空闲本地端口启动真实 channel_rpc 二进制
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
	binPath := filepath.Join(repoRoot, "bin", "channel_rpc")
	if _, err := os.Stat(binPath); err != nil {
		t.Fatalf("bin/channel_rpc not found (run make build-all first): %v", err)
	}

	redisHost := strings.TrimSpace(os.Getenv("TRADE_CHANNEL_TEST_REDIS"))
	if redisHost == "" {
		redisHost = "127.0.0.1:6379"
	}

	const testKeyHex = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	cfgFile := filepath.Join(t.TempDir(), "channel_test.yaml")
	cfgYAML := fmt.Sprintf(`Name: channel.rpc.test
ListenOn: %s
DB:
  DataSource: %q
Cache:
  - Host: %s
    Type: node
CredentialCrypto:
  CurrentVersion: v1
  Keys:
    v1: %s
HotCache:
  AccountTTLSeconds: 60
  RuleTTLSeconds: 60
  RedisTTLSeconds: 300
`, addr, dsn, redisHost, testKeyHex)
	if err := os.WriteFile(cfgFile, []byte(cfgYAML), 0o600); err != nil {
		t.Fatalf("write temp config: %v", err)
	}

	cmdCtx, cancelCmd := context.WithCancel(context.Background())
	defer cancelCmd()
	cmd := exec.CommandContext(cmdCtx, binPath, "-f", cfgFile)
	cmd.Dir = repoRoot
	if err := cmd.Start(); err != nil {
		t.Fatalf("start channel_rpc: %v", err)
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

	cli := channel.NewChannel(zrpc.MustNewClient(zrpc.RpcClientConf{
		Endpoints: []string{addr},
		NonBlock:  true,
		Timeout:   5000,
	}))
	ctx := context.Background()

	// 1. 验证适配器元数据仅包含极简零配置 sandbox
	metaResp, err := cli.ListAdapterMetadata(ctx, &pb.ListAdapterMetadataReq{})
	if err != nil {
		t.Fatalf("ListAdapterMetadata failed: %v", err)
	}
	foundSandbox := false
	for _, it := range metaResp.Items {
		if it.Code == "sandbox" && len(it.ConfigSchema) == 0 && it.Capabilities.SupportsPartialPayout {
			foundSandbox = true
		}
	}
	if !foundSandbox {
		t.Fatalf("expected zero-config sandbox metadata, got %+v", metaResp.Items)
	}

	// 2. 新增两个通道：校验非法白名单 IP 被拒绝；LATAM 配置回调白名单 10.99.0.0/16，留空域名以验证域名池热更新
	if _, err := cli.UpsertChannel(ctx, &pb.UpsertChannelReq{
		ChannelCode:        "IT_SBX_BAD_WL",
		ChannelName:        "Bad Whitelist",
		AdapterCode:        "sandbox",
		WebhookIpWhitelist: "192.168.1.999",
		Env:                1,
		Status:             1,
	}); status.Code(err) != codes.InvalidArgument {
		t.Fatalf("expected InvalidArgument for malformed webhook_ip_whitelist, got %v", err)
	}

	upLatam, err := cli.UpsertChannel(ctx, &pb.UpsertChannelReq{
		ChannelCode:         chLatam,
		ChannelName:         "Integration Sandbox LATAM",
		ChannelType:         4,
		AdapterCode:         "sandbox",
		SupportedCountries:  []string{"br", "mx"},
		SupportedCurrencies: []string{"brl", "mxn", "usd"},
		WebhookIpWhitelist:  "10.99.1.5/16",
		Env:                 1,
		Status:              1,
		OperatorId:          1001,
	})
	if err != nil {
		t.Fatalf("UpsertChannel LATAM failed: %v", err)
	}
	if upLatam.Channel.WebhookIpWhitelist != "10.99.0.0/16" {
		t.Fatalf("expected canonical CIDR 10.99.0.0/16, got %q", upLatam.Channel.WebhookIpWhitelist)
	}
	if strings.Join(upLatam.Channel.SupportedCountries, ",") != "BR,MX" ||
		strings.Join(upLatam.Channel.SupportedCurrencies, ",") != "BRL,MXN,USD" {
		t.Fatalf("unexpected normalized channel scope: %+v", upLatam.Channel)
	}

	if _, err := cli.UpsertChannel(ctx, &pb.UpsertChannelReq{
		ChannelCode:         chGlobal,
		ChannelName:         "Integration Sandbox Global",
		ChannelType:         4,
		AdapterCode:         "sandbox",
		SupportedCountries:  []string{"*"},
		SupportedCurrencies: []string{"*"},
		Env:                 1,
		Status:              1,
		OperatorId:          1001,
	}); err != nil {
		t.Fatalf("UpsertChannel GLOBAL failed: %v", err)
	}

	// 3. 验证 ListChannels 按国家 + 币种筛选
	brResp, err := cli.ListChannels(ctx, &pb.ListChannelsReq{
		Page: 1, PageSize: 50, Status: 1, CountryCode: "BR", Currency: "BRL", Keyword: kwPrefix,
	})
	if err != nil || len(brResp.Items) != 2 {
		t.Fatalf("expected 2 channels for BR/BRL, got resp=%+v err=%v", brResp, err)
	}

	jpResp, err := cli.ListChannels(ctx, &pb.ListChannelsReq{
		Page: 1, PageSize: 50, Status: 1, CountryCode: "JP", Currency: "JPY", Keyword: kwPrefix,
	})
	if err != nil || len(jpResp.Items) != 1 || jpResp.Items[0].ChannelCode != chGlobal {
		t.Fatalf("expected only %s for JP/JPY, got resp=%+v err=%v", chGlobal, jpResp, err)
	}

	// 4. 零配置新增沙盒子商户 MID（无需传 config_json）
	if _, err := cli.UpsertChannelAccount(ctx, &pb.UpsertChannelAccountReq{
		AccountCode:        acctLatam,
		ChannelCode:        chLatam,
		AccountName:        "LATAM Sandbox MID 01",
		SettlementCurrency: "BRL",
		Weight:             150,
		Status:             1,
		OperatorId:         1001,
	}); err != nil {
		t.Fatalf("UpsertChannelAccount failed: %v", err)
	}

	acctsResp, err := cli.ListChannelAccounts(ctx, &pb.ListChannelAccountsReq{ChannelCode: chLatam, Status: 1})
	if err != nil || len(acctsResp.Items) != 1 || acctsResp.Items[0].AccountCode != acctLatam {
		t.Fatalf("ListChannelAccounts failed: resp=%+v err=%v", acctsResp, err)
	}

	// 5. 新增通道产品：验证超范围国家被拦截，合规产品入库成功
	if _, err := cli.UpsertChannelProduct(ctx, &pb.UpsertChannelProductReq{
		ProductCode: "IT_PROD_INVALID_JP",
		AccountCode: acctLatam,
		BizType:     1,
		MethodCode:  "PIX",
		CountryCode: "JP",
		Currency:    "BRL",
		Status:      1,
	}); status.Code(err) != codes.InvalidArgument {
		t.Fatalf("expected InvalidArgument for unsupported country JP on LATAM channel, got %v", err)
	}

	if _, err := cli.UpsertChannelProduct(ctx, &pb.UpsertChannelProductReq{
		ProductCode:   prodPayin,
		AccountCode:   acctLatam,
		BizType:       1,
		MethodCode:    "PIX",
		CountryCode:   "BR",
		Currency:      "BRL",
		MinAmount:     "10.00",
		MaxAmount:     "5000.00",
		SupportRefund: true,
		Status:        1,
		OperatorId:    1001,
	}); err != nil {
		t.Fatalf("UpsertChannelProduct payin failed: %v", err)
	}
	if _, err := cli.UpsertChannelProduct(ctx, &pb.UpsertChannelProductReq{
		ProductCode: prodPayout,
		AccountCode: acctLatam,
		BizType:     2,
		MethodCode:  "PIX",
		CountryCode: "BR",
		Currency:    "BRL",
		MinAmount:   "10.00",
		MaxAmount:   "5000.00",
		Status:      1,
		OperatorId:  1001,
	}); err != nil {
		t.Fatalf("UpsertChannelProduct payout failed: %v", err)
	}

	// 6. 智能路由选路与排除验证（通道与域名池均未配域名时为空，配置域名池后热更生效）
	routeResp, err := cli.SelectRoute(ctx, &pb.SelectRouteReq{
		TraceId: "tr-route-1", BizType: 1, MerchantId: 990001, MethodCode: "PIX",
		CountryCode: "BR", Currency: "BRL", Amount: "100.00",
	})
	if err != nil || len(routeResp.Candidates) == 0 || routeResp.Candidates[0].AccountCode != acctLatam {
		t.Fatalf("expected %s to be routed, got resp=%+v err=%v", acctLatam, routeResp, err)
	}

	routeEx, err := cli.SelectRoute(ctx, &pb.SelectRouteReq{
		TraceId: "tr-route-ex", BizType: 1, MerchantId: 990001, MethodCode: "PIX",
		CountryCode: "BR", Currency: "BRL", Amount: "100.00", ExcludeChannels: []string{chLatam},
	})
	if err != nil {
		t.Fatalf("SelectRoute with exclude failed: %v", err)
	}
	for _, c := range routeEx.Candidates {
		if c.ChannelCode == chLatam {
			t.Fatalf("excluded channel %s still returned", chLatam)
		}
	}

	// 7. 沙盒代收全链路：未配置域名池时返回相对路径 -> 收银台按钮触发成功回调 -> 退款
	piResp, err := cli.CreatePayin(ctx, &pb.CreatePayinReq{
		TraceId: "tr-pi-1", OrderNo: "PI_CH_IT_01", MerchantId: 990001,
		ChannelCode: chLatam, AccountCode: acctLatam, MethodCode: "PIX",
		CountryCode: "BR", Currency: "BRL", MinorUnit: 2, Amount: "100.01",
		ClientIp: "203.0.113.10", ReturnUrl: "https://ret.local/ok", NotifyUrl: "https://cb.local/pi",
	})
	if err != nil || piResp.StandardStatus != "PENDING" || !strings.HasSuffix(piResp.PayUrl, "/sandbox/payin/PI_CH_IT_01") || piResp.ChannelLogId == 0 {
		t.Fatalf("CreatePayin unexpected result: resp=%+v err=%v", piResp, err)
	}

	payinCbBody, _ := json.Marshal(map[string]any{
		"biz_type": 1, "order_no": "PI_CH_IT_01", "status": "SUCCESS", "currency": "BRL", "amount": "100.01",
	})
	// 非白名单 IP 必须被统一拦截返回 PermissionDenied
	if _, err := cli.ParseCallback(ctx, &pb.ParseCallbackReq{
		TraceId: "tr-cb-pi-deny", BizType: 1, ChannelCode: chLatam, AccountCode: acctLatam,
		SourceIp: "203.0.113.5", RawBody: payinCbBody,
	}); status.Code(err) != codes.PermissionDenied {
		t.Fatalf("expected PermissionDenied for unlisted webhook IP, got %v", err)
	}
	payinCbResp, err := cli.ParseCallback(ctx, &pb.ParseCallbackReq{
		TraceId: "tr-cb-pi", BizType: 1, ChannelCode: chLatam, AccountCode: acctLatam,
		SourceIp: "10.99.2.8", RawBody: payinCbBody,
	})
	if err != nil || payinCbResp.StandardStatus != "SUCCESS" || payinCbResp.AckBody != "SUCCESS" {
		t.Fatalf("ParseCallback payin failed: resp=%+v err=%v", payinCbResp, err)
	}

	rfResp, err := cli.CreateRefund(ctx, &pb.CreateRefundReq{
		TraceId: "tr-rf-1", RefundNo: "RF_CH_IT_01", OrderNo: "PI_CH_IT_01",
		ChannelOrderNo: piResp.ChannelOrderNo, ChannelCode: chLatam, AccountCode: acctLatam,
		Currency: "BRL", MinorUnit: 2, Amount: "50.00", Reason: "it test",
	})
	if err != nil || rfResp.StandardStatus != "PENDING" {
		t.Fatalf("CreateRefund unexpected result: resp=%+v err=%v", rfResp, err)
	}

	// 8. 沙盒代付全链路：拉单返回 PENDING -> 后台手动模拟部分成功回调 -> 回执单 -> 取消 -> 余额
	poResp, err := cli.CreatePayout(ctx, &pb.CreatePayoutReq{
		TraceId: "tr-po-1", OrderNo: "PO_CH_IT_01", MerchantId: 990001,
		ChannelCode: chLatam, AccountCode: acctLatam, MethodCode: "PIX",
		CountryCode: "BR", Currency: "BRL", MinorUnit: 2, Amount: "500.00",
		BankCode: "PIX", AccountNo: "12345678901", AccountName: "Alice", NotifyUrl: "https://cb.local/po",
	})
	if err != nil || poResp.StandardStatus != "PENDING" || !poResp.Cancelable {
		t.Fatalf("CreatePayout unexpected result: resp=%+v err=%v", poResp, err)
	}

	payoutCbBody, _ := json.Marshal(map[string]any{
		"biz_type": 2, "order_no": "PO_CH_IT_01", "status": "PARTIAL_SUCCESS",
		"currency": "BRL", "amount": "500.00", "success_amount": "300.00", "bank_reference_no": "UTR_IT_01",
	})
	payoutCbResp, err := cli.ParseCallback(ctx, &pb.ParseCallbackReq{
		TraceId: "tr-cb-po", BizType: 2, ChannelCode: chLatam, AccountCode: acctLatam,
		SourceIp: "10.99.2.8", RawBody: payoutCbBody,
	})
	if err != nil || payoutCbResp.StandardStatus != "PARTIAL_SUCCESS" || payoutCbResp.SuccessAmount != "300" {
		t.Fatalf("ParseCallback partial payout failed: resp=%+v err=%v", payoutCbResp, err)
	}

	rcptResp, err := cli.GetPayoutReceipt(ctx, &pb.GetPayoutReceiptReq{
		TraceId: "tr-rcpt-1", OrderNo: "PO_CH_IT_01", ChannelOrderNo: poResp.ChannelOrderNo,
		ChannelCode: chLatam, AccountCode: acctLatam, Currency: "BRL",
	})
	if err != nil || rcptResp.ReceiptType != "URL" || !strings.Contains(rcptResp.ReceiptUrl, "/sandbox/receipt/PO_CH_IT_01") {
		t.Fatalf("GetPayoutReceipt failed: resp=%+v err=%v", rcptResp, err)
	}

	cancelResp, err := cli.CancelPayout(ctx, &pb.CancelPayoutReq{
		TraceId: "tr-cancel-1", OrderNo: "PO_CH_IT_02", ChannelCode: chLatam, AccountCode: acctLatam,
		Currency: "BRL", Reason: "manual cancel", OperatorId: 1001,
	})
	if err != nil || !cancelResp.Cancelled || cancelResp.StandardStatus != "FINAL_FAIL" {
		t.Fatalf("CancelPayout failed: resp=%+v err=%v", cancelResp, err)
	}

	balResp, err := cli.QueryBalance(ctx, &pb.QueryBalanceReq{
		TraceId: "tr-bal-1", ChannelCode: chLatam, AccountCode: acctLatam, Currency: "BRL",
	})
	if err != nil || balResp.Currency != "BRL" || balResp.Available == "" {
		t.Fatalf("QueryBalance failed: resp=%+v err=%v", balResp, err)
	}

	// 9. 验证数据库域名池零重启热更新（v1 -> v2 在不重启 channel_rpc 情况下毫秒级生效）
	domName := "IT_DOM_CHK_" + runTag
	if _, err := cli.UpsertChannelDomain(ctx, &pb.UpsertChannelDomainReq{
		DomainName: domName, DomainType: 3, DomainUrl: "https://db-hot-v1.tradego.test", Status: 1, OperatorId: 1001,
	}); err != nil {
		t.Fatalf("UpsertChannelDomain v1 failed: %v", err)
	}
	domList, err := cli.ListChannelDomains(ctx, &pb.ListChannelDomainsReq{DomainType: 3, Status: 1})
	if err != nil || len(domList.Items) == 0 {
		t.Fatalf("ListChannelDomains failed: resp=%+v err=%v", domList, err)
	}
	piHot1, err := cli.CreatePayin(ctx, &pb.CreatePayinReq{
		TraceId: "tr-hot-1", OrderNo: "PI_CH_HOT_01", MerchantId: 990001,
		ChannelCode: chLatam, AccountCode: acctLatam, MethodCode: "PIX",
		CountryCode: "BR", Currency: "BRL", MinorUnit: 2, Amount: "88.00",
	})
	if err != nil || piHot1.PayUrl != "https://db-hot-v1.tradego.test/sandbox/payin/PI_CH_HOT_01" {
		t.Fatalf("expected DB hot domain v1 immediately without restart, got resp=%+v err=%v", piHot1, err)
	}

	// 再次修改域名为 v2，验证无需重启再次即时切换
	if _, err := cli.UpsertChannelDomain(ctx, &pb.UpsertChannelDomainReq{
		DomainName: domName, DomainType: 3, DomainUrl: "https://db-hot-v2.tradego.test", Status: 1, OperatorId: 1001,
	}); err != nil {
		t.Fatalf("UpsertChannelDomain v2 failed: %v", err)
	}
	piHot2, err := cli.CreatePayin(ctx, &pb.CreatePayinReq{
		TraceId: "tr-hot-2", OrderNo: "PI_CH_HOT_02", MerchantId: 990001,
		ChannelCode: chLatam, AccountCode: acctLatam, MethodCode: "PIX",
		CountryCode: "BR", Currency: "BRL", MinorUnit: 2, Amount: "99.00",
	})
	if err != nil || piHot2.PayUrl != "https://db-hot-v2.tradego.test/sandbox/payin/PI_CH_HOT_02" {
		t.Fatalf("expected DB hot domain v2 immediately without restart, got resp=%+v err=%v", piHot2, err)
	}
}
