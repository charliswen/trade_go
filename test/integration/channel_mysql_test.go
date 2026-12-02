package integration_test

import (
	"context"
	"database/sql"
	"encoding/base64"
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

// TestChannelRPCEndToEndWithMySQL 启动真实 channel_rpc 服务连接本地 MySQL trade_channel 实库，
// 端到端验证：适配器元数据自声明 -> 通道主表增改（含支持国家/币种配置与精确筛选）-> 子商户 MID AES-256-GCM 加密入库
// -> 通道产品范围一致性校验 -> 智能路由选路与排除 -> 沙盒通道代收/查单/退款/代付/回执(URL+PNG)/取消/余额全链路
// -> 基准汇率直查/倒数/USD 交叉换算，并在测试结束后自动清理全部测试数据。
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
	// 使用 ISO 4217 保留测试币种码 XTS / XBA（纯 3 位大写字母，避免污染真实币种汇率）
	fxBase1 := "XTS"
	fxBase2 := "XBA"

	cleanup := func() {
		_, _ = db.Exec("DELETE FROM t_channel_payin_log WHERE channel_code LIKE 'IT_SBX_%'")
		_, _ = db.Exec("DELETE FROM t_channel_payout_log WHERE channel_code LIKE 'IT_SBX_%'")
		_, _ = db.Exec("DELETE FROM t_channel_audit_log WHERE channel_code LIKE 'IT_SBX_%'")
		_, _ = db.Exec("DELETE FROM t_channel_product WHERE product_code LIKE 'IT_PROD_%'")
		_, _ = db.Exec("DELETE FROM t_channel_account WHERE account_code LIKE 'IT_SBX_%'")
		_, _ = db.Exec("DELETE FROM t_channel WHERE channel_code LIKE 'IT_SBX_%'")
		_, _ = db.Exec("DELETE FROM t_fx_rate WHERE quote_currency IN (?, ?) OR base_currency IN (?, ?)", fxBase1, fxBase2, fxBase1, fxBase2)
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

	// 默认连接本地 Redis（支持通过 TRADE_CHANNEL_TEST_REDIS 覆盖，同步验证 L2 缓存与 Pub/Sub 热更新）
	redisHost := strings.TrimSpace(os.Getenv("TRADE_CHANNEL_TEST_REDIS"))
	if redisHost == "" {
		redisHost = "127.0.0.1:6379"
	}

	// 32 字节（64 位 hex）测试专用 AES-256-GCM 主密钥，仅用于本次集成测试进程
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

	// 1. 验证适配器元数据自声明（应包含 sandbox_psp 与完整 ConfigSchema）
	metaResp, err := cli.ListAdapterMetadata(ctx, &pb.ListAdapterMetadataReq{})
	if err != nil {
		t.Fatalf("ListAdapterMetadata failed: %v", err)
	}
	foundSandbox := false
	for _, it := range metaResp.Items {
		if it.Code == "sandbox_psp" && len(it.ConfigSchema) > 0 && it.Capabilities.SupportsPayoutReceipt {
			foundSandbox = true
		}
	}
	if !foundSandbox {
		t.Fatalf("sandbox_psp metadata missing or incomplete: %+v", metaResp.Items)
	}

	// 2. 新增两个通道：区域限定（BR,MX / BRL,MXN,USD）与全球通配（* / *）
	upLatam, err := cli.UpsertChannel(ctx, &pb.UpsertChannelReq{
		ChannelCode:         chLatam,
		ChannelName:         "Integration Sandbox LATAM",
		ChannelType:         4,
		AdapterCode:         "sandbox_psp",
		SupportedCountries:  []string{"br", "mx"},
		SupportedCurrencies: []string{"brl", "mxn", "usd"},
		Env:                 1,
		ApiBaseUrl:          "https://sandbox.local/latam",
		CallbackDomain:      "https://cb.local",
		ReturnDomain:        "https://ret.local",
		Status:              1,
		OperatorId:          1001,
	})
	if err != nil {
		t.Fatalf("UpsertChannel LATAM failed: %v", err)
	}
	if strings.Join(upLatam.Channel.SupportedCountries, ",") != "BR,MX" ||
		strings.Join(upLatam.Channel.SupportedCurrencies, ",") != "BRL,MXN,USD" {
		t.Fatalf("unexpected normalized channel scope: %+v", upLatam.Channel)
	}

	if _, err := cli.UpsertChannel(ctx, &pb.UpsertChannelReq{
		ChannelCode:         chGlobal,
		ChannelName:         "Integration Sandbox Global",
		ChannelType:         4,
		AdapterCode:         "sandbox_psp",
		SupportedCountries:  []string{"*"},
		SupportedCurrencies: []string{"*"},
		Env:                 1,
		Status:              1,
		OperatorId:          1001,
	}); err != nil {
		t.Fatalf("UpsertChannel GLOBAL failed: %v", err)
	}

	// 3. 验证 ListChannels 按国家 + 币种筛选：BR+BRL 命中 LATAM 与 GLOBAL，JP+JPY 仅命中 GLOBAL（排除 LATAM）
	brResp, err := cli.ListChannels(ctx, &pb.ListChannelsReq{
		Page: 1, PageSize: 50, Status: 1, CountryCode: "BR", Currency: "BRL", Keyword: kwPrefix,
	})
	if err != nil {
		t.Fatalf("ListChannels BR/BRL failed: %v", err)
	}
	if len(brResp.Items) != 2 {
		t.Fatalf("expected 2 channels for BR/BRL, got %d (%+v)", len(brResp.Items), brResp.Items)
	}

	jpResp, err := cli.ListChannels(ctx, &pb.ListChannelsReq{
		Page: 1, PageSize: 50, Status: 1, CountryCode: "JP", Currency: "JPY", Keyword: kwPrefix,
	})
	if err != nil {
		t.Fatalf("ListChannels JP/JPY failed: %v", err)
	}
	if len(jpResp.Items) != 1 || jpResp.Items[0].ChannelCode != chGlobal {
		t.Fatalf("expected only %s for JP/JPY, got %+v", chGlobal, jpResp.Items)
	}

	// 4. 新增子商户 MID 并验证敏感字段经 AES-256-GCM 加密落库且列表接口不泄漏明文
	const secretAPIKey = "sbx_live_secret_key_998877"
	const secretWebhook = "sbx_wh_secret_554433"
	cfgJSON := fmt.Sprintf(`{"merchant_no":"M_IT_01","api_key":%q,"webhook_secret":%q,"default_scenario":"PENDING"}`, secretAPIKey, secretWebhook)
	accResp, err := cli.UpsertChannelAccount(ctx, &pb.UpsertChannelAccountReq{
		AccountCode:        acctLatam,
		ChannelCode:        chLatam,
		AccountName:        "LATAM Sandbox MID 01",
		Mid:                "M_IT_01",
		ConfigJson:         cfgJSON,
		SettlementCurrency: "USD",
		Weight:             150,
		Status:             1,
		OperatorId:         1001,
	})
	if err != nil {
		t.Fatalf("UpsertChannelAccount failed: %v", err)
	}
	if !accResp.Account.HasCredentials {
		t.Fatalf("expected HasCredentials=true, got %+v", accResp.Account)
	}

	var dbCipher, dbExtra string
	if err := db.QueryRow("SELECT COALESCE(credentials_ciphertext,''), COALESCE(extra_config,'') FROM t_channel_account WHERE account_code = ?", acctLatam).Scan(&dbCipher, &dbExtra); err != nil {
		t.Fatalf("inspect db ciphertext: %v", err)
	}
	if !strings.HasPrefix(dbCipher, "v1:") || strings.Contains(dbCipher, secretAPIKey) || strings.Contains(dbExtra, secretAPIKey) {
		t.Fatalf("credentials not properly encrypted! cipher=%q extra=%q", dbCipher, dbExtra)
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

	// 6. 智能路由选路验证（命中、超限过滤、排除通道）
	routeResp, err := cli.SelectRoute(ctx, &pb.SelectRouteReq{
		TraceId: "tr-route-1", BizType: 1, MerchantId: 990001, MethodCode: "PIX",
		CountryCode: "BR", Currency: "BRL", Amount: "100.00",
	})
	if err != nil {
		t.Fatalf("SelectRoute failed: %v", err)
	}
	if len(routeResp.Candidates) == 0 || routeResp.Candidates[0].AccountCode != acctLatam {
		t.Fatalf("expected %s to be routed, got %+v", acctLatam, routeResp.Candidates)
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
			t.Fatalf("excluded channel %s still returned in %+v", chLatam, routeEx.Candidates)
		}
	}

	// 7. 沙盒通道真实加密凭据调度全链路：代收(尾数 .01 秒成功) -> 查单 -> 退款 -> 查退款
	piResp, err := cli.CreatePayin(ctx, &pb.CreatePayinReq{
		TraceId: "tr-pi-1", OrderNo: "PI_CH_IT_01", MerchantId: 990001,
		ChannelCode: chLatam, AccountCode: acctLatam, MethodCode: "PIX",
		CountryCode: "BR", Currency: "BRL", MinorUnit: 2, Amount: "100.01",
		ClientIp: "203.0.113.10", ReturnUrl: "https://ret.local/ok", NotifyUrl: "https://cb.local/pi",
	})
	if err != nil || piResp.StandardStatus != "SUCCESS" || piResp.ChannelLogId == 0 {
		t.Fatalf("CreatePayin unexpected result: resp=%+v err=%v", piResp, err)
	}

	qpiResp, err := cli.QueryPayin(ctx, &pb.QueryPayinReq{
		TraceId: "tr-qpi-1", OrderNo: "PI_CH_IT_01", ChannelOrderNo: piResp.ChannelOrderNo,
		ChannelCode: chLatam, AccountCode: acctLatam, Currency: "BRL",
	})
	if err != nil || qpiResp.StandardStatus != "SUCCESS" {
		t.Fatalf("QueryPayin unexpected result: resp=%+v err=%v", qpiResp, err)
	}

	rfResp, err := cli.CreateRefund(ctx, &pb.CreateRefundReq{
		TraceId: "tr-rf-1", RefundNo: "RF_CH_IT_01", OrderNo: "PI_CH_IT_01",
		ChannelOrderNo: piResp.ChannelOrderNo, ChannelCode: chLatam, AccountCode: acctLatam,
		Currency: "BRL", MinorUnit: 2, Amount: "50.01", Reason: "it test",
	})
	if err != nil || rfResp.StandardStatus != "SUCCESS" {
		t.Fatalf("CreateRefund unexpected result: resp=%+v err=%v", rfResp, err)
	}
	qrfResp, err := cli.QueryRefund(ctx, &pb.QueryRefundReq{
		TraceId: "tr-qrf-1", RefundNo: "RF_CH_IT_01", ChannelRefundNo: rfResp.ChannelRefundNo,
		OrderNo: "PI_CH_IT_01", ChannelOrderNo: piResp.ChannelOrderNo,
		ChannelCode: chLatam, AccountCode: acctLatam, Currency: "BRL",
	})
	if err != nil || qrfResp.StandardStatus != "SUCCESS" {
		t.Fatalf("QueryRefund unexpected result: resp=%+v err=%v", qrfResp, err)
	}

	// 8. 沙盒代付：成功单回执(URL & PNG Base64) + 处理中单取消 + 余额查询
	poSucc, err := cli.CreatePayout(ctx, &pb.CreatePayoutReq{
		TraceId: "tr-po-1", OrderNo: "PO_CH_IT_01", MerchantId: 990001,
		ChannelCode: chLatam, AccountCode: acctLatam, MethodCode: "PIX",
		CountryCode: "BR", Currency: "BRL", MinorUnit: 2, Amount: "200.01",
		BankCode: "PIX", AccountNo: "12345678901", AccountName: "Alice", NotifyUrl: "https://cb.local/po",
	})
	if err != nil || poSucc.StandardStatus != "SUCCESS" {
		t.Fatalf("CreatePayout success case failed: resp=%+v err=%v", poSucc, err)
	}
	rcptImg, err := cli.GetPayoutReceipt(ctx, &pb.GetPayoutReceiptReq{
		TraceId: "tr-rcpt-1", OrderNo: "PO_CH_IT_01", ChannelOrderNo: poSucc.ChannelOrderNo,
		ChannelCode: chLatam, AccountCode: acctLatam, Currency: "BRL", Format: "IMAGE",
	})
	if err != nil || rcptImg.ReceiptType != "BASE64" || rcptImg.ContentType != "image/png" {
		t.Fatalf("GetPayoutReceipt IMAGE failed: resp=%+v err=%v", rcptImg, err)
	}
	pngBytes, decErr := base64.StdEncoding.DecodeString(rcptImg.ContentBase64)
	if decErr != nil || len(pngBytes) < 8 || string(pngBytes[:4]) != "\x89PNG" {
		t.Fatalf("receipt base64 is not valid PNG: err=%v len=%d", decErr, len(pngBytes))
	}

	poPend, err := cli.CreatePayout(ctx, &pb.CreatePayoutReq{
		TraceId: "tr-po-2", OrderNo: "PO_CH_IT_02", MerchantId: 990001,
		ChannelCode: chLatam, AccountCode: acctLatam, MethodCode: "PIX",
		CountryCode: "BR", Currency: "BRL", MinorUnit: 2, Amount: "120.00",
		BankCode: "PIX", AccountNo: "12345678901", AccountName: "Bob", NotifyUrl: "https://cb.local/po",
	})
	if err != nil || poPend.StandardStatus != "PENDING" {
		t.Fatalf("CreatePayout pending case failed: resp=%+v err=%v", poPend, err)
	}
	cancelResp, err := cli.CancelPayout(ctx, &pb.CancelPayoutReq{
		TraceId: "tr-cancel-1", OrderNo: "PO_CH_IT_02", ChannelOrderNo: poPend.ChannelOrderNo,
		ChannelCode: chLatam, AccountCode: acctLatam, Currency: "BRL", Reason: "user cancelled", OperatorId: 1001,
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

	// 9. 基准汇率查询（同币种、直查、倒数、USD 交叉汇率）
	nowUTC := time.Now().UTC().Format("2006-01-02 15:04:05")
	if _, err := db.Exec(
		"INSERT INTO t_fx_rate (base_currency, quote_currency, rate, source, effective_at, status) VALUES ('USD',?,5.00000000,'MANUAL',?,1), ('USD',?,2.50000000,'MANUAL',?,1)",
		fxBase1, nowUTC, fxBase2, nowUTC,
	); err != nil {
		t.Fatalf("seed t_fx_rate: %v", err)
	}

	fxIdent, err := cli.GetFxRate(ctx, &pb.GetFxRateReq{BaseCurrency: "USD", QuoteCurrency: "USD"})
	if err != nil || fxIdent.Rate != "1.00000000" {
		t.Fatalf("GetFxRate identity failed: resp=%+v err=%v", fxIdent, err)
	}
	fxDirect, err := cli.GetFxRate(ctx, &pb.GetFxRateReq{BaseCurrency: "USD", QuoteCurrency: fxBase1})
	if err != nil || fxDirect.Rate != "5.00000000" {
		t.Fatalf("GetFxRate direct failed: resp=%+v err=%v", fxDirect, err)
	}
	fxInv, err := cli.GetFxRate(ctx, &pb.GetFxRateReq{BaseCurrency: fxBase1, QuoteCurrency: "USD"})
	if err != nil || fxInv.Rate != "0.20000000" {
		t.Fatalf("GetFxRate inverse failed: resp=%+v err=%v", fxInv, err)
	}
	fxCross, err := cli.GetFxRate(ctx, &pb.GetFxRateReq{BaseCurrency: fxBase1, QuoteCurrency: fxBase2})
	if err != nil || fxCross.Rate != "0.50000000" || fxCross.Source != "USD_CROSS" {
		t.Fatalf("GetFxRate cross pivot failed: resp=%+v err=%v", fxCross, err)
	}
}
