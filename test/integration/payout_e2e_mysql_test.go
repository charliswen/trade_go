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
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/channel/rpc/channel"
	chpb "trade_go/app/channel/rpc/pb"
	"trade_go/app/gateway/auth"
	"trade_go/app/ledger/rpc/ledger"
	ledgerpb "trade_go/app/ledger/rpc/pb"
	"trade_go/app/merchant/rpc/merchant"
	merchantpb "trade_go/app/merchant/rpc/pb"
	"trade_go/app/notify/dispatcher"
	"trade_go/app/payout/rpc/payout"
	payoutpb "trade_go/app/payout/rpc/pb"
	"trade_go/app/payout/statemachine"
)

// TestPayoutEndToEndFullChainWithMySQL 启动 7 个真实服务二进制（merchant_rpc / channel_rpc / ledger_rpc /
// notify_rpc / payout_rpc / gateway / webhook）连接本地 MySQL 5.7 五个隔离库与 Redis，端到端验证完整代付闭环：
//  1. 商户建档 + 独立代付 HMAC 密钥/IP白名单/开通产品/策略（外扣 + 单笔>=200触发二次确认）/收费规则(1.5%+1.00)/回调配置；
//  2. 余额不足拦截：账户余额为 0 时调 gateway 下单必须被 ledger.FreezeForPayout 拦截且零上游请求；
//  3. 通过 ledger.CreditPayin 为商户注入 500.00 BRL 可用余额；
//  4. 正常代付 100.00（外扣费 2.50 -> 冻结 102.50）-> 上游 webhook 推送 SUCCESS -> ledger 结算可用 397.50 / 冻结 0 + 商户收到签名 PAYOUT_SUCCESS；
//  5. 部分成功代付 100.00（外扣费 2.50 -> 冻结 102.50）-> 上游 webhook 推送 PARTIAL_SUCCESS(success=60, failed=40) ->
//     阶段一扣除 62.50、40.00 保持冻结 + 商户收到 PAYOUT_PARTIAL -> 运营调用 ProcessPartialRefund 阶段二解冻 40.00 回可用（余额 335.00 / 冻结 0）；
//  6. 大额代付 250.00（>=200 阈值）-> 触发 require_confirm=true 并冻结 254.75 -> 运营 ApproveConfirm(approved=false) 拒绝 -> 全额解冻恢复 335.00；
//  7. 正常代付 50.00 进入 PROCESSING -> 运营调用 CancelPayoutOrder -> channel.CancelPayout 确认撤单 -> 全额解冻恢复 335.00。
//
// 当未设置 TRADE_PAYIN_E2E_MYSQL_ADDR 时自动跳过。
func TestPayoutEndToEndFullChainWithMySQL(t *testing.T) {
	mysqlBase := strings.TrimSpace(os.Getenv("TRADE_PAYIN_E2E_MYSQL_ADDR"))
	if mysqlBase == "" {
		t.Skip("TRADE_PAYIN_E2E_MYSQL_ADDR not set; skipping 7-service Payout E2E test")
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
	dbPayout := openDB("trade_payout")
	defer dbPayout.Close()
	dbNotify := openDB("trade_notify")
	defer dbNotify.Close()

	runTag := fmt.Sprintf("%d", (time.Now().UnixNano()/1000)%100000000)
	merchantNo := "M_POE2E_" + runTag
	chCode := "POE2E_SBX_CH_" + runTag
	acctCode := "POE2E_SBX_ACC_" + runTag
	prodCode := "POE2E_SBX_PROD_" + runTag
	feeRuleCode := "POE2E_FEE_" + runTag
	hmacSecret := ""
	notifySignSecret := "e2e-payout-notify-secret-" + runTag

	var createdMerchantID uint64
	cleanup := func() {
		if createdMerchantID > 0 {
			_, _ = dbNotify.Exec("DELETE FROM t_notify_payout_log WHERE merchant_id = ?", createdMerchantID)
			_, _ = dbNotify.Exec("DELETE FROM t_notify_payout_task WHERE merchant_id = ?", createdMerchantID)
			_, _ = dbPayout.Exec("DELETE FROM t_payout_partial_refund WHERE merchant_id = ?", createdMerchantID)
			_, _ = dbPayout.Exec("DELETE FROM t_payout_confirm WHERE merchant_id = ?", createdMerchantID)
			_, _ = dbPayout.Exec("DELETE FROM t_payout_order_log WHERE merchant_id = ?", createdMerchantID)
			_, _ = dbPayout.Exec("DELETE FROM t_payout_create_fail WHERE merchant_id = ?", createdMerchantID)
			_, _ = dbPayout.Exec("DELETE FROM t_payout_order WHERE merchant_id = ?", createdMerchantID)
			_, _ = dbPayout.Exec("DELETE FROM t_payout_merchant_key WHERE merchant_id = ?", createdMerchantID)
			_, _ = dbPayout.Exec("DELETE FROM t_payout_merchant_ip WHERE merchant_id = ?", createdMerchantID)
			_, _ = dbPayout.Exec("DELETE FROM t_payout_merchant_product WHERE merchant_id = ?", createdMerchantID)
			_, _ = dbPayout.Exec("DELETE FROM t_payout_merchant_policy WHERE merchant_id = ?", createdMerchantID)
			_, _ = dbPayout.Exec("DELETE FROM t_payout_merchant_webhook WHERE merchant_id = ?", createdMerchantID)
			cleanMerchantLedgerRows(dbLedger, createdMerchantID)
			_, _ = dbLedger.Exec("DELETE FROM t_outbox_event WHERE event_key LIKE 'LD%' OR event_key LIKE 'PO%' OR event_key LIKE 'FUND_E2E_%'")
			_, _ = dbMerchant.Exec("DELETE FROM t_merchant_audit_log WHERE merchant_id = ?", createdMerchantID)
		}
		_, _ = dbPayout.Exec("DELETE FROM t_payout_fee_rule WHERE rule_code = ?", feeRuleCode)
		_, _ = dbPayout.Exec("DELETE FROM t_outbox_event WHERE event_key LIKE 'PO%' OR event_key LIKE 'PR%'")
		_, _ = dbChannel.Exec("DELETE FROM t_channel_payout_log WHERE channel_code = ?", chCode)
		_, _ = dbChannel.Exec("DELETE FROM t_channel_audit_log WHERE channel_code = ?", chCode)
		_, _ = dbChannel.Exec("DELETE FROM t_channel_product WHERE product_code = ?", prodCode)
		_, _ = dbChannel.Exec("DELETE FROM t_channel_account WHERE account_code = ?", acctCode)
		_, _ = dbChannel.Exec("DELETE FROM t_channel WHERE channel_code = ?", chCode)
		_, _ = dbMerchant.Exec("DELETE FROM t_merchant WHERE merchant_no = ?", merchantNo)
	}
	evictGoZeroTestCaches(t, redisAddr)
	defer func() {
		cleanup()
		evictGoZeroTestCaches(t, redisAddr)
	}()

	// 本地商户回调接收器
	var hookMu sync.Mutex
	var events []string
	merchantWebhookSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		sig := r.Header.Get(dispatcher.HeaderSignature)
		ts := r.Header.Get(dispatcher.HeaderTimestamp)
		no := r.Header.Get(dispatcher.HeaderNotifyNo)
		if sig != dispatcher.SignPayload(notifySignSecret, ts, no, body) {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		hookMu.Lock()
		events = append(events, r.Header.Get(dispatcher.HeaderEventType))
		hookMu.Unlock()
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("SUCCESS"))
	}))
	defer merchantWebhookSrv.Close()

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
	payoutPort := allocPort()
	payinPlaceholder := allocPort()
	imPlaceholder := allocPort()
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

	merchantCfg := writeCfg("merchant.yaml", fmt.Sprintf("Name: merchant.rpc\nMode: test\nListenOn: 127.0.0.1:%d\nDB:\n  DataSource: %q\nCache:\n  - Host: %s\n    Type: node\n", merchantPort, dsnFor("trade_merchant"), redisAddr))
	channelCfg := writeCfg("channel.yaml", fmt.Sprintf("Name: channel.rpc\nListenOn: 127.0.0.1:%d\nMode: dev\nDB:\n  DataSource: %q\nCache:\n  - Host: %s\n    Type: node\n", channelPort, dsnFor("trade_channel"), redisAddr))
	ledgerCfg := writeCfg("ledger.yaml", fmt.Sprintf("Name: ledger.rpc\nMode: test\nListenOn: 127.0.0.1:%d\nDB:\n  DataSource: %q\nCache:\n  - Host: %s\n    Type: node\n", ledgerPort, dsnFor("trade_ledger"), redisAddr))
	notifyCfg := writeCfg("notify.yaml", fmt.Sprintf("Name: notify.rpc\nListenOn: 127.0.0.1:%d\nMode: dev\nDB:\n  DataSource: %q\nCache:\n  - Host: %s\n    Type: node\nWebhook:\n  HTTPTimeoutMs: 5000\n  SignSecret: %q\n  AllowPrivateNetwork: true\n  MaxRetryCount: 3\n  RetryIntervalSeconds: 0\n", notifyPort, dsnFor("trade_notify"), redisAddr, notifySignSecret))
	payoutCfg := writeCfg("payout.yaml", fmt.Sprintf(`Name: payout.rpc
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
`, payoutPort, dsnFor("trade_payout"), redisAddr, merchantPort, channelPort, ledgerPort, notifyPort))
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
  Timeout: 5000
PayoutRpc:
  Endpoints: ["127.0.0.1:%d"]
  NonBlock: true
  Timeout: 10000
`, gatewayPort, redisAddr, merchantPort, payinPlaceholder, payoutPort))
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
  Timeout: 5000
PayoutRpc:
  Endpoints: ["127.0.0.1:%d"]
  NonBlock: true
  Timeout: 10000
ImRpc:
  Endpoints: ["127.0.0.1:%d"]
  NonBlock: true
  Timeout: 5000
`, webhookPort, channelPort, payinPlaceholder, payoutPort, imPlaceholder))

	startProc := func(binName, cfgPath string, port int) {
		cmd := exec.Command(filepath.Join(repoRoot, "bin", binName), "-f", cfgPath)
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
	startProc("payout_rpc", payoutCfg, payoutPort)
	startProc("gateway", gatewayCfg, gatewayPort)
	startProc("webhook", webhookCfg, webhookPort)

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	merchantCli := merchant.NewMerchant(zrpc.MustNewClient(zrpc.RpcClientConf{Endpoints: []string{fmt.Sprintf("127.0.0.1:%d", merchantPort)}, Timeout: 5000}))
	channelCli := channel.NewChannel(zrpc.MustNewClient(zrpc.RpcClientConf{Endpoints: []string{fmt.Sprintf("127.0.0.1:%d", channelPort)}, Timeout: 8000}))
	ledgerCli := ledger.NewLedger(zrpc.MustNewClient(zrpc.RpcClientConf{Endpoints: []string{fmt.Sprintf("127.0.0.1:%d", ledgerPort)}, Timeout: 5000}))
	payoutCli := payout.NewPayout(zrpc.MustNewClient(zrpc.RpcClientConf{Endpoints: []string{fmt.Sprintf("127.0.0.1:%d", payoutPort)}, Timeout: 10000}))

	// 1. 建商户 + 配独立代付 HMAC 密钥/IP白名单/开通产品/外扣与大额二次确认策略/费率/回调地址
	mResp, err := merchantCli.CreateMerchant(ctx, &merchantpb.CreateMerchantReq{
		MerchantNo: merchantNo, MerchantName: "E2E Payout Merchant", MerchantType: 2,
		BusinessType: "GAME", CountryCode: "BR", Timezone: "UTC", Locale: "en-US",
		PayoutEnabled: true, OperatorId: 1001,
	})
	if err != nil || mResp.Merchant == nil {
		t.Fatalf("CreateMerchant failed: %v", err)
	}
	createdMerchantID = mResp.Merchant.Id
	cleanMerchantLedgerRows(dbLedger, createdMerchantID)
	evictGoZeroTestCaches(t, redisAddr)

	keyResp, err := payoutCli.CreatePayoutMerchantKey(ctx, &payoutpb.CreatePayoutMerchantKeyReq{
		MerchantId: createdMerchantID, Env: 2, KeyName: "E2E Payout HMAC",
		SignAlg: auth.SignAlgHMACSHA256, OperatorId: 1001,
	})
	if err != nil || keyResp.HmacSecret == "" {
		t.Fatalf("CreatePayoutMerchantKey failed: resp=%+v err=%v", keyResp, err)
	}
	hmacSecret = keyResp.HmacSecret
	if _, err := payoutCli.UpsertPayoutMerchantIP(ctx, &payoutpb.UpsertPayoutMerchantIPReq{
		MerchantId: createdMerchantID, IpAddr: "127.0.0.1/32", Status: 1, OperatorId: 1001,
	}); err != nil {
		t.Fatalf("UpsertPayoutMerchantIP failed: %v", err)
	}
	if _, err := payoutCli.UpsertPayoutMerchantProduct(ctx, &payoutpb.UpsertPayoutMerchantProductReq{
		MerchantId: createdMerchantID, MethodCode: "PIX", CountryCode: "BR", Currency: "BRL",
		MinAmount: "10.00", MaxAmount: "1000.00", Status: 1,
	}); err != nil {
		t.Fatalf("UpsertPayoutMerchantProduct failed: %v", err)
	}
	// 外扣模式 + 单笔 >= 200.00 触发二次确认 + 关闭同户防重便于连续测试
	if _, err := payoutCli.UpsertPayoutMerchantPolicy(ctx, &payoutpb.UpsertPayoutMerchantPolicyReq{
		MerchantId: createdMerchantID, Currency: "BRL", DeductMode: 1,
		DupCheckIntervalSec: 0, ConfirmAmountThreshold: "200.00", ConfirmApprovers: "ops_alice", ConfirmTimeoutMin: 30,
	}); err != nil {
		t.Fatalf("UpsertPayoutMerchantPolicy failed: %v", err)
	}
	if _, err := payoutCli.UpsertPayoutMerchantWebhook(ctx, &payoutpb.UpsertPayoutMerchantWebhookReq{
		MerchantId: createdMerchantID, NotifyUrl: merchantWebhookSrv.URL + "/payout-cb", Status: 1, OperatorId: 1001,
	}); err != nil {
		t.Fatalf("UpsertPayoutMerchantWebhook failed: %v", err)
	}
	// 代付费率：1.5% + 1.00（100.00 费用 = 2.50，外扣冻结 102.50）
	if _, err := payoutCli.UpsertPayoutFeeRule(ctx, &payoutpb.UpsertPayoutFeeRuleReq{
		RuleCode: feeRuleCode, TargetType: 4, TargetValue: strconv.FormatUint(createdMerchantID, 10),
		FeeScene: 1, MethodCode: "PIX", Currency: "BRL", CalcMode: 3, Rate: "0.015", FixedFee: "1.00", Priority: 10, Status: 1,
	}); err != nil {
		t.Fatalf("UpsertPayoutFeeRule failed: %v", err)
	}

	// 配置内置沙盒代付通道
	if _, err := channelCli.UpsertChannel(ctx, &chpb.UpsertChannelReq{
		ChannelCode: chCode, ChannelName: "E2E Sandbox Payout BR", ChannelType: 2, AdapterCode: "sandbox",
		SupportedCountries: []string{"BR"}, SupportedCurrencies: []string{"BRL"}, Status: 1, Env: 1, OperatorId: 1001,
	}); err != nil {
		t.Fatalf("UpsertChannel failed: %v", err)
	}
	var callbackToken string
	if err := dbChannel.QueryRow("SELECT `callback_token` FROM `t_channel` WHERE `channel_code` = ?", chCode).Scan(&callbackToken); err != nil || callbackToken == "" {
		t.Fatalf("load callback_token failed: %v", err)
	}
	if _, err := channelCli.UpsertChannelAccount(ctx, &chpb.UpsertChannelAccountReq{
		AccountCode: acctCode, ChannelCode: chCode, AccountName: "E2E Sandbox Payout MID", Mid: "SBX_PO_MID",
		Status: 1, Weight: 100, OperatorId: 1001,
	}); err != nil {
		t.Fatalf("UpsertChannelAccount failed: %v", err)
	}
	if _, err := channelCli.UpsertChannelProduct(ctx, &chpb.UpsertChannelProductReq{
		ProductCode: prodCode, AccountCode: acctCode, ProductName: "E2E Sandbox PIX Payout",
		BizType: 2, MethodCode: "PIX", CountryCode: "BR", Currency: "BRL",
		MinAmount: "1.00", MaxAmount: "5000.00", Status: 1, OperatorId: 1001,
	}); err != nil {
		t.Fatalf("UpsertChannelProduct failed: %v", err)
	}

	callSignedGateway := func(method, path, rawQuery string, bodyObj any) (int, []byte) {
		var bodyBytes []byte
		if bodyObj != nil {
			bodyBytes, _ = json.Marshal(bodyObj)
		}
		ts := strconv.FormatInt(time.Now().UTC().Unix(), 10)
		nonce := fmt.Sprintf("po-nonce-%d", time.Now().UnixNano())
		canonical := auth.BuildCanonicalString(method, path, rawQuery, ts, nonce, bodyBytes)
		sig := auth.SignHMAC(hmacSecret, canonical)

		fullURL := fmt.Sprintf("http://127.0.0.1:%d%s", gatewayPort, path)
		if rawQuery != "" {
			fullURL += "?" + rawQuery
		}
		req, _ := http.NewRequestWithContext(ctx, method, fullURL, bytes.NewReader(bodyBytes))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set(auth.HeaderMerchantNo, merchantNo)
		req.Header.Set(auth.HeaderTimestamp, ts)
		req.Header.Set(auth.HeaderNonce, nonce)
		req.Header.Set(auth.HeaderSignature, sig)

		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("call gateway %s: %v", path, err)
		}
		defer resp.Body.Close()
		raw, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, raw
	}

	assertBalance := func(wantAvail, wantFrozen string) {
		t.Helper()
		acc, err := ledgerCli.GetAccount(ctx, &ledgerpb.GetAccountReq{
			OwnerType: 1, OwnerId: createdMerchantID, Currency: "BRL", AccountSubType: "MAIN",
		})
		if err != nil || acc.Account == nil {
			t.Fatalf("ledger GetAccount failed: %v", err)
		}
		if !decimal.RequireFromString(acc.Account.AvailableBalance).Equal(decimal.RequireFromString(wantAvail)) ||
			!decimal.RequireFromString(acc.Account.FrozenBalance).Equal(decimal.RequireFromString(wantFrozen)) {
			t.Fatalf("balance mismatch: want avail=%s frozen=%s, got avail=%s frozen=%s",
				wantAvail, wantFrozen, acc.Account.AvailableBalance, acc.Account.FrozenBalance)
		}
	}

	// 2. 余额为 0 时下单必须被预冻结拦截，严禁派发上游
	codeNoBal, bodyNoBal := callSignedGateway(http.MethodPost, "/api/v1/payout/orders", "", map[string]any{
		"merchant_order_no": "MPO_NOBAL_" + runTag, "method_code": "PIX", "country_code": "BR",
		"currency": "BRL", "apply_amount": "100.00", "bank_code": "ITAU", "account_no": "pix-key-1", "account_name": "Alice",
	})
	if codeNoBal == http.StatusOK {
		t.Fatalf("expected payout with 0 balance to be rejected, got 200 body=%s", string(bodyNoBal))
	}

	// 3. 通过 ledger.CreditPayin 为商户注入 500.00 BRL 初始可用余额
	if _, err := ledgerCli.CreditPayin(ctx, &ledgerpb.CreditPayinReq{
		IdempotencyKey: "FUND_E2E_" + runTag, OrderNo: "FUND_E2E_" + runTag,
		MerchantId: createdMerchantID, Currency: "BRL", OrderAmount: "500.00", MerchantFee: "0",
	}); err != nil {
		t.Fatalf("seed merchant balance failed: %v", err)
	}
	assertBalance("500.00", "0")

	// 4. 正常代付 100.00 BRL（外扣 2.50 -> 冻结 102.50）-> 上游回调 SUCCESS -> 余额 397.50 / 0
	code1, raw1 := callSignedGateway(http.MethodPost, "/api/v1/payout/orders", "", map[string]any{
		"merchant_order_no": "MPO_SUCC_" + runTag, "method_code": "PIX", "country_code": "BR",
		"currency": "BRL", "apply_amount": "100.00", "bank_code": "ITAU", "account_no": "pix-key-1", "account_name": "Alice",
	})
	if code1 != http.StatusOK {
		t.Fatalf("create payout 1 failed: http=%d body=%s", code1, string(raw1))
	}
	var po1 payoutpb.CreatePayoutOrderResp
	_ = json.Unmarshal(raw1, &po1)
	if po1.Order == nil || po1.Order.Status != statemachine.OrderStatusProcessing || po1.Order.FreezeNo == "" {
		t.Fatalf("expected PROCESSING payout with freeze_no, got %+v", &po1)
	}
	assertBalance("397.50", "102.50")

	whURL := fmt.Sprintf("http://127.0.0.1:%d/webhook/channel/payout/%s/%s", webhookPort, chCode, callbackToken)
	postWebhook := func(payload map[string]any) {
		raw, _ := json.Marshal(payload)
		resp, err := http.Post(whURL, "application/json", bytes.NewReader(raw))
		if err != nil {
			t.Fatalf("post payout webhook: %v", err)
		}
		b, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("payout webhook failed: status=%d body=%s", resp.StatusCode, string(b))
		}
	}
	postWebhook(map[string]any{
		"biz_type": 2, "order_no": po1.Order.OrderNo, "channel_order_no": po1.Order.ChannelOrderNo,
		"status": "SUCCESS", "currency": "BRL", "amount": "100.00",
	})
	assertBalance("397.50", "0")

	// 5. 部分成功代付 100.00（冻结 102.50）-> 上游回调 PARTIAL_SUCCESS(success=60, failed=40)
	//    阶段一实扣 62.50、剩余 40.00 仍冻结 -> 运营 ProcessPartialRefund 阶段二解冻 40.00 回可用（余额 335.00 / 0）
	code2, raw2 := callSignedGateway(http.MethodPost, "/api/v1/payout/orders", "", map[string]any{
		"merchant_order_no": "MPO_PART_" + runTag, "method_code": "PIX", "country_code": "BR",
		"currency": "BRL", "apply_amount": "100.00", "bank_code": "ITAU", "account_no": "pix-key-2", "account_name": "Bob",
	})
	if code2 != http.StatusOK {
		t.Fatalf("create payout 2 failed: http=%d body=%s", code2, string(raw2))
	}
	var po2 payoutpb.CreatePayoutOrderResp
	_ = json.Unmarshal(raw2, &po2)
	assertBalance("295.00", "102.50")

	postWebhook(map[string]any{
		"biz_type": 2, "order_no": po2.Order.OrderNo, "channel_order_no": po2.Order.ChannelOrderNo,
		"status": "PARTIAL_SUCCESS", "currency": "BRL", "amount": "100.00", "success_amount": "60.00", "failed_amount": "40.00",
	})
	// 阶段一结束后：可用仍为 295.00，冻结仅剩 40.00（已扣除 62.50）
	assertBalance("295.00", "40.00")

	prResp, err := payoutCli.ProcessPartialRefund(ctx, &payoutpb.ProcessPartialRefundReq{
		TraceId: "tr-po-pr-1", OrderNo: po2.Order.OrderNo, UpstreamVerifyNote: "bank slip #991", OperatorId: 1001,
	})
	if err != nil || prResp.Status != statemachine.PartialRefundStatusRefunded || prResp.LedgerJournalNo == "" {
		t.Fatalf("ProcessPartialRefund failed: resp=%+v err=%v", prResp, err)
	}
	// 阶段二人工退回后：40.00 解冻回可用 -> 335.00 / 0
	assertBalance("335.00", "0")

	// 6. 大额代付 250.00（>=200 阈值）-> 挂起待二次确认并冻结 254.75 -> 运营拒绝 -> 全额解冻回 335.00 / 0
	code3, raw3 := callSignedGateway(http.MethodPost, "/api/v1/payout/orders", "", map[string]any{
		"merchant_order_no": "MPO_LARGE_" + runTag, "method_code": "PIX", "country_code": "BR",
		"currency": "BRL", "apply_amount": "250.00", "bank_code": "ITAU", "account_no": "pix-key-3", "account_name": "Carol",
	})
	if code3 != http.StatusOK {
		t.Fatalf("create large payout failed: http=%d body=%s", code3, string(raw3))
	}
	var po3 payoutpb.CreatePayoutOrderResp
	_ = json.Unmarshal(raw3, &po3)
	if !po3.RequireConfirm || po3.ConfirmNo == "" || po3.Order.Status != statemachine.OrderStatusPendingConfirm {
		t.Fatalf("expected large payout to require confirm, got %+v", &po3)
	}
	// 250 * 1.5% + 1.00 = 4.75 -> 冻结 254.75，可用 80.25
	assertBalance("80.25", "254.75")

	// 非白名单审批人尝试通过或拒绝必须被拦截（PermissionDenied）
	if _, deniedErr := payoutCli.ApproveConfirm(ctx, &payoutpb.ApproveConfirmReq{
		TraceId: "tr-po-unauth", ConfirmNo: po3.ConfirmNo, Approved: true, ConfirmedBy: "mallory", SourceChannel: 1, OperatorId: 9999,
	}); status.Code(deniedErr) != codes.PermissionDenied {
		t.Fatalf("expected unauthorized approver rejected with PermissionDenied, got %v", deniedErr)
	}

	rejResp, err := payoutCli.ApproveConfirm(ctx, &payoutpb.ApproveConfirmReq{
		TraceId: "tr-po-rej", ConfirmNo: po3.ConfirmNo, Approved: false, ConfirmedBy: "ops_alice", SourceChannel: 1, Remark: "risk review reject", OperatorId: 1001,
	})
	if err != nil || rejResp.ConfirmStatus != statemachine.ConfirmStatusRejected || rejResp.OrderStatus != statemachine.OrderStatusCanceled {
		t.Fatalf("ApproveConfirm reject failed: resp=%+v err=%v", rejResp, err)
	}
	assertBalance("335.00", "0")

	// 7. 正常代付 50.00 进入 PROCESSING -> 运营调用 CancelPayoutOrder 经上游确认撤单 -> 全额解冻回 335.00 / 0
	code4, raw4 := callSignedGateway(http.MethodPost, "/api/v1/payout/orders", "", map[string]any{
		"merchant_order_no": "MPO_CANCEL_" + runTag, "method_code": "PIX", "country_code": "BR",
		"currency": "BRL", "apply_amount": "50.00", "bank_code": "ITAU", "account_no": "pix-key-4", "account_name": "Dave",
	})
	if code4 != http.StatusOK {
		t.Fatalf("create payout 4 failed: http=%d body=%s", code4, string(raw4))
	}
	var po4 payoutpb.CreatePayoutOrderResp
	_ = json.Unmarshal(raw4, &po4)
	cancelResp, err := payoutCli.CancelPayoutOrder(ctx, &payoutpb.CancelPayoutOrderReq{
		TraceId: "tr-po-cancel", OrderNo: po4.Order.OrderNo, Reason: "merchant requested cancel", OperatorId: 1001,
	})
	if err != nil || !cancelResp.Canceled || cancelResp.CurrentStatus != statemachine.OrderStatusCanceled {
		t.Fatalf("CancelPayoutOrder failed: resp=%+v err=%v", cancelResp, err)
	}
	assertBalance("335.00", "0")

	// 校验商户签名回调异步至少收到 PAYOUT_SUCCESS 与 PAYOUT_PARTIAL
	var gotEvents []string
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		hookMu.Lock()
		gotEvents = append([]string(nil), events...)
		hookMu.Unlock()
		if len(gotEvents) >= 2 {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	if len(gotEvents) < 2 {
		t.Fatalf("expected merchant payout webhooks (>=2), got %v", gotEvents)
	}
}
