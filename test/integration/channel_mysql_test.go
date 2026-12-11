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

	"trade_go/app/channel/rpc/channel"
	"trade_go/app/channel/rpc/pb"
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
	acctGlobal := "IT_SBX_GMID_" + runTag
	prodPayin := "IT_PROD_PIX_SMALL_" + runTag
	prodPayinLarge := "IT_PROD_PIX_LARGE_" + runTag
	prodPayinGlobal := "IT_PROD_PIX_GLB_" + runTag
	prodPayout := "IT_PROD_PIX_OUT_" + runTag
	kwPrefix := "IT_SBX_"

	cleanup := func() {
		_, _ = db.Exec("DELETE FROM t_channel_payin_log WHERE channel_code LIKE 'IT_SBX_%'")
		_, _ = db.Exec("DELETE FROM t_channel_payout_log WHERE channel_code LIKE 'IT_SBX_%'")
		_, _ = db.Exec("DELETE FROM t_channel_audit_log WHERE channel_code LIKE 'IT_SBX_%' OR channel_code IN ('GLOBAL_DOMAIN_POOL','GLOBAL_PROXY_POOL','POLICY_CLEAR','')")
		_, _ = db.Exec("DELETE FROM t_outbox_event WHERE event_key LIKE 'IT_SBX_%'")
		_, _ = db.Exec("DELETE FROM t_channel_balance WHERE channel_code LIKE 'IT_SBX_%'")
		_, _ = db.Exec("DELETE FROM t_channel_cost_rule WHERE rule_code LIKE 'IT_COST_%'")
		_, _ = db.Exec("DELETE FROM t_channel_proxy_pool WHERE proxy_name LIKE 'IT_PROXY_%'")
		_, _ = db.Exec("DELETE FROM t_route_rule_target WHERE rule_id IN (SELECT id FROM t_route_rule WHERE rule_code LIKE 'IT_RR_%')")
		_, _ = db.Exec("DELETE FROM t_route_rule WHERE rule_code LIKE 'IT_RR_%'")
		_, _ = db.Exec("DELETE FROM t_channel_schedule WHERE schedule_code LIKE 'IT_SCH_%'")
		_, _ = db.Exec("DELETE FROM t_channel_circuit_rule WHERE rule_code LIKE 'IT_CIR_%'")
		_, _ = db.Exec("DELETE FROM t_channel_error_mapping WHERE channel_code LIKE 'IT_SBX_%'")
		_, _ = db.Exec("DELETE FROM t_channel_bank WHERE channel_code LIKE 'IT_SBX_%'")
		_, _ = db.Exec("DELETE FROM t_merchant_channel_policy WHERE target_id IN (8801, 8802, 7701, 990002, 990003)")
		_, _ = db.Exec("DELETE FROM t_channel_domain_pool WHERE domain_name LIKE 'IT_DOM_%'")
		_, _ = db.Exec("DELETE FROM t_channel_cost_rule WHERE rule_code LIKE 'DEFAULT_IT_PP_%'")
		_, _ = db.Exec("DELETE FROM t_channel_product WHERE product_code LIKE 'IT_PROD_%' OR product_code LIKE 'IT_PP_%'")
		_, _ = db.Exec("DELETE FROM t_channel_account WHERE account_code LIKE 'IT_SBX_%' OR account_code LIKE 'IT_PP_%'")
		_, _ = db.Exec("DELETE FROM t_channel WHERE channel_code LIKE 'IT_SBX_%' OR channel_code LIKE 'IT_PP_%'")
		_, _ = db.Exec("DELETE FROM t_channel_audit_log WHERE channel_code LIKE 'IT_PP_%'")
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

	// 1. 验证适配器元数据包含极简零配置 sandbox 与真实跨境通道 payplus
	metaResp, err := cli.ListAdapterMetadata(ctx, &pb.ListAdapterMetadataReq{})
	if err != nil {
		t.Fatalf("ListAdapterMetadata failed: %v", err)
	}
	var foundSandbox, foundPayPlus bool
	for _, it := range metaResp.Items {
		if it.Code == "sandbox" && len(it.ConfigSchema) == 0 && it.Capabilities.SupportsPartialPayout {
			foundSandbox = true
		}
		if it.Code == "payplus" && len(it.ConfigSchema) >= 6 && len(it.TradeWays) >= 8 && it.Capabilities.SupportsPayin && it.Capabilities.SupportsPayout {
			foundPayPlus = true
		}
	}
	if !foundSandbox || !foundPayPlus {
		t.Fatalf("expected sandbox and payplus metadata, got %+v", metaResp.Items)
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
		strings.Join(upLatam.Channel.SupportedCurrencies, ",") != "BRL,MXN,USD" ||
		strings.TrimSpace(upLatam.Channel.CallbackToken) == "" {
		t.Fatalf("unexpected normalized channel scope or missing callback_token: %+v", upLatam.Channel)
	}
	latamCallbackToken := upLatam.Channel.CallbackToken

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
		t.Fatalf("UpsertChannelAccount LATAM failed: %v", err)
	}
	if _, err := cli.UpsertChannelAccount(ctx, &pb.UpsertChannelAccountReq{
		AccountCode:        acctGlobal,
		ChannelCode:        chGlobal,
		AccountName:        "Global Sandbox MID 01",
		SettlementCurrency: "BRL",
		Weight:             100,
		Status:             1,
		OperatorId:         1001,
	}); err != nil {
		t.Fatalf("UpsertChannelAccount GLOBAL failed: %v", err)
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

	pSmallResp, err := cli.UpsertChannelProduct(ctx, &pb.UpsertChannelProductReq{
		ProductCode:   prodPayin,
		ProductName:   "PIX 小额档(10-500)",
		AccountCode:   acctLatam,
		BizType:       1,
		MethodCode:    "PIX",
		CountryCode:   "BR",
		Currency:      "BRL",
		MinAmount:     "10.00",
		MaxAmount:     "500.00",
		SupportRefund: true,
		Priority:      10,
		Status:        1,
		OperatorId:    1001,
	})
	if err != nil {
		t.Fatalf("UpsertChannelProduct payin small failed: %v", err)
	}
	// 同通道同 MID 同支付方式再配置第二档大额产品（验证已解除唯一键限制）
	pLargeResp, err := cli.UpsertChannelProduct(ctx, &pb.UpsertChannelProductReq{
		ProductCode:   prodPayinLarge,
		ProductName:   "PIX 大额档(500.01-5000)",
		AccountCode:   acctLatam,
		BizType:       1,
		MethodCode:    "PIX",
		CountryCode:   "BR",
		Currency:      "BRL",
		MinAmount:     "500.01",
		MaxAmount:     "5000.00",
		SupportRefund: true,
		Priority:      20,
		Status:        1,
		OperatorId:    1001,
	})
	if err != nil {
		t.Fatalf("UpsertChannelProduct payin large failed: %v", err)
	}
	pGlobalResp, err := cli.UpsertChannelProduct(ctx, &pb.UpsertChannelProductReq{
		ProductCode: prodPayinGlobal,
		ProductName: "Global PIX 通道",
		AccountCode: acctGlobal,
		BizType:     1,
		MethodCode:  "PIX",
		CountryCode: "BR",
		Currency:    "BRL",
		MinAmount:   "10.00",
		MaxAmount:   "5000.00",
		Priority:    30,
		Status:      1,
		OperatorId:  1001,
	})
	if err != nil {
		t.Fatalf("UpsertChannelProduct payin global failed: %v", err)
	}
	listProds, err := cli.ListChannelProducts(ctx, &pb.ListChannelProductsReq{AccountCode: acctLatam, BizType: 1, MethodCode: "PIX", Currency: "BRL"})
	if err != nil || len(listProds.Items) != 2 {
		t.Fatalf("expected 2 PIX limit tiers on %s, got resp=%+v err=%v", acctLatam, listProds, err)
	}
	if _, err := cli.UpsertChannelProduct(ctx, &pb.UpsertChannelProductReq{
		ProductCode: prodPayout,
		ProductName: "PIX 代付",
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

	// 5.1 批量配置与分级继承（代理 -> 商户组 -> 商户覆盖 -> 清空恢复继承）实库热更新验证
	// (a) 给代理 8801 绑定 LATAM 的小额 + 大额两个同方式产品 -> 下级商户 990002 自动继承代理配置并按金额分档切换
	if _, err := cli.BatchAssignChannelPolicies(ctx, &pb.BatchAssignChannelPoliciesReq{
		TargetType:    3, // 代理
		TargetIds:     []uint64{8801},
		ProductIds:    []uint64{pSmallResp.Id, pLargeResp.Id},
		PolicyType:    1,
		Mode:          "REPLACE",
		AllowFailover: true,
		OperatorId:    1001,
	}); err != nil {
		t.Fatalf("BatchAssignChannelPolicies agent failed: %v", err)
	}
	rAgentSmall, err := cli.SelectRoute(ctx, &pb.SelectRouteReq{
		TraceId: "tr-ag-s", BizType: 1, MerchantId: 990002, AgentChain: []uint64{8802, 8801},
		MethodCode: "PIX", CountryCode: "BR", Currency: "BRL", Amount: "100.00",
	})
	if err != nil || len(rAgentSmall.Candidates) != 1 || rAgentSmall.Candidates[0].ProductCode != prodPayin || rAgentSmall.Candidates[0].PolicyScope != "AGENT" {
		t.Fatalf("expected sub-merchant to inherit agent small tier %s, got resp=%+v err=%v", prodPayin, rAgentSmall, err)
	}
	rAgentLarge, err := cli.SelectRoute(ctx, &pb.SelectRouteReq{
		TraceId: "tr-ag-l", BizType: 1, MerchantId: 990002, AgentChain: []uint64{8802, 8801},
		MethodCode: "PIX", CountryCode: "BR", Currency: "BRL", Amount: "1000.00",
	})
	if err != nil || len(rAgentLarge.Candidates) != 1 || rAgentLarge.Candidates[0].ProductCode != prodPayinLarge || rAgentLarge.Candidates[0].PolicyScope != "AGENT" {
		t.Fatalf("expected sub-merchant to inherit agent large tier %s, got resp=%+v err=%v", prodPayinLarge, rAgentLarge, err)
	}

	// (b) 给商户组 7701 绑定 Global PIX -> 商户组优先级高于代理链
	if _, err := cli.BatchAssignChannelPolicies(ctx, &pb.BatchAssignChannelPoliciesReq{
		TargetType:    2, // 商户组
		TargetIds:     []uint64{7701},
		ProductIds:    []uint64{pGlobalResp.Id},
		PolicyType:    1,
		Mode:          "REPLACE",
		AllowFailover: true,
		OperatorId:    1001,
	}); err != nil {
		t.Fatalf("BatchAssignChannelPolicies group failed: %v", err)
	}
	rGroup, err := cli.SelectRoute(ctx, &pb.SelectRouteReq{
		TraceId: "tr-grp", BizType: 1, MerchantId: 990002, GroupIds: []uint64{7701}, AgentChain: []uint64{8802, 8801},
		MethodCode: "PIX", CountryCode: "BR", Currency: "BRL", Amount: "100.00",
	})
	if err != nil || len(rGroup.Candidates) != 1 || rGroup.Candidates[0].ProductCode != prodPayinGlobal || rGroup.Candidates[0].PolicyScope != "GROUP" {
		t.Fatalf("expected group policy %s to override agent, got resp=%+v err=%v", prodPayinGlobal, rGroup, err)
	}

	// (c) 批量给商户 [990002, 990003] 单独绑定 PIX 小额档 -> 商户自身覆盖组与代理，且 1000.00 严格隔离不外泄
	assignResp, err := cli.BatchAssignChannelPolicies(ctx, &pb.BatchAssignChannelPoliciesReq{
		TargetType:    1, // 指定商户
		TargetIds:     []uint64{990002, 990003},
		ProductIds:    []uint64{pSmallResp.Id},
		PolicyType:    1,
		Mode:          "REPLACE",
		AllowFailover: true,
		OperatorId:    1001,
	})
	if err != nil || assignResp.AffectedCount != 2 {
		t.Fatalf("BatchAssignChannelPolicies merchants failed: resp=%+v err=%v", assignResp, err)
	}
	rMerch, err := cli.SelectRoute(ctx, &pb.SelectRouteReq{
		TraceId: "tr-m1", BizType: 1, MerchantId: 990002, GroupIds: []uint64{7701}, AgentChain: []uint64{8802, 8801},
		MethodCode: "PIX", CountryCode: "BR", Currency: "BRL", Amount: "100.00",
	})
	if err != nil || len(rMerch.Candidates) != 1 || rMerch.Candidates[0].ProductCode != prodPayin || rMerch.Candidates[0].PolicyScope != "MERCHANT" {
		t.Fatalf("expected merchant override %s, got resp=%+v err=%v", prodPayin, rMerch, err)
	}
	rMerchBlocked, err := cli.SelectRoute(ctx, &pb.SelectRouteReq{
		TraceId: "tr-m2", BizType: 1, MerchantId: 990002, GroupIds: []uint64{7701}, AgentChain: []uint64{8802, 8801},
		MethodCode: "PIX", CountryCode: "BR", Currency: "BRL", Amount: "1000.00",
	})
	if err != nil || len(rMerchBlocked.Candidates) != 0 {
		t.Fatalf("expected 0 candidates when merchant only bound small tier, got resp=%+v err=%v", rMerchBlocked, err)
	}

	// (d) 清空商户 990002 专属配置 -> 零重启立即恢复继承商户组 7701 配置
	if _, err := cli.ClearChannelPolicies(ctx, &pb.ClearChannelPoliciesReq{
		TargetType: 1, TargetIds: []uint64{990002}, BizType: 1, MethodCode: "PIX", Currency: "BRL", OperatorId: 1001,
	}); err != nil {
		t.Fatalf("ClearChannelPolicies failed: %v", err)
	}
	rRestored, err := cli.SelectRoute(ctx, &pb.SelectRouteReq{
		TraceId: "tr-m3", BizType: 1, MerchantId: 990002, GroupIds: []uint64{7701}, AgentChain: []uint64{8802, 8801},
		MethodCode: "PIX", CountryCode: "BR", Currency: "BRL", Amount: "100.00",
	})
	if err != nil || len(rRestored.Candidates) != 1 || rRestored.Candidates[0].ProductCode != prodPayinGlobal || rRestored.Candidates[0].PolicyScope != "GROUP" {
		t.Fatalf("expected merchant to restore GROUP inheritance immediately after clear, got resp=%+v err=%v", rRestored, err)
	}
	polList, err := cli.ListChannelPolicies(ctx, &pb.ListChannelPoliciesReq{TargetType: 3, TargetId: 8801, BizType: 1})
	if err != nil || len(polList.Items) != 2 {
		t.Fatalf("expected 2 agent policies in ListChannelPolicies, got resp=%+v err=%v", polList, err)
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
		CallbackToken: latamCallbackToken, SourceIp: "203.0.113.5", RawBody: payinCbBody,
	}); status.Code(err) != codes.PermissionDenied {
		t.Fatalf("expected PermissionDenied for unlisted webhook IP, got %v", err)
	}
	// 验证统一 /webhook/{token} 路径：不传 channel_code 与 biz_type，仅凭 callback_token 反查通道并自动识别代收业务方向
	payinCbResp, err := cli.ParseCallback(ctx, &pb.ParseCallbackReq{
		TraceId: "tr-cb-pi", CallbackToken: latamCallbackToken,
		SourceIp: "10.99.2.8", RawBody: payinCbBody,
	})
	if err != nil || payinCbResp.StandardStatus != "SUCCESS" || payinCbResp.AckBody != "SUCCESS" ||
		payinCbResp.BizType != 1 || payinCbResp.ChannelCode != chLatam {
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
		TraceId: "tr-cb-po", CallbackToken: latamCallbackToken,
		SourceIp: "10.99.2.8", RawBody: payoutCbBody,
	})
	if err != nil || payoutCbResp.StandardStatus != "PARTIAL_SUCCESS" || payoutCbResp.SuccessAmount != "300" ||
		payoutCbResp.BizType != 2 || payoutCbResp.ChannelCode != chLatam {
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

	// 10. 验证 P0 治理闭环：定时维护热拦截 -> 路由规则排序 -> 熔断规则与人工恢复 -> 错误码映射 -> 代付银行码自动转换
	// (a) 创建覆盖当前时刻的一次性维护窗口锁定 pSmallResp.Id -> SelectRoute 自动摘除该产品，删除后即时恢复
	schCode := "IT_SCH_" + runTag
	nowUTC := time.Now().UTC()
	if _, err := cli.UpsertChannelSchedule(ctx, &pb.UpsertChannelScheduleReq{
		ScheduleCode: schCode,
		ScheduleName: "临时维护演练",
		ScopeType:    3, // 产品级
		ScopeId:      pSmallResp.Id,
		ActionType:   1, // 窗口内停用跳过
		ScheduleType: 3, // 一次性
		Timezone:     "UTC",
		StartAt:      nowUTC.Add(-5 * time.Minute).Format(time.RFC3339),
		EndAt:        nowUTC.Add(15 * time.Minute).Format(time.RFC3339),
		Status:       1,
		OperatorId:   1001,
	}); err != nil {
		t.Fatalf("UpsertChannelSchedule failed: %v", err)
	}
	rDuringMaint, err := cli.SelectRoute(ctx, &pb.SelectRouteReq{
		TraceId: "tr-maint-1", BizType: 1, MerchantId: 990001,
		MethodCode: "PIX", CountryCode: "BR", Currency: "BRL", Amount: "100.00",
	})
	if err != nil {
		t.Fatalf("SelectRoute during maint failed: %v", err)
	}
	for _, c := range rDuringMaint.Candidates {
		if c.ProductCode == prodPayin {
			t.Fatalf("expected product %s to be skipped during active maintenance window", prodPayin)
		}
	}
	if _, err := cli.DeleteChannelSchedule(ctx, &pb.DeleteChannelScheduleReq{ScheduleCode: schCode, OperatorId: 1001}); err != nil {
		t.Fatalf("DeleteChannelSchedule failed: %v", err)
	}

	// (b) 路由规则 CRUD：将 prodPayinGlobal 排在 prodPayin 前面，验证 SelectRoute 按规则 Sort 生效后清理
	rrCode := "IT_RR_" + runTag
	if _, err := cli.UpsertRouteRule(ctx, &pb.UpsertRouteRuleReq{
		RuleCode: rrCode, RuleName: "巴西PIX全局优先规则",
		BizType: 1, TargetType: 1, MethodCode: "PIX", CountryCode: "BR", Currency: "BRL",
		Strategy: 1, EnableFailover: true, Priority: 5, Status: 1, OperatorId: 1001,
		Targets: []*pb.RouteRuleTargetInfo{
			{ChannelProductId: pGlobalResp.Id, Weight: 100, Sort: 1, Status: 1},
			{ChannelProductId: pSmallResp.Id, Weight: 100, Sort: 2, Status: 1},
		},
	}); err != nil {
		t.Fatalf("UpsertRouteRule failed: %v", err)
	}
	rByRule, err := cli.SelectRoute(ctx, &pb.SelectRouteReq{
		TraceId: "tr-rr-1", BizType: 1, MerchantId: 990001,
		MethodCode: "PIX", CountryCode: "BR", Currency: "BRL", Amount: "100.00",
	})
	if err != nil || len(rByRule.Candidates) < 2 || rByRule.Candidates[0].ProductCode != prodPayinGlobal {
		t.Fatalf("expected route rule to promote %s first, got resp=%+v err=%v", prodPayinGlobal, rByRule, err)
	}
	if _, err := cli.DeleteRouteRule(ctx, &pb.DeleteRouteRuleReq{RuleCode: rrCode, OperatorId: 1001}); err != nil {
		t.Fatalf("DeleteRouteRule failed: %v", err)
	}

	// (c) 熔断规则 CRUD & 人工恢复接口校验
	cirCode := "IT_CIR_" + runTag
	if _, err := cli.UpsertCircuitRule(ctx, &pb.UpsertCircuitRuleReq{
		RuleCode: cirCode, RuleName: "拉美代收熔断规则", BizType: 1, ChannelCode: chLatam,
		WindowSeconds: 120, MinRequests: 10, MinSuccessRate: "0.70", MaxConsecFails: 5,
		TriggerMode: 1, ActionType: 1, CooldownSeconds: 60, HalfOpenProbes: 2,
		AutoRecover: true, NotifyEnabled: true, Status: 1, OperatorId: 1001,
	}); err != nil {
		t.Fatalf("UpsertCircuitRule failed: %v", err)
	}
	if _, err := cli.ResetCircuitState(ctx, &pb.ResetCircuitStateReq{
		BizType: 1, ChannelCode: chLatam, Reason: "it check", OperatorId: 1001,
	}); err != nil {
		t.Fatalf("ResetCircuitState failed: %v", err)
	}

	// (d) 错误码映射与银行编码映射 CRUD + 代付银行码实时自动转换校验
	emResp, err := cli.UpsertErrorMapping(ctx, &pb.UpsertErrorMappingReq{
		ChannelCode: chLatam, BizType: 2, RawCode: "UP_TIMEOUT_99", StdCode: "CHANNEL_TIMEOUT",
		ErrorCategory: 3, IsFinalFail: false, AllowFailover: false, I18NKey: "err.channel.timeout", OperatorId: 1001,
	})
	if err != nil || emResp.Mapping == nil || emResp.Mapping.StdCode != "CHANNEL_TIMEOUT" {
		t.Fatalf("UpsertErrorMapping failed: resp=%+v err=%v", emResp, err)
	}
	bkResp, err := cli.UpsertChannelBank(ctx, &pb.UpsertChannelBankReq{
		CountryCode: "BR", BankCode: "BR_ITAU", BankName: "Itau Unibanco", BankShortName: "ITAU",
		ChannelCode: chLatam, ChannelBankCode: "ITAU_341", SupportPayout: true, Status: 1, OperatorId: 1001,
	})
	if err != nil || bkResp.Bank == nil || bkResp.Bank.ChannelBankCode != "ITAU_341" {
		t.Fatalf("UpsertChannelBank failed: resp=%+v err=%v", bkResp, err)
	}
	poMapped, err := cli.CreatePayout(ctx, &pb.CreatePayoutReq{
		TraceId: "tr-po-bk", OrderNo: "PO_CH_BK_01", MerchantId: 990001,
		ChannelCode: chLatam, AccountCode: acctLatam, MethodCode: "PIX",
		CountryCode: "BR", Currency: "BRL", MinorUnit: 2, Amount: "200.00",
		BankCode: "BR_ITAU", AccountNo: "123456", AccountName: "Bob",
	})
	if err != nil || poMapped.MappedBankCode != "ITAU_341" {
		t.Fatalf("expected CreatePayout to translate BR_ITAU -> ITAU_341, got resp=%+v err=%v", poMapped, err)
	}

	// (e) 通道子商户账号日限额实时累计与自动切通道校验：给 acctLatam 设置 250.00 日限额 -> 再下单 150.00 后（累计>=250）路由自动过滤 acctLatam
	if _, err := cli.UpsertChannelAccount(ctx, &pb.UpsertChannelAccountReq{
		AccountCode: acctLatam, ChannelCode: chLatam, AccountName: "拉美限额测试MID", Mid: "MID_LATAM_001",
		DailyLimit: "250.00", LimitCurrency: "BRL", LimitTimezone: "UTC", Weight: 100, Status: 1, OperatorId: 1001,
	}); err != nil {
		t.Fatalf("UpsertChannelAccount set daily_limit failed: %v", err)
	}
	if _, err := cli.CreatePayin(ctx, &pb.CreatePayinReq{
		TraceId: "tr-quota-1", OrderNo: "PI_CH_QT_01", MerchantId: 990001,
		ChannelCode: chLatam, AccountCode: acctLatam, MethodCode: "PIX",
		CountryCode: "BR", Currency: "BRL", MinorUnit: 2, Amount: "200.00",
	}); err != nil {
		t.Fatalf("CreatePayin quota consume failed: %v", err)
	}
	rQuota, err := cli.SelectRoute(ctx, &pb.SelectRouteReq{
		TraceId: "tr-quota-2", BizType: 1, MerchantId: 990001,
		MethodCode: "PIX", CountryCode: "BR", Currency: "BRL", Amount: "100.00",
	})
	if err != nil {
		t.Fatalf("SelectRoute after quota consume failed: %v", err)
	}
	for _, c := range rQuota.Candidates {
		if c.AccountCode == acctLatam {
			t.Fatalf("expected %s (used 200 + req 100 > daily_limit 250) to be filtered out by QuotaTracker", acctLatam)
		}
	}

	// 11. 验证 P1 闭环：通道成本规则 + 精准试算 + 成本最低优先选路 + 余额快照低水位预警 + 报文/审计日志查询 + 出口代理池加密管理
	// 恢复 acctLatam 无限额，以便与 acctGlobal 参与成本最低路由对比
	if _, err := cli.UpsertChannelAccount(ctx, &pb.UpsertChannelAccountReq{
		AccountCode: acctLatam, ChannelCode: chLatam, AccountName: "拉美沙盒MID", Mid: "MID_LATAM_001",
		DailyLimit: "0", LimitCurrency: "BRL", LimitTimezone: "UTC", Weight: 100, Status: 1, OperatorId: 1001,
	}); err != nil {
		t.Fatalf("restore acctLatam daily_limit failed: %v", err)
	}
	costExpensive := "IT_COST_EXP_" + runTag
	costCheap := "IT_COST_CHP_" + runTag
	if _, err := cli.UpsertChannelCostRule(ctx, &pb.UpsertChannelCostRuleReq{
		RuleCode: costExpensive, ChannelProductId: pSmallResp.Id, BizType: 1, FeeScene: 1, IsCommercial: -1,
		CalcMode: 3, Rate: "0.03", FixedFee: "1.00", Priority: 10, Status: 1, OperatorId: 1001,
	}); err != nil {
		t.Fatalf("UpsertChannelCostRule expensive failed: %v", err)
	}
	if _, err := cli.UpsertChannelCostRule(ctx, &pb.UpsertChannelCostRuleReq{
		RuleCode: costCheap, ChannelProductId: pGlobalResp.Id, BizType: 1, FeeScene: 1, IsCommercial: -1,
		CalcMode: 3, Rate: "0.01", FixedFee: "0.50", Priority: 10, Status: 1, OperatorId: 1001,
	}); err != nil {
		t.Fatalf("UpsertChannelCostRule cheap failed: %v", err)
	}
	estResp, err := cli.EstimateChannelCost(ctx, &pb.EstimateChannelCostReq{
		ChannelCode: chLatam, ChannelProductId: pSmallResp.Id, BizType: 1, FeeScene: 1, IsCommercial: -1,
		Currency: "BRL", Amount: "100.00",
	})
	if err != nil || !estResp.Matched || estResp.FeeAmount != "4" {
		t.Fatalf("expected EstimateChannelCost = 4 (100*0.03+1), got resp=%+v err=%v", estResp, err)
	}
	rrCost := "IT_RR_COST_" + runTag
	if _, err := cli.UpsertRouteRule(ctx, &pb.UpsertRouteRuleReq{
		RuleCode: rrCost, RuleName: "成本最低优先测试", BizType: 1, TargetType: 1,
		MethodCode: "PIX", CountryCode: "BR", Currency: "BRL", Strategy: 3, // 3: 成本最低优先
		EnableFailover: true, Priority: 1, Status: 1, OperatorId: 1001,
		Targets: []*pb.RouteRuleTargetInfo{
			{ChannelProductId: pSmallResp.Id, Weight: 100, Sort: 1, Status: 1},
			{ChannelProductId: pGlobalResp.Id, Weight: 100, Sort: 2, Status: 1},
		},
	}); err != nil {
		t.Fatalf("UpsertRouteRule lowest cost failed: %v", err)
	}
	rLowestCost, err := cli.SelectRoute(ctx, &pb.SelectRouteReq{
		TraceId: "tr-cost-1", BizType: 1, MerchantId: 990001,
		MethodCode: "PIX", CountryCode: "BR", Currency: "BRL", Amount: "100.00",
	})
	if err != nil || len(rLowestCost.Candidates) < 2 || rLowestCost.Candidates[0].ProductCode != prodPayinGlobal {
		t.Fatalf("expected lowest cost strategy to pick %s (fee 1.50 < 4.00) first, got resp=%+v err=%v", prodPayinGlobal, rLowestCost, err)
	}
	_, _ = cli.DeleteRouteRule(ctx, &pb.DeleteRouteRuleReq{RuleCode: rrCost, OperatorId: 1001})

	// (b) 渠道余额快照落库与低水位预警 Outbox 验证
	if _, err := cli.UpdateChannelBalanceAlert(ctx, &pb.UpdateChannelBalanceAlertReq{
		AccountCode: acctLatam, Currency: "BRL", AlertThreshold: "99999999.00", OperatorId: 1001, Reason: "it low alert",
	}); err != nil {
		t.Fatalf("UpdateChannelBalanceAlert failed: %v", err)
	}
	balAlertResp, err := cli.QueryBalance(ctx, &pb.QueryBalanceReq{
		TraceId: "tr-bal-alert", ChannelCode: chLatam, AccountCode: acctLatam, Currency: "BRL", OperatorId: 1001,
	})
	if err != nil || !balAlertResp.LowBalanceAlert {
		t.Fatalf("expected QueryBalance low_balance_alert=true, got resp=%+v err=%v", balAlertResp, err)
	}
	lowList, err := cli.ListChannelBalances(ctx, &pb.ListChannelBalancesReq{AccountCode: acctLatam, OnlyLowBalance: true})
	if err != nil || len(lowList.Items) != 1 || !lowList.Items[0].LowBalanceAlert {
		t.Fatalf("ListChannelBalances low alert mismatch: resp=%+v err=%v", lowList, err)
	}
	var outboxCnt int
	if err := db.QueryRow("SELECT COUNT(1) FROM t_outbox_event WHERE topic = 'trade.channel.balance_low' AND event_key = ?", acctLatam).Scan(&outboxCnt); err != nil || outboxCnt == 0 {
		t.Fatalf("expected trade.channel.balance_low outbox event for %s, count=%d err=%v", acctLatam, outboxCnt, err)
	}

	// (c) 代收/代付报文日志排查与配置变更审计日志检索验证
	piLogs, err := cli.ListChannelTradeLogs(ctx, &pb.ListChannelTradeLogsReq{BizType: 1, OrderNo: "PI_CH_HOT_01", Page: 1, PageSize: 10})
	if err != nil || piLogs.Total == 0 || len(piLogs.Items) == 0 {
		t.Fatalf("ListChannelTradeLogs payin failed: resp=%+v err=%v", piLogs, err)
	}
	poLogs, err := cli.ListChannelTradeLogs(ctx, &pb.ListChannelTradeLogsReq{BizType: 2, OrderNo: "PO_CH_BK_01", Page: 1, PageSize: 10})
	if err != nil || poLogs.Total == 0 || len(poLogs.Items) == 0 {
		t.Fatalf("ListChannelTradeLogs payout failed: resp=%+v err=%v", poLogs, err)
	}
	auditLogs, err := cli.ListChannelAuditLogs(ctx, &pb.ListChannelAuditLogsReq{ChannelCode: chLatam, Page: 1, PageSize: 10})
	if err != nil || auditLogs.Total == 0 {
		t.Fatalf("ListChannelAuditLogs failed: resp=%+v err=%v", auditLogs, err)
	}

	// (d) 出口代理池加密入库、查询与删除验证
	proxyName := "IT_PROXY_SG_" + runTag
	prxResp, err := cli.UpsertChannelProxy(ctx, &pb.UpsertChannelProxyReq{
		ProxyName: proxyName, ProxyType: "socks5", Endpoint: "127.0.0.1:1080",
		AuthPlain: "proxyuser:proxypass", EgressIp: "203.0.113.10", Status: 1, OperatorId: 1001,
	})
	if err != nil || prxResp.Proxy == nil || !prxResp.Proxy.HasAuth {
		t.Fatalf("UpsertChannelProxy failed: resp=%+v err=%v", prxResp, err)
	}
	prxList, err := cli.ListChannelProxies(ctx, &pb.ListChannelProxiesReq{Status: 1, ProxyType: "socks5"})
	if err != nil || len(prxList.Items) == 0 {
		t.Fatalf("ListChannelProxies failed: resp=%+v err=%v", prxList, err)
	}
	if _, err := cli.DeleteChannelProxy(ctx, &pb.DeleteChannelProxyReq{ProxyName: proxyName, OperatorId: 1001}); err != nil {
		t.Fatalf("DeleteChannelProxy failed: %v", err)
	}

	// (e) 一页式上游商户配置闭环（PayPlus 分组凭据动态必填 + 自动生成产品/默认成本 + 编辑留空保留密钥 + 取消勾选软停用）
	chPP := "IT_PP_CH_" + runTag
	acctPP := "IT_PP_MID_" + runTag
	if _, err := cli.UpsertChannel(ctx, &pb.UpsertChannelReq{
		ChannelCode: chPP, ChannelName: "IT PayPlus Channel", ChannelType: 4, AdapterCode: "payplus",
		SupportedCountries: []string{"US", "GB", "DE"}, SupportedCurrencies: []string{"USD", "GBP", "EUR"},
		Env: 1, ApiBaseUrl: "https://pay-sandbox.payplus.net", Status: 1, OperatorId: 1001,
	}); err != nil {
		t.Fatalf("UpsertChannel payplus failed: %v", err)
	}

	// e1. 新建模板拉取：应包含分组 ConfigSchema 与带国家/币种的 TradeWays
	blankSetup, err := cli.GetChannelAccountSetup(ctx, &pb.GetChannelAccountSetupReq{ChannelCode: chPP})
	if err != nil || blankSetup.Adapter == nil || len(blankSetup.Adapter.ConfigSchema) == 0 || len(blankSetup.Adapter.TradeWays) == 0 {
		t.Fatalf("GetChannelAccountSetup template failed: resp=%+v err=%v", blankSetup, err)
	}
	if blankSetup.Adapter.ConfigSchema[0].Group == "" || len(blankSetup.Adapter.TradeWays[0].SupportedCurrencies) == 0 {
		t.Fatalf("expected grouped ConfigSchema and TradeWays currencies, got %+v", blankSetup.Adapter)
	}

	// e2. 仅开通代收 APPLE_PAY：只需填写 payin 组凭据，无需填写 payout 组，同时一行配置单笔限额与默认费率
	savePayinOnly, err := cli.SaveChannelAccountSetup(ctx, &pb.SaveChannelAccountSetupReq{
		AccountCode: acctPP, ChannelCode: chPP, AccountName: "PayPlus US Merchant 01", Mid: "PP_MID_01",
		ConfigJson: `{"app_id":"109001","api_key":"pp_pi_secret","client_id":"pp_cli_1","public_key":"MIIBIjANBgkqhkiG9w0BAQEFAAOCAQ8A"}`,
		DailyLimit: "50000.00", MonthlyLimit: "500000.00", LimitCurrency: "USD", Status: 1, OperatorId: 1001,
		Products: []*pb.AccountSetupProductItem{
			{
				BizType: 1, MethodCode: "APPLE_PAY", CountryCode: "US", Currency: "USD",
				MinAmount: "1.00", MaxAmount: "2000.00", SettleDays: 2, SupportRefund: true, Status: 1,
				CostCalcMode: 3, CostRate: "0.028", CostFixedFee: "0.30",
			},
		},
	})
	if err != nil || len(savePayinOnly.Products) != 1 || savePayinOnly.Products[0].CostRuleCode == "" {
		t.Fatalf("SaveChannelAccountSetup payin-only failed: resp=%+v err=%v", savePayinOnly, err)
	}
	appleProdCode := savePayinOnly.Products[0].ProductCode

	// e3. 追加勾选代付 PAYPAL 但未填 payout 组密钥 -> 必须被动态分组校验拦截
	if _, err := cli.SaveChannelAccountSetup(ctx, &pb.SaveChannelAccountSetupReq{
		AccountCode: acctPP, ChannelCode: chPP, AccountName: "PayPlus US Merchant 01", Status: 1, OperatorId: 1001,
		Products: []*pb.AccountSetupProductItem{
			{ProductCode: appleProdCode, BizType: 1, MethodCode: "APPLE_PAY", CountryCode: "US", Currency: "USD", MinAmount: "1.00", MaxAmount: "2000.00", Status: 1},
			{BizType: 2, MethodCode: "PAYPAL", CountryCode: "US", Currency: "USD", MinAmount: "5.00", MaxAmount: "1000.00", Status: 1},
		},
	}); err == nil {
		t.Fatal("expected SaveChannelAccountSetup to reject payout product when payout credentials are missing")
	}

	// e4. 补填 payout 组密钥（留空 payin 密钥不重填）-> 自动保留历史 payin 密钥并成功开通代付产品与成本
	saveBoth, err := cli.SaveChannelAccountSetup(ctx, &pb.SaveChannelAccountSetupReq{
		AccountCode: acctPP, ChannelCode: chPP, AccountName: "PayPlus US Merchant 01", Status: 1, OperatorId: 1001,
		ConfigJson: `{"payout_base_url":"https://sandbox-api.payplus.net","payout_app_id":"200087","payout_api_key":"pp_po_secret"}`,
		Products: []*pb.AccountSetupProductItem{
			{ProductCode: appleProdCode, BizType: 1, MethodCode: "APPLE_PAY", CountryCode: "US", Currency: "USD", MinAmount: "1.00", MaxAmount: "2000.00", Status: 1, CostCalcMode: 3, CostRate: "0.028", CostFixedFee: "0.30"},
			{BizType: 2, MethodCode: "PAYPAL", CountryCode: "US", Currency: "USD", MinAmount: "5.00", MaxAmount: "1000.00", Status: 1, CostCalcMode: 2, CostFixedFee: "1.00"},
		},
	})
	if err != nil || len(saveBoth.Products) != 2 || len(saveBoth.ConfiguredSecretKeys) != 3 {
		t.Fatalf("SaveChannelAccountSetup both failed: resp=%+v err=%v", saveBoth, err)
	}

	// e5. 回显配置视图并验证取消勾选时软停用（disable_unlisted_products=true）
	loadedSetup, err := cli.GetChannelAccountSetup(ctx, &pb.GetChannelAccountSetupReq{AccountCode: acctPP})
	if err != nil || len(loadedSetup.Products) != 2 || len(loadedSetup.ConfiguredSecretKeys) != 3 {
		t.Fatalf("GetChannelAccountSetup loaded mismatch: resp=%+v err=%v", loadedSetup, err)
	}
	saveUncheck, err := cli.SaveChannelAccountSetup(ctx, &pb.SaveChannelAccountSetupReq{
		AccountCode: acctPP, ChannelCode: chPP, AccountName: "PayPlus US Merchant 01", Status: 1,
		DisableUnlistedProducts: true, OperatorId: 1001,
		Products: []*pb.AccountSetupProductItem{
			{ProductCode: appleProdCode, BizType: 1, MethodCode: "APPLE_PAY", CountryCode: "US", Currency: "USD", MinAmount: "1.00", MaxAmount: "2000.00", Status: 1},
		},
	})
	if err != nil || saveUncheck.DisabledProductCount != 1 {
		t.Fatalf("expected 1 unlisted payout product soft-disabled, got resp=%+v err=%v", saveUncheck, err)
	}

	// (f) 代理池 ID 关联绑定 + 余额水位轮循自动切量 + channel_job -once 定时余额巡检与 Outbox Relay 验证
	prxBindName := "IT_PROXY_BIND_" + runTag
	prxBindResp, err := cli.UpsertChannelProxy(ctx, &pb.UpsertChannelProxyReq{
		ProxyName: prxBindName, ProxyType: "http", Endpoint: "127.0.0.1:8888",
		AuthPlain: "u1:p1", EgressIp: "203.0.113.88", Status: 1, OperatorId: 1001,
	})
	if err != nil || prxBindResp.Proxy == nil || prxBindResp.Proxy.Id == 0 {
		t.Fatalf("UpsertChannelProxy for bind failed: resp=%+v err=%v", prxBindResp, err)
	}
	defer func() {
		_, _ = cli.DeleteChannelProxy(ctx, &pb.DeleteChannelProxyReq{ProxyName: prxBindName, OperatorId: 1001})
	}()

	// 给 acctGlobal 配置一个 BRL 代付产品，并让高水位 acctLatam（沙盒可用余额 1,000,000）通过 linked_payout_account_id 关联到 acctGlobal
	prodPayoutGlobal := "IT_PROD_PO_GLB_" + runTag
	if _, err := cli.UpsertChannelProduct(ctx, &pb.UpsertChannelProductReq{
		ProductCode: prodPayoutGlobal, ProductName: "Global PIX 代付", AccountCode: acctGlobal,
		BizType: 2, MethodCode: "PIX", CountryCode: "BR", Currency: "BRL",
		MinAmount: "10.00", MaxAmount: "5000.00", Priority: 200, Status: 1, OperatorId: 1001,
	}); err != nil {
		t.Fatalf("UpsertChannelProduct global payout failed: %v", err)
	}
	accsResp, err := cli.ListChannelAccounts(ctx, &pb.ListChannelAccountsReq{ChannelCode: chGlobal})
	if err != nil || len(accsResp.Items) == 0 {
		t.Fatalf("ListChannelAccounts global failed: resp=%+v err=%v", accsResp, err)
	}
	globalAccID := accsResp.Items[0].Id

	// 为 acctLatam 绑定 proxy_pool_id、polling_max=500000（沙盒余额 1,000,000 >= 500,000 触发高水位暂停代收）及 linked_payout_account_id=globalAccID
	updAccResp, err := cli.UpsertChannelAccount(ctx, &pb.UpsertChannelAccountReq{
		AccountCode: acctLatam, ChannelCode: chLatam, AccountName: "IT LATAM MID", Mid: "MID_LATAM",
		Weight: 100, Status: 1, OperatorId: 1001,
		ProxyPoolId: prxBindResp.Proxy.Id, PollingMax: "500000.00", LinkedPayoutAccountId: globalAccID,
	})
	if err != nil || updAccResp.Account == nil || updAccResp.Account.ProxyPoolId != prxBindResp.Proxy.Id || updAccResp.Account.LinkedPayoutAccountId != globalAccID {
		t.Fatalf("UpsertChannelAccount polling+proxy_pool_id failed: resp=%+v err=%v", updAccResp, err)
	}

	// f1. 代收路由应因 acctLatam 余额 >= polling_max 自动跳过 acctLatam，切至 acctGlobal
	rPollPayin, err := cli.SelectRoute(ctx, &pb.SelectRouteReq{
		TraceId: "tr-poll-pi", BizType: 1, MerchantId: 990001,
		MethodCode: "PIX", CountryCode: "BR", Currency: "BRL", Amount: "100.00",
	})
	if err != nil || len(rPollPayin.Candidates) == 0 {
		t.Fatalf("SelectRoute polling payin failed: resp=%+v err=%v", rPollPayin, err)
	}
	for _, c := range rPollPayin.Candidates {
		if c.AccountCode == acctLatam {
			t.Fatalf("expected high-water-level %s to be skipped for payin, got %+v", acctLatam, rPollPayin.Candidates)
		}
	}

	// f2. 代付路由中，被高水位 acctLatam 关联消水的 acctGlobal（虽优先级较低）应标记 DrainPriority=true
	rPollPayout, err := cli.SelectRoute(ctx, &pb.SelectRouteReq{
		TraceId: "tr-poll-po", BizType: 2, MerchantId: 990001,
		MethodCode: "PIX", CountryCode: "BR", Currency: "BRL", Amount: "100.00",
	})
	if err != nil || len(rPollPayout.Candidates) == 0 {
		t.Fatalf("SelectRoute polling payout failed: resp=%+v err=%v", rPollPayout, err)
	}
	foundGlobalDrain := false
	for _, c := range rPollPayout.Candidates {
		if c.AccountCode == acctGlobal && c.DrainPriority {
			foundGlobalDrain = true
		}
	}
	if !foundGlobalDrain {
		t.Fatalf("expected linked payout account %s to have DrainPriority=true, got %+v", acctGlobal, rPollPayout.Candidates)
	}

	// f3. 执行真实 bin/channel_job -once：刷新全部启用账号余额快照并把 t_outbox_event 投递至 Redis Stream（status 1 -> 2）
	jobBin := filepath.Join(repoRoot, "bin", "channel_job")
	if _, statErr := os.Stat(jobBin); statErr == nil {
		jobCfgFile := filepath.Join(t.TempDir(), "channel_job_test.yaml")
		jobYAML := fmt.Sprintf(`Name: channel.job.test
DB:
  DataSource: %q
Cache:
  - Host: %s
    Type: node
CredentialCrypto:
  CurrentVersion: v1
  Keys:
    v1: %s
OutboxRelay:
  Enabled: true
  BatchSize: 50
  PollIntervalSeconds: 1
  MaxRetries: 3
  PublishTimeoutSeconds: 5
  SinkMode: redis_stream
  StreamPrefix: "it_outbox:"
BalanceSync:
  Enabled: true
  IntervalSeconds: 60
  PerCallTimeoutSec: 5
  Concurrency: 2
`, dsn, redisHost, testKeyHex)
		if wErr := os.WriteFile(jobCfgFile, []byte(jobYAML), 0o600); wErr != nil {
			t.Fatalf("write job test config: %v", wErr)
		}
		jobCmd := exec.CommandContext(ctx, jobBin, "-f", jobCfgFile, "-once")
		jobCmd.Dir = repoRoot
		if out, runErr := jobCmd.CombinedOutput(); runErr != nil {
			t.Fatalf("channel_job -once failed: %v\noutput:\n%s", runErr, string(out))
		}
		var sentCnt int
		if err := db.QueryRow("SELECT COUNT(1) FROM t_outbox_event WHERE topic = 'trade.channel.balance_low' AND event_key = ? AND status = 2", acctLatam).Scan(&sentCnt); err != nil || sentCnt == 0 {
			t.Fatalf("expected channel_job outbox relay to mark trade.channel.balance_low as SENT (status=2) for %s, count=%d err=%v", acctLatam, sentCnt, err)
		}
	}
}
