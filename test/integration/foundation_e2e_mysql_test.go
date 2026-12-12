package integration_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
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

	"trade_go/app/analytics/rpc/analytics"
	anapb "trade_go/app/analytics/rpc/pb"
	"trade_go/app/im/command"
	"trade_go/app/im/rpc/im"
	impb "trade_go/app/im/rpc/pb"
	"trade_go/app/ledger/rpc/ledger"
	ledgerpb "trade_go/app/ledger/rpc/pb"
	"trade_go/app/merchant/rpc/merchant"
	merchantpb "trade_go/app/merchant/rpc/pb"
)

// TestFoundationServicesE2EWithMySQL 启动真实基础服务二进制（merchant_rpc / channel_rpc / ledger_rpc /
// payin_rpc / payout_rpc / notify_rpc / analytics_rpc / im_rpc / portal），连接本地 MySQL 5.7 隔离库与 Redis，
// 端到端验证统计报表导出、IM 机器人通知与双向指令、以及商户自助门户 JWT 登录与租户隔离闭环。
//
// 当未设置 TRADE_PAYIN_E2E_MYSQL_ADDR 时自动跳过。
func TestFoundationServicesE2EWithMySQL(t *testing.T) {
	mysqlBase := strings.TrimSpace(os.Getenv("TRADE_PAYIN_E2E_MYSQL_ADDR"))
	if mysqlBase == "" {
		t.Skip("TRADE_PAYIN_E2E_MYSQL_ADDR not set; skipping foundation services E2E test")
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
	dbLedger := openDB("trade_ledger")
	defer dbLedger.Close()
	dbNotify := openDB("trade_notify")
	defer dbNotify.Close()
	dbAnalytics := openDB("trade_analytics")
	defer dbAnalytics.Close()
	dbIM := openDB("trade_im")
	defer dbIM.Close()

	runTag := fmt.Sprintf("%d", (time.Now().UnixNano()/1000)%100000000)
	merchantNo := "M_FNDE2E_" + runTag
	statDate := time.Now().UTC().Format("2006-01-02")
	statChA := "FND_CH_A_" + runTag
	statChB := "FND_CH_B_" + runTag
	botCode := "FND_BOT_" + runTag
	groupCode := "FND_GRP_" + runTag
	chatID := "-10099" + runTag
	exportDir := t.TempDir()

	var createdMerchantID uint64
	var createdExportNo string
	var createdGroupID uint64
	cleanup := func() {
		if createdMerchantID > 0 {
			_, _ = dbNotify.Exec("DELETE FROM t_notify_mock_log WHERE merchant_id = ?", createdMerchantID)
			_, _ = dbNotify.Exec("DELETE FROM t_notify_payin_log WHERE merchant_id = ?", createdMerchantID)
			_, _ = dbNotify.Exec("DELETE FROM t_notify_payin_task WHERE merchant_id = ?", createdMerchantID)
			_, _ = dbNotify.Exec("DELETE FROM t_notify_payout_log WHERE merchant_id = ?", createdMerchantID)
			_, _ = dbNotify.Exec("DELETE FROM t_notify_payout_task WHERE merchant_id = ?", createdMerchantID)
			cleanMerchantLedgerRows(dbLedger, createdMerchantID)
			_, _ = dbLedger.Exec("DELETE FROM t_outbox_event WHERE event_key LIKE ?", "FND_FUND_"+runTag+"%")
			_, _ = dbMerchant.Exec("DELETE FROM t_log_merchant_login WHERE merchant_id = ?", createdMerchantID)
			_, _ = dbMerchant.Exec("DELETE FROM t_merchant_user WHERE merchant_id = ?", createdMerchantID)
			_, _ = dbMerchant.Exec("DELETE FROM t_merchant_status_log WHERE merchant_id = ?", createdMerchantID)
			_, _ = dbMerchant.Exec("DELETE FROM t_merchant_currency WHERE merchant_id = ?", createdMerchantID)
			_, _ = dbMerchant.Exec("DELETE FROM t_merchant WHERE id = ?", createdMerchantID)
		}
		_, _ = dbAnalytics.Exec("DELETE FROM t_stat_daily_trade WHERE channel_code IN (?, ?)", statChA, statChB)
		if createdExportNo != "" {
			_, _ = dbAnalytics.Exec("DELETE FROM t_report_export_task WHERE export_no = ?", createdExportNo)
		}
		if createdGroupID > 0 {
			_, _ = dbIM.Exec("DELETE FROM t_im_command_log WHERE group_id = ?", createdGroupID)
			_, _ = dbIM.Exec("DELETE FROM t_im_message_task WHERE group_id = ?", createdGroupID)
		}
		_, _ = dbIM.Exec("DELETE FROM t_im_group WHERE group_code = ?", groupCode)
		_, _ = dbIM.Exec("DELETE FROM t_im_bot WHERE bot_code = ?", botCode)
	}
	evictGoZeroTestCaches(t, redisAddr)
	defer func() {
		cleanup()
		evictGoZeroTestCaches(t, redisAddr)
	}()

	// 本地 IM Webhook 接收桩与商户模拟回调接收桩
	var imMu sync.Mutex
	var imWebhooks []map[string]any
	imWebhookSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		var payload map[string]any
		_ = json.Unmarshal(raw, &payload)
		imMu.Lock()
		imWebhooks = append(imWebhooks, payload)
		imMu.Unlock()
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer imWebhookSrv.Close()

	var mockCbMu sync.Mutex
	mockCbCount := 0
	mockCbSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mockCbMu.Lock()
		mockCbCount++
		mockCbMu.Unlock()
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("SUCCESS"))
	}))
	defer mockCbSrv.Close()

	// 分配 9 个独立空闲端口
	freePort := func() int {
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatalf("alloc port: %v", err)
		}
		defer ln.Close()
		return ln.Addr().(*net.TCPAddr).Port
	}
	merchantPort := freePort()
	channelPort := freePort()
	ledgerPort := freePort()
	payinPort := freePort()
	payoutPort := freePort()
	notifyPort := freePort()
	analyticsPort := freePort()
	imPort := freePort()
	portalPort := freePort()

	rootDir, err := filepath.Abs("../..")
	if err != nil {
		t.Fatalf("resolve repo root: %v", err)
	}
	binDir := filepath.Join(rootDir, "bin")
	cfgDir := t.TempDir()

	writeYAML := func(name, content string) string {
		p := filepath.Join(cfgDir, name)
		if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
		return p
	}

	merchantCfg := writeYAML("merchant.yaml", fmt.Sprintf(`Name: merchant-fnd-e2e
ListenOn: 127.0.0.1:%d
DB:
  DataSource: %q
Cache:
  - Host: %s
    Type: node
`, merchantPort, dsnFor("trade_merchant"), redisAddr))

	channelCfg := writeYAML("channel.yaml", fmt.Sprintf(`Name: channel-fnd-e2e
ListenOn: 127.0.0.1:%d
Mode: dev
DB:
  DataSource: %q
Cache:
  - Host: %s
    Type: node
`, channelPort, dsnFor("trade_channel"), redisAddr))

	ledgerCfg := writeYAML("ledger.yaml", fmt.Sprintf(`Name: ledger-fnd-e2e
ListenOn: 127.0.0.1:%d
DB:
  DataSource: %q
Cache:
  - Host: %s
    Type: node
`, ledgerPort, dsnFor("trade_ledger"), redisAddr))

	notifyCfg := writeYAML("notify.yaml", fmt.Sprintf(`Name: notify-fnd-e2e
ListenOn: 127.0.0.1:%d
Mode: dev
DB:
  DataSource: %q
Cache:
  - Host: %s
    Type: node
Webhook:
  AllowPrivateNetwork: true
`, notifyPort, dsnFor("trade_notify"), redisAddr))

	payinCfg := writeYAML("payin.yaml", fmt.Sprintf(`Name: payin-fnd-e2e
ListenOn: 127.0.0.1:%d
Mode: dev
DB:
  DataSource: %q
Cache:
  - Host: %s
    Type: node
ChannelRpc:
  Endpoints: ["127.0.0.1:%d"]
  NonBlock: true
  Timeout: 5000
LedgerRpc:
  Endpoints: ["127.0.0.1:%d"]
  NonBlock: true
  Timeout: 5000
NotifyRpc:
  Endpoints: ["127.0.0.1:%d"]
  NonBlock: true
  Timeout: 5000
`, payinPort, dsnFor("trade_payin"), redisAddr, channelPort, ledgerPort, notifyPort))

	payoutCfg := writeYAML("payout.yaml", fmt.Sprintf(`Name: payout-fnd-e2e
ListenOn: 127.0.0.1:%d
Mode: dev
DB:
  DataSource: %q
Cache:
  - Host: %s
    Type: node
ChannelRpc:
  Endpoints: ["127.0.0.1:%d"]
  NonBlock: true
  Timeout: 5000
LedgerRpc:
  Endpoints: ["127.0.0.1:%d"]
  NonBlock: true
  Timeout: 5000
NotifyRpc:
  Endpoints: ["127.0.0.1:%d"]
  NonBlock: true
  Timeout: 5000
`, payoutPort, dsnFor("trade_payout"), redisAddr, channelPort, ledgerPort, notifyPort))

	analyticsCfg := writeYAML("analytics.yaml", fmt.Sprintf(`Name: analytics-fnd-e2e
ListenOn: 127.0.0.1:%d
DB:
  DataSource: %q
Cache:
  - Host: %s
    Type: node
ExportDir: %q
`, analyticsPort, dsnFor("trade_analytics"), redisAddr, exportDir))

	imCfg := writeYAML("im.yaml", fmt.Sprintf(`Name: im-fnd-e2e
ListenOn: 127.0.0.1:%d
Mode: dev
AllowPrivateNetwork: true
DB:
  DataSource: %q
Cache:
  - Host: %s
    Type: node
LedgerRpc:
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
  Timeout: 5000
`, imPort, dsnFor("trade_im"), redisAddr, ledgerPort, payinPort, payoutPort))

	portalCfg := writeYAML("portal.yaml", fmt.Sprintf(`Name: portal-fnd-e2e
Host: 127.0.0.1
Port: %d
Timeout: 10000
Auth:
  JWTSecret: fnd-e2e-portal-jwt-secret-key-0123456789
  TokenTTLSeconds: 3600
MerchantRpc:
  Endpoints: ["127.0.0.1:%d"]
  NonBlock: true
  Timeout: 5000
ChannelRpc:
  Endpoints: ["127.0.0.1:%d"]
  NonBlock: true
  Timeout: 5000
LedgerRpc:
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
  Timeout: 5000
NotifyRpc:
  Endpoints: ["127.0.0.1:%d"]
  NonBlock: true
  Timeout: 5000
`, portalPort, merchantPort, channelPort, ledgerPort, payinPort, payoutPort, notifyPort))

	var procs []*exec.Cmd
	var procLogs []*bytes.Buffer
	startProc := func(binName, cfgPath string, port int) {
		binPath := filepath.Join(binDir, binName)
		if _, err := os.Stat(binPath); err != nil {
			t.Fatalf("binary %s missing (run make build-all first): %v", binPath, err)
		}
		cmd := exec.Command(binPath, "-f", cfgPath)
		var buf bytes.Buffer
		cmd.Stdout = &buf
		cmd.Stderr = &buf
		if err := cmd.Start(); err != nil {
			t.Fatalf("start %s: %v", binName, err)
		}
		procs = append(procs, cmd)
		procLogs = append(procLogs, &buf)

		addr := fmt.Sprintf("127.0.0.1:%d", port)
		deadline := time.Now().Add(15 * time.Second)
		for time.Now().Before(deadline) {
			conn, dialErr := net.DialTimeout("tcp", addr, 200*time.Millisecond)
			if dialErr == nil {
				_ = conn.Close()
				return
			}
			time.Sleep(100 * time.Millisecond)
		}
		t.Fatalf("%s did not listen on %s in time; logs:\n%s", binName, addr, buf.String())
	}
	defer func() {
		for _, p := range procs {
			if p.Process != nil {
				_ = p.Process.Kill()
				_, _ = p.Process.Wait()
			}
		}
	}()

	startProc("merchant_rpc", merchantCfg, merchantPort)
	startProc("channel_rpc", channelCfg, channelPort)
	startProc("ledger_rpc", ledgerCfg, ledgerPort)
	startProc("notify_rpc", notifyCfg, notifyPort)
	startProc("payin_rpc", payinCfg, payinPort)
	startProc("payout_rpc", payoutCfg, payoutPort)
	startProc("analytics_rpc", analyticsCfg, analyticsPort)
	startProc("im_rpc", imCfg, imPort)
	startProc("portal", portalCfg, portalPort)

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	mustRPC := func(port int) zrpc.Client {
		return zrpc.MustNewClient(zrpc.RpcClientConf{
			Endpoints: []string{fmt.Sprintf("127.0.0.1:%d", port)},
			Timeout:   5000,
		})
	}
	merchantCli := merchant.NewMerchant(mustRPC(merchantPort))
	ledgerCli := ledger.NewLedger(mustRPC(ledgerPort))
	analyticsCli := analytics.NewAnalytics(mustRPC(analyticsPort))
	imCli := im.NewIm(mustRPC(imPort))

	// =========================================================================
	// 1. 准备测试商户并注入 888.50 BRL 可用余额
	// =========================================================================
	mResp, err := merchantCli.CreateMerchant(ctx, &merchantpb.CreateMerchantReq{
		MerchantNo:   merchantNo,
		MerchantName: "Foundation E2E Merchant",
		MerchantType: 2,
		BusinessType: "GAME",
		CountryCode:  "BR",
		Timezone:     "UTC",
		Locale:       "en-US",
		PayinEnabled: true,
		OperatorId:   1,
	})
	if err != nil {
		t.Fatalf("CreateMerchant: %v", err)
	}
	createdMerchantID = mResp.Merchant.Id
	cleanMerchantLedgerRows(dbLedger, createdMerchantID)
	evictGoZeroTestCaches(t, redisAddr)

	_, err = ledgerCli.CreditPayin(ctx, &ledgerpb.CreditPayinReq{
		IdempotencyKey: "FND_FUND_" + runTag,
		OrderNo:        "FND_FUND_" + runTag,
		MerchantId:     createdMerchantID,
		Currency:       "BRL",
		OrderAmount:    "900.00",
		MerchantFee:    "11.50",
	})
	if err != nil {
		t.Fatalf("CreditPayin: %v", err)
	}

	// =========================================================================
	// 2. analytics_rpc: 日统计写入 -> 多维趋势看板 -> 利润分页 -> 安全 CSV 导出校验
	// =========================================================================
	for _, st := range []*anapb.UpsertDailyTradeStatReq{
		{
			StatDate: statDate, MerchantId: createdMerchantID, ChannelCode: statChA, MethodCode: "PIX",
			CountryCode: "BR", Currency: "BRL", BizType: 1, TotalCount: 10, SuccessCount: 9, FailCount: 1,
			TotalAmount: "1000.00", SuccessAmount: "900.00", MerchantIncome: "20.00", ChannelCost: "5.00", UsdFxRate: "0.20",
		},
		{
			StatDate: statDate, MerchantId: createdMerchantID, ChannelCode: statChB, MethodCode: "BOLETO",
			CountryCode: "BR", Currency: "BRL", BizType: 1, TotalCount: 5, SuccessCount: 5, FailCount: 0,
			TotalAmount: "500.00", SuccessAmount: "500.00", MerchantIncome: "10.00", ChannelCost: "2.00", UsdFxRate: "0.20",
		},
	} {
		if _, err := analyticsCli.UpsertDailyTradeStat(ctx, st); err != nil {
			t.Fatalf("UpsertDailyTradeStat(%s): %v", st.ChannelCode, err)
		}
	}

	trendCh, err := analyticsCli.GetTrendDashboard(ctx, &anapb.GetTrendDashboardReq{
		Dimension: "channel", RangeType: "month", BizType: 1, Currency: "BRL", MerchantId: createdMerchantID,
	})
	if err != nil {
		t.Fatalf("GetTrendDashboard: %v", err)
	}
	if len(trendCh.Points) != 2 {
		t.Fatalf("expected 2 channel trend points, got %d", len(trendCh.Points))
	}
	profitResp, err := analyticsCli.ListDailyProfit(ctx, &anapb.ListDailyProfitReq{
		StartDate: statDate, EndDate: statDate, Currency: "BRL", MerchantId: createdMerchantID, Page: 1, PageSize: 20,
	})
	if err != nil || profitResp.Total != 2 {
		t.Fatalf("ListDailyProfit got total=%d err=%v, want 2", profitResp.GetTotal(), err)
	}
	var sumProfit decimal.Decimal
	for _, item := range profitResp.Items {
		d, _ := decimal.NewFromString(item.FinalProfit)
		sumProfit = sumProfit.Add(d)
	}
	if !sumProfit.Equal(decimal.RequireFromString("23.00")) {
		t.Fatalf("sum final profit = %s, want 23.00", sumProfit.String())
	}

	expResp, err := analyticsCli.CreateExportTask(ctx, &anapb.CreateExportTaskReq{
		RequesterType: 1,
		RequesterId:   1,
		MerchantId:    createdMerchantID,
		ReportType:    "DAILY_PROFIT",
		FileFormat:    "csv",
		FilterParams:  fmt.Sprintf(`{"start_date":%q,"end_date":%q,"currency":"BRL"}`, statDate, statDate),
	})
	if err != nil {
		t.Fatalf("CreateExportTask: %v", err)
	}
	createdExportNo = expResp.ExportNo
	if expResp.Status != 3 || expResp.RowCount != 2 || expResp.StoragePath == "" {
		t.Fatalf("unexpected export response: %+v", expResp)
	}
	csvBytes, err := os.ReadFile(expResp.StoragePath)
	if err != nil {
		t.Fatalf("read exported csv: %v", err)
	}
	if !bytes.HasPrefix(csvBytes, []byte{0xEF, 0xBB, 0xBF}) {
		t.Fatalf("exported csv missing UTF-8 BOM")
	}
	sum := sha256.Sum256(csvBytes)
	if hex.EncodeToString(sum[:]) != expResp.FileSha256 {
		t.Fatalf("csv sha256 mismatch: got %s want %s", hex.EncodeToString(sum[:]), expResp.FileSha256)
	}
	// 验证 FilterParams 按 channel_code 精确过滤导出（应仅导出 1 行）
	expFiltered, err := analyticsCli.CreateExportTask(ctx, &anapb.CreateExportTaskReq{
		RequesterType: 1,
		RequesterId:   1,
		MerchantId:    createdMerchantID,
		ReportType:    "DAILY_PROFIT",
		FileFormat:    "csv",
		FilterParams:  fmt.Sprintf(`{"start_date":%q,"end_date":%q,"currency":"BRL","channel_code":%q}`, statDate, statDate, statChA),
	})
	if err != nil || expFiltered.RowCount != 1 {
		t.Fatalf("CreateExportTask filtered by channel_code expected 1 row, got resp=%+v err=%v", expFiltered, err)
	}
	_, _ = dbAnalytics.Exec("DELETE FROM t_report_export_task WHERE export_no = ?", expFiltered.ExportNo)

	listExp, err := analyticsCli.ListExportTasks(ctx, &anapb.ListExportTasksReq{
		Page: 1, PageSize: 10, RequesterType: 1, MerchantId: createdMerchantID,
	})
	if err != nil || listExp.Total == 0 {
		t.Fatalf("ListExportTasks failed: resp=%+v err=%v", listExp, err)
	}

	// =========================================================================
	// 3. im_rpc: 机器人与群配置 -> 告警 Webhook 幂等投递 -> 群内 /balance 查账与 /approve 权限拦截
	// =========================================================================
	botResp, err := imCli.UpsertBot(ctx, &impb.UpsertBotReq{
		BotCode:     botCode,
		BotName:     "Ops E2E Bot",
		ImPlatform:  4, // Custom Webhook
		WebhookUrl:  imWebhookSrv.URL,
		SecretPlain: "super-secret-bot-token",
		Status:      1,
		OperatorId:  1,
	})
	if err != nil || !botResp.Bot.HasSecret {
		t.Fatalf("UpsertBot failed: resp=%+v err=%v", botResp, err)
	}
	grpResp, err := imCli.UpsertGroup(ctx, &impb.UpsertGroupReq{
		GroupCode:           groupCode,
		GroupName:           "Merchant Ops Group",
		ImPlatform:          4,
		BotId:               botResp.Bot.Id,
		ExternalChatId:      chatID,
		GroupType:           2,
		MerchantId:          createdMerchantID,
		EnableBalanceQuery:  true,
		EnableOrderQuery:    true,
		EnablePayoutConfirm: true,
		AuthorizedUsers:     `["@ops_chief"]`,
		Locale:              "en-US",
		Status:              1,
		OperatorId:          1,
	})
	if err != nil {
		t.Fatalf("UpsertGroup: %v", err)
	}
	createdGroupID = grpResp.Group.Id

	idemKey := "fnd-alert-" + runTag
	msg1, err := imCli.SendMessage(ctx, &impb.SendMessageReq{
		IdempotencyKey: idemKey,
		GroupCode:      groupCode,
		SceneCode:      "PAYOUT_CONFIRM",
		Severity:       2,
		Title:          "Large Payout Alert",
		Content:        "Merchant balance ready",
	})
	if err != nil || msg1.Status != 2 {
		t.Fatalf("SendMessage #1 failed: resp=%+v err=%v", msg1, err)
	}
	msg2, err := imCli.SendMessage(ctx, &impb.SendMessageReq{
		IdempotencyKey: idemKey,
		GroupCode:      groupCode,
		SceneCode:      "PAYOUT_CONFIRM",
		Severity:       2,
		Title:          "Large Payout Alert",
		Content:        "Merchant balance ready",
	})
	if err != nil || msg2.MsgNo != msg1.MsgNo {
		t.Fatalf("SendMessage idempotency failed: msg1=%+v msg2=%+v err=%v", msg1, msg2, err)
	}
	imMu.Lock()
	deliveredCount := len(imWebhooks)
	imMu.Unlock()
	if deliveredCount != 1 {
		t.Fatalf("expected exactly 1 webhook delivery due to idempotency, got %d", deliveredCount)
	}

	// 未签名入站请求必须被 fail-closed 拦截（PermissionDenied）
	if _, unsignedErr := imCli.HandleInboundEvent(ctx, &impb.HandleInboundEventReq{
		ImPlatform:     4,
		BotCode:        botCode,
		ExternalChatId: chatID,
		ExternalMsgId:  "msg-unsigned-" + runTag,
		SenderUserId:   "u-1",
		SenderUsername: "ops_chief",
		RawText:        "/balance BRL",
	}); status.Code(unsignedErr) != codes.PermissionDenied {
		t.Fatalf("unsigned HandleInboundEvent expected PermissionDenied, got err=%v", unsignedErr)
	}

	signCustomInbound := func(payload map[string]any) ([]byte, map[string]string) {
		raw, _ := json.Marshal(payload)
		ts := strconv.FormatInt(time.Now().UTC().Unix(), 10)
		return raw, map[string]string{
			command.HeaderCustomTimestamp: ts,
			command.HeaderCustomSignature: command.SignCustomWebhook("super-secret-bot-token", ts, raw),
		}
	}

	balPayload, balHdrs := signCustomInbound(map[string]any{
		"chat_id":         chatID,
		"msg_id":          "msg-bal-" + runTag,
		"sender_user_id":  "u-1",
		"sender_username": "ops_chief",
		"text":            "/balance BRL",
	})
	balEvt, err := imCli.HandleInboundEvent(ctx, &impb.HandleInboundEventReq{
		ImPlatform: 4,
		BotCode:    botCode,
		RawPayload: balPayload,
		Headers:    balHdrs,
	})
	if err != nil || balEvt.ExecStatus != 1 || !strings.Contains(balEvt.ReplyText, "888.50") {
		t.Fatalf("/balance inbound failed: resp=%+v err=%v", balEvt, err)
	}
	denyPayload, denyHdrs := signCustomInbound(map[string]any{
		"chat_id":         chatID,
		"msg_id":          "msg-deny-" + runTag,
		"sender_user_id":  "u-999",
		"sender_username": "mallory",
		"text":            "/approve CF_FAKE_001",
	})
	denyEvt, err := imCli.HandleInboundEvent(ctx, &impb.HandleInboundEventReq{
		ImPlatform: 4,
		BotCode:    botCode,
		RawPayload: denyPayload,
		Headers:    denyHdrs,
	})
	if err != nil || denyEvt.ExecStatus == 1 {
		t.Fatalf("unauthorized /approve should be rejected: resp=%+v err=%v", denyEvt, err)
	}
	cmdLogs, err := imCli.ListCommandLogs(ctx, &impb.ListCommandLogsReq{Page: 1, PageSize: 10, GroupId: createdGroupID})
	if err != nil || cmdLogs.Total != 2 {
		t.Fatalf("expected 2 command audit logs, got total=%d err=%v", cmdLogs.GetTotal(), err)
	}

	// =========================================================================
	// 4. portal BFF + merchant_rpc 子账号认证与租户隔离自服务链路
	// =========================================================================
	if _, err := merchantCli.UpsertMerchantUser(ctx, &merchantpb.UpsertMerchantUserReq{
		MerchantId:    createdMerchantID,
		UserName:      "portal_admin",
		Email:         "admin@fnd.example.com",
		PasswordPlain: "StrongPass!2026",
		RoleId:        1,
		IsMaster:      true,
		Status:        1,
		ClientIp:      "127.0.0.1",
	}); err != nil {
		t.Fatalf("UpsertMerchantUser: %v", err)
	}

	portalBase := fmt.Sprintf("http://127.0.0.1:%d", portalPort)
	httpCli := &http.Client{Timeout: 5 * time.Second}

	// 验证全部 6 个下游 RPC 启动后，portal /readyz 返回 200 ready 且所有依赖检查均为 ok
	readyResp, err := httpCli.Get(portalBase + "/readyz")
	if err != nil {
		t.Fatalf("GET portal /readyz failed: %v", err)
	}
	readyRaw, _ := io.ReadAll(readyResp.Body)
	_ = readyResp.Body.Close()
	if readyResp.StatusCode != http.StatusOK || !strings.Contains(string(readyRaw), `"ready"`) {
		t.Fatalf("expected portal /readyz 200 ready, got status=%d body=%s", readyResp.StatusCode, string(readyRaw))
	}

	doPortal := func(method, path, token string, body any) (int, []byte) {
		var rdr io.Reader
		if body != nil {
			b, _ := json.Marshal(body)
			rdr = bytes.NewReader(b)
		}
		req, err := http.NewRequestWithContext(ctx, method, portalBase+path, rdr)
		if err != nil {
			t.Fatalf("new req %s %s: %v", method, path, err)
		}
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		resp, err := httpCli.Do(req)
		if err != nil {
			t.Fatalf("http %s %s: %v", method, path, err)
		}
		defer resp.Body.Close()
		raw, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, raw
	}

	// 4.1 开启后台 IP 白名单（仅允许 203.0.113.0/24）时，本机 127.0.0.1 登录必须被拦截返回 401
	if _, err := merchantCli.UpdateMerchantPortalIP(ctx, &merchantpb.UpdateMerchantPortalIPReq{
		MerchantId:        createdMerchantID,
		EnableIpWhitelist: true,
		IpWhitelist:       "203.0.113.0/24",
		OperatorId:        1,
		ClientIp:          "127.0.0.1",
	}); err != nil {
		t.Fatalf("UpdateMerchantPortalIP(deny): %v", err)
	}
	if code, rawDeny := doPortal(http.MethodPost, "/portal/v1/auth/login", "", map[string]string{
		"merchant_no": merchantNo, "user_name": "portal_admin", "password": "StrongPass!2026",
	}); code != http.StatusUnauthorized || !strings.Contains(string(rawDeny), "whitelist") {
		t.Fatalf("login outside portal ip whitelist got %d body=%s, want 401 whitelist deny", code, string(rawDeny))
	}
	// 将 127.0.0.1/32 加入白名单后放行
	if _, err := merchantCli.UpdateMerchantPortalIP(ctx, &merchantpb.UpdateMerchantPortalIPReq{
		MerchantId:        createdMerchantID,
		EnableIpWhitelist: true,
		IpWhitelist:       "203.0.113.0/24,127.0.0.1/32",
		OperatorId:        1,
		ClientIp:          "127.0.0.1",
	}); err != nil {
		t.Fatalf("UpdateMerchantPortalIP(allow): %v", err)
	}

	// 4.2 错误密码必须返回 401
	if code, _ := doPortal(http.MethodPost, "/portal/v1/auth/login", "", map[string]string{
		"merchant_no": merchantNo, "user_name": "portal_admin", "password": "WrongPassword!1",
	}); code != http.StatusUnauthorized {
		t.Fatalf("wrong password login got %d, want 401", code)
	}

	// 4.3 正确密码登录获取 Bearer JWT
	code, raw := doPortal(http.MethodPost, "/portal/v1/auth/login", "", map[string]string{
		"merchant_no": merchantNo, "user_name": "portal_admin", "password": "StrongPass!2026",
	})
	if code != http.StatusOK {
		t.Fatalf("valid login got %d: %s", code, string(raw))
	}
	var loginResp struct {
		AccessToken string `json:"access_token"`
		TokenType   string `json:"token_type"`
	}
	if err := json.Unmarshal(raw, &loginResp); err != nil || loginResp.AccessToken == "" {
		t.Fatalf("parse login resp: %v raw=%s", err, string(raw))
	}

	// 4.4 验证商户门户自助改密与新令牌换发
	code, raw = doPortal(http.MethodPost, "/portal/v1/auth/change-password", loginResp.AccessToken, map[string]string{
		"old_password": "StrongPass!2026",
		"new_password": "NewStrongPass!2026",
	})
	if code != http.StatusOK {
		t.Fatalf("portal change-password got %d: %s", code, string(raw))
	}
	if err := json.Unmarshal(raw, &loginResp); err != nil || loginResp.AccessToken == "" {
		t.Fatalf("parse refreshed token: %v raw=%s", err, string(raw))
	}

	// 4.5 未开启代付开关时，门户创建代付必须被 VerifyMerchantAccess 实时拦截返回 403
	if code, _ := doPortal(http.MethodPost, "/portal/v1/payout/orders", loginResp.AccessToken, map[string]any{
		"merchant_order_no": "MPO_BLOCK_" + runTag, "method_code": "PIX", "country_code": "BR",
		"currency": "BRL", "apply_amount": "10.00", "account_no": "pix-1", "account_name": "Alice",
	}); code != http.StatusForbidden {
		t.Fatalf("portal payout with payout_enabled=false got %d, want 403", code)
	}

	// 4.3 未携带 Token 访问 profile 必须返回 401
	if code, _ := doPortal(http.MethodGet, "/portal/v1/profile", "", nil); code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated profile got %d, want 401", code)
	}

	// 4.4 携带合法 Token 查询档案、资金余额与模拟回调联调
	code, raw = doPortal(http.MethodGet, "/portal/v1/profile", loginResp.AccessToken, nil)
	if code != http.StatusOK || !strings.Contains(string(raw), merchantNo) {
		t.Fatalf("portal profile got %d: %s", code, string(raw))
	}
	code, raw = doPortal(http.MethodGet, "/portal/v1/accounts?currency=BRL", loginResp.AccessToken, nil)
	if code != http.StatusOK || !strings.Contains(string(raw), "888.50") {
		t.Fatalf("portal accounts got %d: %s", code, string(raw))
	}
	code, raw = doPortal(http.MethodGet, "/portal/v1/payin/orders", loginResp.AccessToken, nil)
	if code != http.StatusOK {
		t.Fatalf("portal payin orders got %d: %s", code, string(raw))
	}
	code, raw = doPortal(http.MethodGet, "/portal/v1/dictionaries", loginResp.AccessToken, nil)
	if code != http.StatusOK {
		t.Fatalf("portal dictionaries got %d: %s", code, string(raw))
	}
	code, raw = doPortal(http.MethodPost, "/portal/v1/notify/mock", loginResp.AccessToken, map[string]any{
		"biz_type":      1,
		"mock_order_no": "MOCK_PI_" + runTag,
		"mock_status":   "SUCCESS",
		"target_url":    mockCbSrv.URL,
		"payload_json":  `{"event":"PAYIN_SUCCESS","amount":"100.00"}`,
		"reason":        "portal self-service webhook test",
	})
	if code != http.StatusOK {
		t.Fatalf("portal notify mock got %d: %s", code, string(raw))
	}
	mockCbMu.Lock()
	gotMockCb := mockCbCount
	mockCbMu.Unlock()
	if gotMockCb != 1 {
		t.Fatalf("expected 1 mock callback received, got %d", gotMockCb)
	}

	t.Logf("Foundation Services E2E PASSED: analytics CSV export(%s, sha256 verified), IM webhook & /balance(%s), portal JWT login & self-service APIs!", createdExportNo, groupCode)
}
