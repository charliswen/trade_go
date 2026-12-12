package integration_test

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	_ "github.com/go-sql-driver/mysql"
	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/zrpc"

	"trade_go/app/channel/rpc/channel"
	chpb "trade_go/app/channel/rpc/pb"
	"trade_go/app/gateway/auth"
	"trade_go/app/ledger/rpc/ledger"
	ledgerpb "trade_go/app/ledger/rpc/pb"
	"trade_go/app/merchant/rpc/merchant"
	merchantpb "trade_go/app/merchant/rpc/pb"
	"trade_go/app/notify/dispatcher"
	"trade_go/app/notify/rpc/notify"
	notifypb "trade_go/app/notify/rpc/pb"
	"trade_go/app/payin/rpc/payin"
	payinpb "trade_go/app/payin/rpc/pb"
	"trade_go/app/payin/statemachine"
)

// TestPayinEndToEndFullChainWithMySQL 启动 7 个真实服务二进制（merchant_rpc / channel_rpc / ledger_rpc /
// notify_rpc / payin_rpc / gateway / webhook）连接本地 MySQL 5.7 五个隔离库与 Redis，端到端验证完整代收闭环：
//  1. 商户建档 + 代收 HMAC 密钥/IP白名单/开通产品/收费规则(3%+1.00)/回调地址配置；
//  2. 渠道沙盒通道 + 子商户 + 产品 + 通道成本规则(1%+0.20)配置；
//  3. 商户带签名调 gateway POST /api/v1/payin/orders -> 鉴权验签 -> payin_rpc 建单 -> channel_rpc 选路下单 -> 幂等重入校验；
//  4. 模拟上游回调 webhook POST /webhook/channel/payin/<ch>/<token> -> channel_rpc 验签 -> payin_rpc 推进 SUCCESS ->
//     ledger_rpc 自动入账（实付 100.00 - 手续费 4.00 = 96.00）-> notify_rpc 推送签名回调至商户 HTTP Server 收到 SUCCESS；
//  5. 发起部分退款 30.00（退款费 0.50）-> channel_rpc 退款 -> ledger_rpc 精准扣减 30.50（余额变为 65.50）-> 超退拦截校验；
//  6. 运营人工补发通知 ResendWebhook + 授权模拟回调 SendMockCallback + 人工关单 ClosePayinOrder 全验证，并在结束后彻底清理数据。
//
// 当未设置 TRADE_PAYIN_E2E_MYSQL_ADDR 环境变量（如 "root:123@tcp(127.0.0.1:3306)"）时自动跳过。
func TestPayinEndToEndFullChainWithMySQL(t *testing.T) {
	mysqlBase := strings.TrimSpace(os.Getenv("TRADE_PAYIN_E2E_MYSQL_ADDR"))
	if mysqlBase == "" {
		t.Skip("TRADE_PAYIN_E2E_MYSQL_ADDR not set; skipping 7-service Payin E2E test")
	}
	redisAddr := strings.TrimSpace(os.Getenv("TRADE_CHANNEL_TEST_REDIS"))
	if redisAddr == "" {
		redisAddr = "127.0.0.1:6379"
	}

	dsnFor := func(dbName string) string {
		return fmt.Sprintf("%s/%s?charset=utf8mb4&parseTime=true&loc=UTC", mysqlBase, dbName)
	}
	openDB := func(dbName string) *sql.DB {
		d, err := sql.Open("mysql", dsnFor(dbName))
		if err != nil {
			t.Fatalf("open %s: %v", dbName, err)
		}
		if err := d.Ping(); err != nil {
			t.Fatalf("ping %s: %v", dbName, err)
		}
		return d
	}

	dbMerchant := openDB("trade_merchant")
	defer dbMerchant.Close()
	dbChannel := openDB("trade_channel")
	defer dbChannel.Close()
	dbLedger := openDB("trade_ledger")
	defer dbLedger.Close()
	dbPayin := openDB("trade_payin")
	defer dbPayin.Close()
	dbNotify := openDB("trade_notify")
	defer dbNotify.Close()

	runTag := fmt.Sprintf("%d", (time.Now().UnixNano()/1000)%100000000)
	merchantNo := "M_E2E_" + runTag
	chCode := "E2E_SBX_CH_" + runTag
	acctCode := "E2E_SBX_ACC_" + runTag
	prodCode := "E2E_SBX_PROD_" + runTag
	costCode := "E2E_COST_" + runTag
	feeRulePayin := "E2E_FEE_PI_" + runTag
	feeRuleRefund := "E2E_FEE_RF_" + runTag
	hmacSecret := ""
	notifySignSecret := "e2e-notify-sign-secret-" + runTag

	var createdMerchantID uint64
	cleanup := func() {
		_, _ = dbNotify.Exec("DELETE FROM t_notify_payin_log WHERE order_no LIKE 'PI%' OR order_no LIKE 'RF%'")
		_, _ = dbNotify.Exec("DELETE FROM t_notify_payin_task WHERE merchant_order_no LIKE 'MORD_E2E_%'")
		_, _ = dbNotify.Exec("DELETE FROM t_notify_mock_log WHERE mock_order_no LIKE 'MOCK_E2E_%'")
		if createdMerchantID > 0 {
			_, _ = dbNotify.Exec("DELETE FROM t_notify_payin_task WHERE merchant_id = ?", createdMerchantID)
			_, _ = dbNotify.Exec("DELETE FROM t_notify_payin_log WHERE merchant_id = ?", createdMerchantID)
			_, _ = dbNotify.Exec("DELETE FROM t_notify_mock_log WHERE merchant_id = ?", createdMerchantID)
			_, _ = dbPayin.Exec("DELETE FROM t_payin_case_timeline WHERE merchant_id = ?", createdMerchantID)
			_, _ = dbPayin.Exec("DELETE FROM t_payin_refund WHERE merchant_id = ?", createdMerchantID)
			_, _ = dbPayin.Exec("DELETE FROM t_payin_order_log WHERE merchant_id = ?", createdMerchantID)
			_, _ = dbPayin.Exec("DELETE FROM t_payin_create_fail WHERE merchant_id = ?", createdMerchantID)
			_, _ = dbPayin.Exec("DELETE FROM t_payin_order WHERE merchant_id = ?", createdMerchantID)
			_, _ = dbPayin.Exec("DELETE FROM t_payin_merchant_key WHERE merchant_id = ?", createdMerchantID)
			_, _ = dbPayin.Exec("DELETE FROM t_payin_merchant_ip WHERE merchant_id = ?", createdMerchantID)
			_, _ = dbPayin.Exec("DELETE FROM t_payin_merchant_product WHERE merchant_id = ?", createdMerchantID)
			_, _ = dbPayin.Exec("DELETE FROM t_payin_merchant_webhook WHERE merchant_id = ?", createdMerchantID)
			cleanMerchantLedgerRows(dbLedger, createdMerchantID)
			_, _ = dbLedger.Exec("DELETE FROM t_outbox_event WHERE event_key LIKE 'LD%' OR event_key LIKE 'PI%'")
		}
		_, _ = dbPayin.Exec("DELETE FROM t_payin_fee_rule WHERE rule_code IN (?, ?)", feeRulePayin, feeRuleRefund)
		_, _ = dbPayin.Exec("DELETE FROM t_outbox_event WHERE event_key LIKE 'PI%' OR event_key LIKE 'RF%'")
		_, _ = dbChannel.Exec("DELETE FROM t_channel_payin_log WHERE channel_code = ?", chCode)
		_, _ = dbChannel.Exec("DELETE FROM t_channel_audit_log WHERE channel_code = ?", chCode)
		_, _ = dbChannel.Exec("DELETE FROM t_channel_cost_rule WHERE rule_code = ?", costCode)
		_, _ = dbChannel.Exec("DELETE FROM t_channel_product WHERE product_code = ?", prodCode)
		_, _ = dbChannel.Exec("DELETE FROM t_channel_account WHERE account_code = ?", acctCode)
		_, _ = dbChannel.Exec("DELETE FROM t_channel WHERE channel_code = ?", chCode)
		_, _ = dbMerchant.Exec("DELETE FROM t_merchant_audit_log WHERE merchant_id = ?", createdMerchantID)
		_, _ = dbMerchant.Exec("DELETE FROM t_merchant WHERE merchant_no = ?", merchantNo)
	}
	evictGoZeroTestCaches(t, redisAddr)
	defer func() {
		cleanup()
		evictGoZeroTestCaches(t, redisAddr)
	}()

	// 1. 启动本地商户回调接收服务器，校验签名与收到的事件
	type receivedHook struct {
		EventType string
		NotifyNo  string
		IsMock    string
		Signature string
		Timestamp string
		Body      []byte
	}
	var hookMu sync.Mutex
	var receivedHooks []receivedHook
	merchantWebhookSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		hookMu.Lock()
		receivedHooks = append(receivedHooks, receivedHook{
			EventType: r.Header.Get(dispatcher.HeaderEventType),
			NotifyNo:  r.Header.Get(dispatcher.HeaderNotifyNo),
			IsMock:    r.Header.Get(dispatcher.HeaderMockCallback),
			Signature: r.Header.Get(dispatcher.HeaderSignature),
			Timestamp: r.Header.Get(dispatcher.HeaderTimestamp),
			Body:      body,
		})
		hookMu.Unlock()
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("SUCCESS"))
	}))
	defer merchantWebhookSrv.Close()

	// 2. 分配 7 个空闲本地端口并启动全部真实二进制
	allocPort := func() int {
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatalf("alloc free port: %v", err)
		}
		port := ln.Addr().(*net.TCPAddr).Port
		_ = ln.Close()
		return port
	}

	merchantPort := allocPort()
	channelPort := allocPort()
	ledgerPort := allocPort()
	notifyPort := allocPort()
	payinPort := allocPort()
	payoutPort := allocPort() // 占位给 gateway/webhook 配置
	imPort := allocPort()     // 占位给 webhook 配置
	gatewayPort := allocPort()
	webhookPort := allocPort()

	repoRoot, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatalf("resolve repo root: %v", err)
	}
	tmpDir := t.TempDir()

	writeCfg := func(name, content string) string {
		p := filepath.Join(tmpDir, name)
		if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
			t.Fatalf("write config %s: %v", name, err)
		}
		return p
	}

	merchantCfg := writeCfg("merchant.yaml", fmt.Sprintf(`Name: merchant.rpc
Mode: test
ListenOn: 127.0.0.1:%d
DB:
  DataSource: %q
Cache:
  - Host: %s
    Type: node
`, merchantPort, dsnFor("trade_merchant"), redisAddr))

	channelCfg := writeCfg("channel.yaml", fmt.Sprintf(`Name: channel.rpc
ListenOn: 127.0.0.1:%d
Mode: dev
DB:
  DataSource: %q
Cache:
  - Host: %s
    Type: node
`, channelPort, dsnFor("trade_channel"), redisAddr))

	ledgerCfg := writeCfg("ledger.yaml", fmt.Sprintf(`Name: ledger.rpc
Mode: test
ListenOn: 127.0.0.1:%d
DB:
  DataSource: %q
Cache:
  - Host: %s
    Type: node
`, ledgerPort, dsnFor("trade_ledger"), redisAddr))

	notifyCfg := writeCfg("notify.yaml", fmt.Sprintf(`Name: notify.rpc
ListenOn: 127.0.0.1:%d
Mode: dev
DB:
  DataSource: %q
Cache:
  - Host: %s
    Type: node
Webhook:
  HTTPTimeoutMs: 5000
  SignSecret: %q
  AllowPrivateNetwork: true
  MaxRetryCount: 3
  RetryIntervalSeconds: 0
`, notifyPort, dsnFor("trade_notify"), redisAddr, notifySignSecret))

	payinCfg := writeCfg("payin.yaml", fmt.Sprintf(`Name: payin.rpc
ListenOn: 127.0.0.1:%d
Mode: dev
DB:
  DataSource: %q
Cache:
  - Host: %s
    Type: node
MerchantRpc:
  Endpoints: ["127.0.0.1:%d"]
  NonBlock: true
  Timeout: 5000
ChannelRpc:
  Endpoints: ["127.0.0.1:%d"]
  NonBlock: true
  Timeout: 10000
LedgerRpc:
  Endpoints: ["127.0.0.1:%d"]
  NonBlock: true
  Timeout: 5000
NotifyRpc:
  Endpoints: ["127.0.0.1:%d"]
  NonBlock: true
  Timeout: 8000
OrderExpireMins: 30
`, payinPort, dsnFor("trade_payin"), redisAddr, merchantPort, channelPort, ledgerPort, notifyPort))

	gatewayCfg := writeCfg("gateway.yaml", fmt.Sprintf(`Name: gateway.api
Host: 127.0.0.1
Port: %d
Auth:
  Enabled: true
  Env: 2
  MaxSkewSeconds: 300
Redis:
  Addrs: ["%s"]
MerchantRpc:
  Endpoints: ["127.0.0.1:%d"]
  NonBlock: true
  Timeout: 5000
PayinRpc:
  Endpoints: ["127.0.0.1:%d"]
  NonBlock: true
  Timeout: 10000
PayoutRpc:
  Endpoints: ["127.0.0.1:%d"]
  NonBlock: true
  Timeout: 5000
`, gatewayPort, redisAddr, merchantPort, payinPort, payoutPort))

	webhookCfg := writeCfg("webhook.yaml", fmt.Sprintf(`Name: webhook.api
Host: 127.0.0.1
Port: %d
ChannelRpc:
  Endpoints: ["127.0.0.1:%d"]
  NonBlock: true
  Timeout: 10000
PayinRpc:
  Endpoints: ["127.0.0.1:%d"]
  NonBlock: true
  Timeout: 10000
PayoutRpc:
  Endpoints: ["127.0.0.1:%d"]
  NonBlock: true
  Timeout: 5000
ImRpc:
  Endpoints: ["127.0.0.1:%d"]
  NonBlock: true
  Timeout: 5000
`, webhookPort, channelPort, payinPort, payoutPort, imPort))

	startProc := func(binName, cfgPath string, port int) {
		binPath := filepath.Join(repoRoot, "bin", binName)
		cmd := exec.Command(binPath, "-f", cfgPath)
		cmd.Dir = repoRoot
		var out bytes.Buffer
		cmd.Stdout = &out
		cmd.Stderr = &out
		if err := cmd.Start(); err != nil {
			t.Fatalf("start %s: %v", binName, err)
		}
		t.Cleanup(func() {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
		})
		addr := fmt.Sprintf("127.0.0.1:%d", port)
		deadline := time.Now().Add(8 * time.Second)
		for time.Now().Before(deadline) {
			c, err := net.DialTimeout("tcp", addr, 150*time.Millisecond)
			if err == nil {
				_ = c.Close()
				return
			}
			time.Sleep(100 * time.Millisecond)
		}
		t.Fatalf("%s did not listen on %s; logs:\n%s", binName, addr, out.String())
	}

	startProc("merchant_rpc", merchantCfg, merchantPort)
	startProc("channel_rpc", channelCfg, channelPort)
	startProc("ledger_rpc", ledgerCfg, ledgerPort)
	startProc("notify_rpc", notifyCfg, notifyPort)
	startProc("payin_rpc", payinCfg, payinPort)
	startProc("gateway", gatewayCfg, gatewayPort)
	startProc("webhook", webhookCfg, webhookPort)

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	merchantCli := merchant.NewMerchant(zrpc.MustNewClient(zrpc.RpcClientConf{Endpoints: []string{fmt.Sprintf("127.0.0.1:%d", merchantPort)}, Timeout: 5000}))
	channelCli := channel.NewChannel(zrpc.MustNewClient(zrpc.RpcClientConf{Endpoints: []string{fmt.Sprintf("127.0.0.1:%d", channelPort)}, Timeout: 8000}))
	ledgerCli := ledger.NewLedger(zrpc.MustNewClient(zrpc.RpcClientConf{Endpoints: []string{fmt.Sprintf("127.0.0.1:%d", ledgerPort)}, Timeout: 5000}))
	notifyCli := notify.NewNotify(zrpc.MustNewClient(zrpc.RpcClientConf{Endpoints: []string{fmt.Sprintf("127.0.0.1:%d", notifyPort)}, Timeout: 8000}))
	payinCli := payin.NewPayin(zrpc.MustNewClient(zrpc.RpcClientConf{Endpoints: []string{fmt.Sprintf("127.0.0.1:%d", payinPort)}, Timeout: 10000}))

	// Step 1: 创建测试商户并配置代收专属安全密钥、IP 白名单、开通产品、收费规则与默认回调地址
	mResp, err := merchantCli.CreateMerchant(ctx, &merchantpb.CreateMerchantReq{
		MerchantNo:   merchantNo,
		MerchantName: "E2E Payin Merchant " + runTag,
		MerchantType: 2, // 普通商户
		BusinessType: "GAME",
		CountryCode:  "BR",
		Timezone:     "UTC",
		Locale:       "en-US",
		PayinEnabled: true,
		OperatorId:   1001,
	})
	if err != nil || mResp.Merchant == nil {
		t.Fatalf("CreateMerchant failed: resp=%+v err=%v", mResp, err)
	}
	createdMerchantID = mResp.Merchant.Id
	cleanMerchantLedgerRows(dbLedger, createdMerchantID)
	evictGoZeroTestCaches(t, redisAddr)

	keyResp, err := payinCli.CreatePayinMerchantKey(ctx, &payinpb.CreatePayinMerchantKeyReq{
		MerchantId: createdMerchantID,
		Env:        2, // 2: Production（匹配 gateway.ResolvePayinAPIAuth）
		KeyName:    "E2E HMAC Key",
		SignAlg:    auth.SignAlgHMACSHA256,
		OperatorId: 1001,
	})
	if err != nil || keyResp.HmacSecret == "" {
		t.Fatalf("CreatePayinMerchantKey failed: resp=%+v err=%v", keyResp, err)
	}
	hmacSecret = keyResp.HmacSecret
	if _, err := payinCli.UpsertPayinMerchantIP(ctx, &payinpb.UpsertPayinMerchantIPReq{
		MerchantId: createdMerchantID, IpAddr: "127.0.0.1/32", Status: 1, OperatorId: 1001,
	}); err != nil {
		t.Fatalf("UpsertPayinMerchantIP failed: %v", err)
	}
	if _, err := payinCli.UpsertPayinMerchantProduct(ctx, &payinpb.UpsertPayinMerchantProductReq{
		MerchantId: createdMerchantID, MethodCode: "PIX", CountryCode: "BR", Currency: "BRL",
		MinAmount: "10.00", MaxAmount: "1000.00", Status: 1,
	}); err != nil {
		t.Fatalf("UpsertPayinMerchantProduct failed: %v", err)
	}
	if _, err := payinCli.UpsertPayinMerchantWebhook(ctx, &payinpb.UpsertPayinMerchantWebhookReq{
		MerchantId: createdMerchantID, NotifyUrl: merchantWebhookSrv.URL + "/callback", ReturnUrl: "https://merchant.example/return", Status: 1, OperatorId: 1001,
	}); err != nil {
		t.Fatalf("UpsertPayinMerchantWebhook failed: %v", err)
	}
	// 代收成功费率：3% + 1.00 BRL（100.00 BRL 手续费 = 4.00 BRL）
	if _, err := payinCli.UpsertPayinFeeRule(ctx, &payinpb.UpsertPayinFeeRuleReq{
		RuleCode: feeRulePayin, TargetType: 4, TargetValue: strconv.FormatUint(createdMerchantID, 10),
		FeeScene: 1, MethodCode: "PIX", Currency: "BRL", CalcMode: 3,
		Rate: "0.03", FixedFee: "1.00", Priority: 10, Status: 1,
	}); err != nil {
		t.Fatalf("UpsertPayinFeeRule payin failed: %v", err)
	}
	// 退款处理费：固定 0.50 BRL
	if _, err := payinCli.UpsertPayinFeeRule(ctx, &payinpb.UpsertPayinFeeRuleReq{
		RuleCode: feeRuleRefund, TargetType: 4, TargetValue: strconv.FormatUint(createdMerchantID, 10),
		FeeScene: 3, Currency: "BRL", CalcMode: 2, FixedFee: "0.50", Priority: 10, Status: 1,
	}); err != nil {
		t.Fatalf("UpsertPayinFeeRule refund failed: %v", err)
	}

	// Step 2: 配置内置沙盒上游通道、子商户、产品与通道成本规则（1% + 0.20）
	if _, err := channelCli.UpsertChannel(ctx, &chpb.UpsertChannelReq{
		ChannelCode: chCode, ChannelName: "E2E Sandbox BR", ChannelType: 2, AdapterCode: "sandbox",
		SupportedCountries: []string{"BR"}, SupportedCurrencies: []string{"BRL"},
		Status: 1, Env: 1, OperatorId: 1001,
	}); err != nil {
		t.Fatalf("UpsertChannel failed: %v", err)
	}
	var callbackToken string
	if err := dbChannel.QueryRow("SELECT `callback_token` FROM `t_channel` WHERE `channel_code` = ?", chCode).Scan(&callbackToken); err != nil || callbackToken == "" {
		t.Fatalf("load channel callback_token failed: token=%q err=%v", callbackToken, err)
	}
	if _, err := channelCli.UpsertChannelAccount(ctx, &chpb.UpsertChannelAccountReq{
		AccountCode: acctCode, ChannelCode: chCode, AccountName: "E2E Sandbox MID", Mid: "SBX_MID_E2E",
		Status: 1, Weight: 100, OperatorId: 1001,
	}); err != nil {
		t.Fatalf("UpsertChannelAccount failed: %v", err)
	}
	prodResp, err := channelCli.UpsertChannelProduct(ctx, &chpb.UpsertChannelProductReq{
		ProductCode: prodCode, AccountCode: acctCode, ProductName: "E2E Sandbox PIX",
		BizType: 1, MethodCode: "PIX", CountryCode: "BR", Currency: "BRL",
		MinAmount: "1.00", MaxAmount: "5000.00", SupportRefund: true, Status: 1, OperatorId: 1001,
	})
	if err != nil {
		t.Fatalf("UpsertChannelProduct failed: %v", err)
	}
	if _, err := channelCli.UpsertChannelCostRule(ctx, &chpb.UpsertChannelCostRuleReq{
		RuleCode: costCode, ChannelProductId: prodResp.Id, BizType: 1, FeeScene: 1, IsCommercial: -1,
		CalcMode: 3, Rate: "0.01", FixedFee: "0.20", Priority: 10, Status: 1, OperatorId: 1001,
	}); err != nil {
		t.Fatalf("UpsertChannelCostRule failed: %v", err)
	}

	// Step 3: 商户带真实 HMAC-SHA256 签名调用 gateway POST /api/v1/payin/orders
	callSignedGateway := func(method, path, rawQuery string, bodyObj any) (int, []byte) {
		var bodyBytes []byte
		if bodyObj != nil {
			bodyBytes, _ = json.Marshal(bodyObj)
		}
		ts := strconv.FormatInt(time.Now().UTC().Unix(), 10)
		nonce := fmt.Sprintf("nonce-%d", time.Now().UnixNano())
		canonical := auth.BuildCanonicalString(method, path, rawQuery, ts, nonce, bodyBytes)
		sig := auth.SignHMAC(hmacSecret, canonical)

		fullURL := fmt.Sprintf("http://127.0.0.1:%d%s", gatewayPort, path)
		if rawQuery != "" {
			fullURL += "?" + rawQuery
		}
		req, err := http.NewRequestWithContext(ctx, method, fullURL, bytes.NewReader(bodyBytes))
		if err != nil {
			t.Fatalf("new gateway request: %v", err)
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set(auth.HeaderMerchantNo, merchantNo)
		req.Header.Set(auth.HeaderTimestamp, ts)
		req.Header.Set(auth.HeaderNonce, nonce)
		req.Header.Set(auth.HeaderSignature, sig)

		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("call gateway %s %s: %v", method, path, err)
		}
		defer resp.Body.Close()
		respBody, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, respBody
	}

	merchantOrderNo := "MORD_E2E_" + runTag
	httpCode, createRaw := callSignedGateway(http.MethodPost, "/api/v1/payin/orders", "", map[string]any{
		"merchant_order_no": merchantOrderNo,
		"method_code":       "PIX",
		"country_code":      "BR",
		"currency":          "BRL",
		"amount":            "100.00",
		"subject":           "E2E Gold Pack",
	})
	if httpCode != http.StatusOK {
		t.Fatalf("gateway create payin failed: http=%d body=%s", httpCode, string(createRaw))
	}
	var createResp payinpb.CreatePayinOrderResp
	if err := json.Unmarshal(createRaw, &createResp); err != nil || createResp.Order == nil {
		t.Fatalf("decode gateway create payin response failed: err=%v body=%s", err, string(createRaw))
	}
	orderNo := createResp.Order.OrderNo
	if createResp.Order.Status != statemachine.OrderStatusPending || createResp.Order.PayUrl == "" {
		t.Fatalf("expected PENDING order with checkout pay_url, got %+v", createResp.Order)
	}
	if !decimal.RequireFromString(createResp.Order.MerchantFee).Equal(decimal.RequireFromString("4")) {
		t.Fatalf("expected merchant_fee=4.00 (100*3%%+1), got %s", createResp.Order.MerchantFee)
	}
	if !decimal.RequireFromString(createResp.Order.ChannelCostFee).Equal(decimal.RequireFromString("1.2")) {
		t.Fatalf("expected channel_cost_fee=1.20 (100*1%%+0.2), got %s", createResp.Order.ChannelCostFee)
	}

	// 同商户单号幂等重入校验：必须返回同一平台单号
	httpCode2, createRaw2 := callSignedGateway(http.MethodPost, "/api/v1/payin/orders", "", map[string]any{
		"merchant_order_no": merchantOrderNo,
		"method_code":       "PIX",
		"country_code":      "BR",
		"currency":          "BRL",
		"amount":            "100.00",
	})
	if httpCode2 != http.StatusOK {
		t.Fatalf("idempotent create payin failed: http=%d body=%s", httpCode2, string(createRaw2))
	}
	var createResp2 payinpb.CreatePayinOrderResp
	_ = json.Unmarshal(createRaw2, &createResp2)
	if createResp2.Order == nil || createResp2.Order.OrderNo != orderNo {
		t.Fatalf("expected idempotent order_no=%s, got %+v", orderNo, createResp2.Order)
	}

	// Step 4: 模拟上游沙盒回调推送至公网边缘 webhook -> channel_rpc 验签 -> payin_rpc 入账 -> notify_rpc 通知商户
	cbPayload, _ := json.Marshal(map[string]any{
		"biz_type":         1,
		"order_no":         orderNo,
		"channel_order_no": createResp.Order.ChannelOrderNo,
		"status":           "SUCCESS",
		"currency":         "BRL",
		"amount":           "100.00",
	})
	whURL := fmt.Sprintf("http://127.0.0.1:%d/webhook/channel/payin/%s/%s", webhookPort, chCode, callbackToken)
	whResp, err := http.Post(whURL, "application/json", bytes.NewReader(cbPayload))
	if err != nil {
		t.Fatalf("post upstream webhook: %v", err)
	}
	whBody, _ := io.ReadAll(whResp.Body)
	_ = whResp.Body.Close()
	if whResp.StatusCode != http.StatusOK {
		t.Fatalf("expected webhook 200 OK, got status=%d body=%s", whResp.StatusCode, string(whBody))
	}

	// 4a. 通过带签名 gateway 查单接口确认订单已为 SUCCESS 且已入账
	qCode, qRaw := callSignedGateway(http.MethodGet, "/api/v1/payin/orders/query", "order_no="+orderNo, nil)
	if qCode != http.StatusOK {
		t.Fatalf("gateway query payin failed: http=%d body=%s", qCode, string(qRaw))
	}
	var qResp payinpb.GetPayinOrderResp
	_ = json.Unmarshal(qRaw, &qResp)
	if qResp.Order == nil || qResp.Order.Status != statemachine.OrderStatusSuccess || qResp.Order.LedgerStatus != statemachine.LedgerStatusCredited {
		t.Fatalf("expected SUCCESS + LEDGER_CREDITED order, got %+v", qResp.Order)
	}

	// 4b. 核对 ledger_rpc 商户账户精确余额：100.00 - 4.00 = 96.00 BRL
	accResp, err := ledgerCli.GetAccount(ctx, &ledgerpb.GetAccountReq{
		OwnerType: 1, OwnerId: createdMerchantID, Currency: "BRL", AccountSubType: "MAIN",
	})
	if err != nil || accResp.Account == nil {
		t.Fatalf("ledger GetAccount failed: resp=%+v err=%v", accResp, err)
	}
	availAfterPayin := decimal.RequireFromString(accResp.Account.AvailableBalance)
	if !availAfterPayin.Equal(decimal.RequireFromString("96.00")) {
		t.Fatalf("expected merchant available_balance=96.00 after payin, got %s", availAfterPayin.String())
	}

	// 4c. 核对商户 HTTP Server 异步收到平台签名的 PAYIN_SUCCESS 回调（EnqueueWebhook 已解耦异步首推）
	var (
		hookCount int
		firstHook receivedHook
	)
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		hookMu.Lock()
		hookCount = len(receivedHooks)
		if hookCount > 0 {
			firstHook = receivedHooks[0]
		}
		hookMu.Unlock()
		if hookCount > 0 {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	if hookCount == 0 || firstHook.EventType != "PAYIN_SUCCESS" {
		t.Fatalf("expected merchant webhook PAYIN_SUCCESS, got count=%d hook=%+v", hookCount, firstHook)
	}
	expectedHookSig := dispatcher.SignPayload(notifySignSecret, firstHook.Timestamp, firstHook.NotifyNo, firstHook.Body)
	if firstHook.Signature != expectedHookSig {
		t.Fatalf("merchant webhook signature mismatch: got=%s expected=%s", firstHook.Signature, expectedHookSig)
	}

	// 4d. 验证 gateway /readyz 真实依赖探针：已启动的 redis/merchant_rpc/payin_rpc 为 ok，未启动的占位 payout_rpc 被精准识别为 TRANSIENT_FAILURE（503）
	rResp, rErr := http.Get(fmt.Sprintf("http://127.0.0.1:%d/readyz", gatewayPort))
	if rErr != nil {
		t.Fatalf("GET gateway /readyz failed: %v", rErr)
	}
	rBody, _ := io.ReadAll(rResp.Body)
	_ = rResp.Body.Close()
	var readyPayload struct {
		Status string            `json:"status"`
		Checks map[string]string `json:"checks"`
	}
	if err := json.Unmarshal(rBody, &readyPayload); err != nil {
		t.Fatalf("decode gateway /readyz failed: %v body=%s", err, string(rBody))
	}
	if readyPayload.Checks["redis"] != "ok" || readyPayload.Checks["merchant_rpc"] != "ok" || readyPayload.Checks["payin_rpc"] != "ok" {
		t.Fatalf("expected redis/merchant_rpc/payin_rpc ok in gateway /readyz, got %+v", readyPayload)
	}
	if rResp.StatusCode != http.StatusServiceUnavailable || !strings.Contains(readyPayload.Checks["payout_rpc"], "TRANSIENT_FAILURE") {
		t.Fatalf("expected unstarted payout_rpc detected as TRANSIENT_FAILURE (503), got status=%d payload=%+v", rResp.StatusCode, readyPayload)
	}

	// Step 5: 发起部分退款 30.00 BRL（沙盒先返回 PENDING），再通过公网 webhook 推送上游退款成功回调 -> 扣减商户 30.50（余额变为 65.50）并校验超退拦截
	refResp, err := payinCli.CreateRefund(ctx, &payinpb.CreateRefundReq{
		TraceId: "tr-e2e-ref-1", IdempotentKey: "REF_IDEM_" + runTag, OrderNo: orderNo,
		RefundAmount: "30.00", ReasonType: 3, ReasonDetail: "partial refund test", OperatorId: 1001,
	})
	if err != nil || refResp.Status != statemachine.RefundStatusPending || refResp.RefundFee != "0.5" {
		t.Fatalf("CreateRefund expected PENDING with refund_fee=0.5, got resp=%+v err=%v", refResp, err)
	}
	// 在 30.00 BRL 退款单仍处于 PENDING 在途态时发起第二笔 75.00 部分退款，必须在行锁事务内计入在途额度并被拦截（防并发超退 TOCTOU）
	if _, inFlightOverErr := payinCli.CreateRefund(ctx, &payinpb.CreateRefundReq{
		TraceId: "tr-e2e-ref-inflight-over", IdempotentKey: "REF_INFLIGHT_OVER_" + runTag, OrderNo: orderNo,
		RefundAmount: "75.00", ReasonType: 3, OperatorId: 1001,
	}); inFlightOverErr == nil {
		t.Fatal("expected over-refund 75.00 while 30.00 refund is in-flight PENDING to be rejected")
	}
	refCbPayload, _ := json.Marshal(map[string]any{
		"biz_type":  3,
		"order_no":  orderNo,
		"refund_no": refResp.RefundNo,
		"status":    "SUCCESS",
		"currency":  "BRL",
		"amount":    "30.00",
	})
	refWhURL := fmt.Sprintf("http://127.0.0.1:%d/webhook/channel/refund/%s/%s", webhookPort, chCode, callbackToken)
	refWhResp, err := http.Post(refWhURL, "application/json", bytes.NewReader(refCbPayload))
	if err != nil {
		t.Fatalf("post upstream refund webhook: %v", err)
	}
	refWhBody, _ := io.ReadAll(refWhResp.Body)
	_ = refWhResp.Body.Close()
	if refWhResp.StatusCode != http.StatusOK {
		t.Fatalf("expected refund webhook 200 OK, got status=%d body=%s", refWhResp.StatusCode, string(refWhBody))
	}

	accAfterRef, err := ledgerCli.GetAccount(ctx, &ledgerpb.GetAccountReq{
		OwnerType: 1, OwnerId: createdMerchantID, Currency: "BRL", AccountSubType: "MAIN",
	})
	if err != nil || !decimal.RequireFromString(accAfterRef.Account.AvailableBalance).Equal(decimal.RequireFromString("65.50")) {
		t.Fatalf("expected merchant available_balance=65.50 after refund (96 - 30 - 0.50), got resp=%+v err=%v", accAfterRef, err)
	}

	// 尝试再退 75.00（剩余可退仅 70.00）-> 必须被防超退逻辑拦截
	if _, err := payinCli.CreateRefund(ctx, &payinpb.CreateRefundReq{
		TraceId: "tr-e2e-ref-over", IdempotentKey: "REF_OVER_" + runTag, OrderNo: orderNo,
		RefundAmount: "75.00", ReasonType: 3, OperatorId: 1001,
	}); err == nil {
		t.Fatal("expected over-refund 75.00 (remaining 70.00) to be rejected")
	}

	// Step 6: 运营人工补发回调 ResendWebhook + 授权模拟回调 SendMockCallback + 人工关单 ClosePayinOrder
	tasksResp, err := notifyCli.ListWebhookTasks(ctx, &notifypb.ListWebhookTasksReq{OrderNo: orderNo, Page: 1, PageSize: 10})
	if err != nil || len(tasksResp.Items) == 0 {
		t.Fatalf("ListWebhookTasks failed: resp=%+v err=%v", tasksResp, err)
	}
	resendResp, err := notifyCli.ResendWebhook(ctx, &notifypb.ResendWebhookReq{
		TraceId: "tr-e2e-resend", NotifyNo: tasksResp.Items[0].NotifyNo, OperatorId: 1001, TriggerType: 3,
	})
	if err != nil || !resendResp.Accepted {
		t.Fatalf("ResendWebhook failed: resp=%+v err=%v", resendResp, err)
	}
	mockResp, err := notifyCli.SendMockCallback(ctx, &notifypb.SendMockCallbackReq{
		TraceId: "tr-e2e-mock", MerchantId: createdMerchantID, BizType: 1,
		MockOrderNo: "MOCK_E2E_" + runTag, MockStatus: "SUCCESS",
		TargetUrl: merchantWebhookSrv.URL + "/mock", OperatorId: 1001, OperatorSource: 1, Reason: "e2e mock",
	})
	if err != nil || !mockResp.IsSuccess {
		t.Fatalf("SendMockCallback failed: resp=%+v err=%v", mockResp, err)
	}

	// 再建一笔待支付订单验证人工关单 ClosePayinOrder
	httpCode3, createRaw3 := callSignedGateway(http.MethodPost, "/api/v1/payin/orders", "", map[string]any{
		"merchant_order_no": "MORD_E2E_CLOSE_" + runTag,
		"method_code":       "PIX",
		"country_code":      "BR",
		"currency":          "BRL",
		"amount":            "20.00",
	})
	if httpCode3 != http.StatusOK {
		t.Fatalf("create second order for close failed: http=%d body=%s", httpCode3, string(createRaw3))
	}
	var createResp3 payinpb.CreatePayinOrderResp
	_ = json.Unmarshal(createRaw3, &createResp3)
	closeResp, err := payinCli.ClosePayinOrder(ctx, &payinpb.ClosePayinOrderReq{
		TraceId: "tr-e2e-close", OrderNo: createResp3.Order.OrderNo, Reason: "timeout close", OperatorId: 1001,
	})
	if err != nil || !closeResp.Closed || closeResp.CurrentStatus != statemachine.OrderStatusClosed {
		t.Fatalf("ClosePayinOrder failed: resp=%+v err=%v", closeResp, err)
	}

	// 验证订单轨迹完整落库
	logsResp, err := payinCli.ListPayinOrderLogs(ctx, &payinpb.ListPayinOrderLogsReq{OrderNo: orderNo, Page: 1, PageSize: 20})
	if err != nil || logsResp.Total < 3 {
		t.Fatalf("expected >= 3 payin order logs (create + submit + callback + notify), got resp=%+v err=%v", logsResp, err)
	}
}
