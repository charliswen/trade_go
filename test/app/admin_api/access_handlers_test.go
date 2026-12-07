package adminapi_test

import (
	"context"
	"encoding/json"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/zeromicro/go-zero/rest/router"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/charliswen/trade_go/app/admin_api/handler"
	"github.com/charliswen/trade_go/app/admin_api/perm"
	"github.com/charliswen/trade_go/app/admin_api/svc"
	"github.com/charliswen/trade_go/app/payin/rpc/payin"
	payinpb "github.com/charliswen/trade_go/app/payin/rpc/pb"
	"github.com/charliswen/trade_go/app/payout/rpc/payout"
	payoutpb "github.com/charliswen/trade_go/app/payout/rpc/pb"
	"github.com/charliswen/trade_go/pkg/errx"
	"github.com/charliswen/trade_go/pkg/health"
)

// stubPayinRPC 为 admin_api 接入安全与收费单测提供 payin-rpc 内存桩实现。
type stubPayinRPC struct {
	payin.Payin
	err error

	lastListKeysReq    *payinpb.ListPayinMerchantKeysReq
	lastCreateKeyReq   *payinpb.CreatePayinMerchantKeyReq
	lastKeyStatusReq   *payinpb.UpdatePayinMerchantKeyStatusReq
	lastListIPsReq     *payinpb.ListPayinMerchantIPsReq
	lastUpsertIPReq    *payinpb.UpsertPayinMerchantIPReq
	lastDeleteIPReq    *payinpb.DeletePayinMerchantIPReq
	lastListWebhookReq *payinpb.ListPayinMerchantWebhooksReq
	lastUpsertWHReq    *payinpb.UpsertPayinMerchantWebhookReq
	lastListProdReq    *payinpb.ListPayinMerchantProductsReq
	lastUpsertProdReq  *payinpb.UpsertPayinMerchantProductReq
	lastListFeeReq     *payinpb.ListPayinFeeRulesReq
	lastUpsertFeeReq   *payinpb.UpsertPayinFeeRuleReq
}

func (s *stubPayinRPC) ListPayinMerchantKeys(_ context.Context, in *payinpb.ListPayinMerchantKeysReq, _ ...grpc.CallOption) (*payinpb.ListPayinMerchantKeysResp, error) {
	s.lastListKeysReq = in
	if s.err != nil {
		return nil, s.err
	}
	return &payinpb.ListPayinMerchantKeysResp{Items: []*payinpb.PayinMerchantKeyInfo{{Id: 1, KeyNo: "PIK001"}}}, nil
}

func (s *stubPayinRPC) CreatePayinMerchantKey(_ context.Context, in *payinpb.CreatePayinMerchantKeyReq, _ ...grpc.CallOption) (*payinpb.CreatePayinMerchantKeyResp, error) {
	s.lastCreateKeyReq = in
	if s.err != nil {
		return nil, s.err
	}
	return &payinpb.CreatePayinMerchantKeyResp{
		Key:        &payinpb.PayinMerchantKeyInfo{Id: 10, KeyNo: "PIKNEW", SignAlg: in.SignAlg},
		HmacSecret: "one_time_secret",
	}, nil
}

func (s *stubPayinRPC) UpdatePayinMerchantKeyStatus(_ context.Context, in *payinpb.UpdatePayinMerchantKeyStatusReq, _ ...grpc.CallOption) (*payinpb.UpdatePayinMerchantKeyStatusResp, error) {
	s.lastKeyStatusReq = in
	if s.err != nil {
		return nil, s.err
	}
	return &payinpb.UpdatePayinMerchantKeyStatusResp{Key: &payinpb.PayinMerchantKeyInfo{Id: in.Id, Status: in.TargetStatus}}, nil
}

func (s *stubPayinRPC) ListPayinMerchantIPs(_ context.Context, in *payinpb.ListPayinMerchantIPsReq, _ ...grpc.CallOption) (*payinpb.ListPayinMerchantIPsResp, error) {
	s.lastListIPsReq = in
	if s.err != nil {
		return nil, s.err
	}
	return &payinpb.ListPayinMerchantIPsResp{Items: []*payinpb.PayinMerchantIPInfo{{Id: 2, IpAddr: "10.0.0.1"}}}, nil
}

func (s *stubPayinRPC) UpsertPayinMerchantIP(_ context.Context, in *payinpb.UpsertPayinMerchantIPReq, _ ...grpc.CallOption) (*payinpb.UpsertPayinMerchantIPResp, error) {
	s.lastUpsertIPReq = in
	if s.err != nil {
		return nil, s.err
	}
	return &payinpb.UpsertPayinMerchantIPResp{Item: &payinpb.PayinMerchantIPInfo{Id: 2, IpAddr: in.IpAddr}}, nil
}

func (s *stubPayinRPC) DeletePayinMerchantIP(_ context.Context, in *payinpb.DeletePayinMerchantIPReq, _ ...grpc.CallOption) (*payinpb.DeletePayinMerchantIPResp, error) {
	s.lastDeleteIPReq = in
	if s.err != nil {
		return nil, s.err
	}
	return &payinpb.DeletePayinMerchantIPResp{Deleted: true}, nil
}

func (s *stubPayinRPC) ListPayinMerchantWebhooks(_ context.Context, in *payinpb.ListPayinMerchantWebhooksReq, _ ...grpc.CallOption) (*payinpb.ListPayinMerchantWebhooksResp, error) {
	s.lastListWebhookReq = in
	if s.err != nil {
		return nil, s.err
	}
	return &payinpb.ListPayinMerchantWebhooksResp{}, nil
}

func (s *stubPayinRPC) UpsertPayinMerchantWebhook(_ context.Context, in *payinpb.UpsertPayinMerchantWebhookReq, _ ...grpc.CallOption) (*payinpb.UpsertPayinMerchantWebhookResp, error) {
	s.lastUpsertWHReq = in
	if s.err != nil {
		return nil, s.err
	}
	return &payinpb.UpsertPayinMerchantWebhookResp{Item: &payinpb.PayinMerchantWebhookInfo{Id: 3, NotifyUrl: in.NotifyUrl}}, nil
}

func (s *stubPayinRPC) ListPayinMerchantProducts(_ context.Context, in *payinpb.ListPayinMerchantProductsReq, _ ...grpc.CallOption) (*payinpb.ListPayinMerchantProductsResp, error) {
	s.lastListProdReq = in
	if s.err != nil {
		return nil, s.err
	}
	return &payinpb.ListPayinMerchantProductsResp{}, nil
}

func (s *stubPayinRPC) UpsertPayinMerchantProduct(_ context.Context, in *payinpb.UpsertPayinMerchantProductReq, _ ...grpc.CallOption) (*payinpb.UpsertPayinMerchantProductResp, error) {
	s.lastUpsertProdReq = in
	if s.err != nil {
		return nil, s.err
	}
	return &payinpb.UpsertPayinMerchantProductResp{Item: &payinpb.PayinMerchantProductInfo{Id: 4, MethodCode: in.MethodCode}}, nil
}

func (s *stubPayinRPC) ListPayinFeeRules(_ context.Context, in *payinpb.ListPayinFeeRulesReq, _ ...grpc.CallOption) (*payinpb.ListPayinFeeRulesResp, error) {
	s.lastListFeeReq = in
	if s.err != nil {
		return nil, s.err
	}
	return &payinpb.ListPayinFeeRulesResp{}, nil
}

func (s *stubPayinRPC) UpsertPayinFeeRule(_ context.Context, in *payinpb.UpsertPayinFeeRuleReq, _ ...grpc.CallOption) (*payinpb.UpsertPayinFeeRuleResp, error) {
	s.lastUpsertFeeReq = in
	if s.err != nil {
		return nil, s.err
	}
	return &payinpb.UpsertPayinFeeRuleResp{Item: &payinpb.PayinFeeRuleInfo{Id: 5, RuleCode: "PIFR001"}}, nil
}

// stubPayoutRPC 为 admin_api 接入安全与定价单测提供 payout-rpc 内存桩实现。
type stubPayoutRPC struct {
	payout.Payout
	err error

	lastListKeysReq    *payoutpb.ListPayoutMerchantKeysReq
	lastCreateKeyReq   *payoutpb.CreatePayoutMerchantKeyReq
	lastKeyStatusReq   *payoutpb.UpdatePayoutMerchantKeyStatusReq
	lastListIPsReq     *payoutpb.ListPayoutMerchantIPsReq
	lastUpsertIPReq    *payoutpb.UpsertPayoutMerchantIPReq
	lastDeleteIPReq    *payoutpb.DeletePayoutMerchantIPReq
	lastListWebhookReq *payoutpb.ListPayoutMerchantWebhooksReq
	lastUpsertWHReq    *payoutpb.UpsertPayoutMerchantWebhookReq
	lastListProdReq    *payoutpb.ListPayoutMerchantProductsReq
	lastUpsertProdReq  *payoutpb.UpsertPayoutMerchantProductReq
	lastListFeeReq     *payoutpb.ListPayoutFeeRulesReq
	lastUpsertFeeReq   *payoutpb.UpsertPayoutFeeRuleReq
	lastListPolicyReq  *payoutpb.ListPayoutMerchantPoliciesReq
	lastUpsertPolReq   *payoutpb.UpsertPayoutMerchantPolicyReq
}

func (s *stubPayoutRPC) ListPayoutMerchantKeys(_ context.Context, in *payoutpb.ListPayoutMerchantKeysReq, _ ...grpc.CallOption) (*payoutpb.ListPayoutMerchantKeysResp, error) {
	s.lastListKeysReq = in
	if s.err != nil {
		return nil, s.err
	}
	return &payoutpb.ListPayoutMerchantKeysResp{}, nil
}

func (s *stubPayoutRPC) CreatePayoutMerchantKey(_ context.Context, in *payoutpb.CreatePayoutMerchantKeyReq, _ ...grpc.CallOption) (*payoutpb.CreatePayoutMerchantKeyResp, error) {
	s.lastCreateKeyReq = in
	if s.err != nil {
		return nil, s.err
	}
	return &payoutpb.CreatePayoutMerchantKeyResp{Key: &payoutpb.PayoutMerchantKeyInfo{Id: 20, KeyNo: "POKNEW"}}, nil
}

func (s *stubPayoutRPC) UpdatePayoutMerchantKeyStatus(_ context.Context, in *payoutpb.UpdatePayoutMerchantKeyStatusReq, _ ...grpc.CallOption) (*payoutpb.UpdatePayoutMerchantKeyStatusResp, error) {
	s.lastKeyStatusReq = in
	if s.err != nil {
		return nil, s.err
	}
	return &payoutpb.UpdatePayoutMerchantKeyStatusResp{Key: &payoutpb.PayoutMerchantKeyInfo{Id: in.Id, Status: in.TargetStatus}}, nil
}

func (s *stubPayoutRPC) ListPayoutMerchantIPs(_ context.Context, in *payoutpb.ListPayoutMerchantIPsReq, _ ...grpc.CallOption) (*payoutpb.ListPayoutMerchantIPsResp, error) {
	s.lastListIPsReq = in
	if s.err != nil {
		return nil, s.err
	}
	return &payoutpb.ListPayoutMerchantIPsResp{}, nil
}

func (s *stubPayoutRPC) UpsertPayoutMerchantIP(_ context.Context, in *payoutpb.UpsertPayoutMerchantIPReq, _ ...grpc.CallOption) (*payoutpb.UpsertPayoutMerchantIPResp, error) {
	s.lastUpsertIPReq = in
	if s.err != nil {
		return nil, s.err
	}
	return &payoutpb.UpsertPayoutMerchantIPResp{Item: &payoutpb.PayoutMerchantIPInfo{Id: 21, IpAddr: in.IpAddr}}, nil
}

func (s *stubPayoutRPC) DeletePayoutMerchantIP(_ context.Context, in *payoutpb.DeletePayoutMerchantIPReq, _ ...grpc.CallOption) (*payoutpb.DeletePayoutMerchantIPResp, error) {
	s.lastDeleteIPReq = in
	if s.err != nil {
		return nil, s.err
	}
	return &payoutpb.DeletePayoutMerchantIPResp{Deleted: true}, nil
}

func (s *stubPayoutRPC) ListPayoutMerchantWebhooks(_ context.Context, in *payoutpb.ListPayoutMerchantWebhooksReq, _ ...grpc.CallOption) (*payoutpb.ListPayoutMerchantWebhooksResp, error) {
	s.lastListWebhookReq = in
	if s.err != nil {
		return nil, s.err
	}
	return &payoutpb.ListPayoutMerchantWebhooksResp{}, nil
}

func (s *stubPayoutRPC) UpsertPayoutMerchantWebhook(_ context.Context, in *payoutpb.UpsertPayoutMerchantWebhookReq, _ ...grpc.CallOption) (*payoutpb.UpsertPayoutMerchantWebhookResp, error) {
	s.lastUpsertWHReq = in
	if s.err != nil {
		return nil, s.err
	}
	return &payoutpb.UpsertPayoutMerchantWebhookResp{Item: &payoutpb.PayoutMerchantWebhookInfo{Id: 22, NotifyUrl: in.NotifyUrl}}, nil
}

func (s *stubPayoutRPC) ListPayoutMerchantProducts(_ context.Context, in *payoutpb.ListPayoutMerchantProductsReq, _ ...grpc.CallOption) (*payoutpb.ListPayoutMerchantProductsResp, error) {
	s.lastListProdReq = in
	if s.err != nil {
		return nil, s.err
	}
	return &payoutpb.ListPayoutMerchantProductsResp{}, nil
}

func (s *stubPayoutRPC) UpsertPayoutMerchantProduct(_ context.Context, in *payoutpb.UpsertPayoutMerchantProductReq, _ ...grpc.CallOption) (*payoutpb.UpsertPayoutMerchantProductResp, error) {
	s.lastUpsertProdReq = in
	if s.err != nil {
		return nil, s.err
	}
	return &payoutpb.UpsertPayoutMerchantProductResp{Item: &payoutpb.PayoutMerchantProductInfo{Id: 23, MethodCode: in.MethodCode}}, nil
}

func (s *stubPayoutRPC) ListPayoutFeeRules(_ context.Context, in *payoutpb.ListPayoutFeeRulesReq, _ ...grpc.CallOption) (*payoutpb.ListPayoutFeeRulesResp, error) {
	s.lastListFeeReq = in
	if s.err != nil {
		return nil, s.err
	}
	return &payoutpb.ListPayoutFeeRulesResp{}, nil
}

func (s *stubPayoutRPC) UpsertPayoutFeeRule(_ context.Context, in *payoutpb.UpsertPayoutFeeRuleReq, _ ...grpc.CallOption) (*payoutpb.UpsertPayoutFeeRuleResp, error) {
	s.lastUpsertFeeReq = in
	if s.err != nil {
		return nil, s.err
	}
	return &payoutpb.UpsertPayoutFeeRuleResp{Item: &payoutpb.PayoutFeeRuleInfo{Id: 24, RuleCode: "POFR001"}}, nil
}

func (s *stubPayoutRPC) ListPayoutMerchantPolicies(_ context.Context, in *payoutpb.ListPayoutMerchantPoliciesReq, _ ...grpc.CallOption) (*payoutpb.ListPayoutMerchantPoliciesResp, error) {
	s.lastListPolicyReq = in
	if s.err != nil {
		return nil, s.err
	}
	return &payoutpb.ListPayoutMerchantPoliciesResp{}, nil
}

func (s *stubPayoutRPC) UpsertPayoutMerchantPolicy(_ context.Context, in *payoutpb.UpsertPayoutMerchantPolicyReq, _ ...grpc.CallOption) (*payoutpb.UpsertPayoutMerchantPolicyResp, error) {
	s.lastUpsertPolReq = in
	if s.err != nil {
		return nil, s.err
	}
	return &payoutpb.UpsertPayoutMerchantPolicyResp{Item: &payoutpb.PayoutMerchantPolicyInfo{Id: 25, DeductMode: in.DeductMode}}, nil
}

func buildAccessTestRouter(t *testing.T, pi *stubPayinRPC, po *stubPayoutRPC) http.Handler {
	t.Helper()
	svcCtx := &svc.ServiceContext{
		HealthProbe: health.NewProbe("trade-admin-api-test", time.Second),
		PayinRpc:    pi,
		PayoutRpc:   po,
	}
	rt := router.NewRouter()
	for _, sp := range handler.BuildRouteSpecs(svcCtx) {
		if err := rt.Handle(sp.Method, sp.Path, sp.Handler); err != nil {
			t.Fatalf("register route %s %s failed: %v", sp.Method, sp.Path, err)
		}
	}
	return rt
}

// TestAccessRoutesRegistrationAndPermissions 验证 26 条 /v1/access/* 路由注册完整、无重复冲突，
// 且代收与代付写操作权限（acquiring.access.payin_manage / acquiring.access.payout_manage）严格物理隔离。
func TestAccessRoutesRegistrationAndPermissions(t *testing.T) {
	specs := handler.BuildRouteSpecs(&svc.ServiceContext{
		HealthProbe: health.NewProbe("test", time.Second),
	})
	if err := handler.ValidateRouteSpecs(specs); err != nil {
		t.Fatalf("ValidateRouteSpecs failed: %v", err)
	}

	accessCount := 0
	for _, sp := range specs {
		if !strings.HasPrefix(sp.Path, "/v1/access/") {
			continue
		}
		accessCount++
		if sp.Method == http.MethodGet {
			if !reflect.DeepEqual(sp.Perms, []string{perm.AccessView}) {
				t.Fatalf("route %s %s perms=%v, want [%s]", sp.Method, sp.Path, sp.Perms, perm.AccessView)
			}
			continue
		}
		if strings.HasPrefix(sp.Path, "/v1/access/payin/") && !reflect.DeepEqual(sp.Perms, []string{perm.AccessPayinManage}) {
			t.Fatalf("payin write route %s %s perms=%v, want [%s]", sp.Method, sp.Path, sp.Perms, perm.AccessPayinManage)
		}
		if strings.HasPrefix(sp.Path, "/v1/access/payout/") && !reflect.DeepEqual(sp.Perms, []string{perm.AccessPayoutManage}) {
			t.Fatalf("payout write route %s %s perms=%v, want [%s]", sp.Method, sp.Path, sp.Perms, perm.AccessPayoutManage)
		}
	}
	if accessCount != 26 {
		t.Fatalf("expected 26 /v1/access/* routes, got %d", accessCount)
	}
}

// TestPayinAccessHandlersForwarding 验证代收接入安全与定价 BFF 接口参数映射、路径参数提取与 OperatorId 自动注入。
func TestPayinAccessHandlersForwarding(t *testing.T) {
	pi := &stubPayinRPC{}
	po := &stubPayoutRPC{}
	rt := buildAccessTestRouter(t, pi, po)

	// 1. 创建代收密钥
	if rec := performMerchantReq(rt, http.MethodPost, "/v1/access/payin/keys",
		`{"merchant_id":101,"app_id":2,"env":2,"key_name":"prod-hmac","sign_alg":"HMAC-SHA256"}`); rec.Code != http.StatusOK {
		t.Fatalf("POST payin keys status = %d body=%s", rec.Code, rec.Body.String())
	}
	if pi.lastCreateKeyReq == nil || pi.lastCreateKeyReq.MerchantId != 101 || pi.lastCreateKeyReq.SignAlg != "HMAC-SHA256" || pi.lastCreateKeyReq.OperatorId != 888 {
		t.Fatalf("unexpected CreatePayinMerchantKeyReq: %+v", pi.lastCreateKeyReq)
	}

	// 2. 变更密钥状态（路径 :id 提取）
	if rec := performMerchantReq(rt, http.MethodPost, "/v1/access/payin/keys/10/status", `{"target_status":2}`); rec.Code != http.StatusOK {
		t.Fatalf("POST payin key status = %d body=%s", rec.Code, rec.Body.String())
	}
	if pi.lastKeyStatusReq == nil || pi.lastKeyStatusReq.Id != 10 || pi.lastKeyStatusReq.TargetStatus != 2 || pi.lastKeyStatusReq.OperatorId != 888 {
		t.Fatalf("unexpected UpdatePayinMerchantKeyStatusReq: %+v", pi.lastKeyStatusReq)
	}

	// 3. 删除 IP 白名单
	if rec := performMerchantReq(rt, http.MethodDelete, "/v1/access/payin/ips/33", ""); rec.Code != http.StatusOK {
		t.Fatalf("DELETE payin ip = %d body=%s", rec.Code, rec.Body.String())
	}
	if pi.lastDeleteIPReq == nil || pi.lastDeleteIPReq.Id != 33 || pi.lastDeleteIPReq.OperatorId != 888 {
		t.Fatalf("unexpected DeletePayinMerchantIPReq: %+v", pi.lastDeleteIPReq)
	}

	// 4. 保存 Webhook、产品限额与收费规则
	if rec := performMerchantReq(rt, http.MethodPost, "/v1/access/payin/webhooks",
		`{"merchant_id":101,"app_id":0,"notify_url":"https://m.example/cb","return_url":"https://m.example/ret","status":1}`); rec.Code != http.StatusOK {
		t.Fatalf("POST payin webhook = %d body=%s", rec.Code, rec.Body.String())
	}
	if pi.lastUpsertWHReq == nil || pi.lastUpsertWHReq.ReturnUrl != "https://m.example/ret" || pi.lastUpsertWHReq.OperatorId != 888 {
		t.Fatalf("unexpected UpsertPayinMerchantWebhookReq: %+v", pi.lastUpsertWHReq)
	}

	if rec := performMerchantReq(rt, http.MethodPost, "/v1/access/payin/products",
		`{"merchant_id":101,"method_code":"PIX","currency":"BRL","min_amount":"10.00","max_amount":"5000.00","daily_limit":"50000.00","pay_info_enabled":true}`); rec.Code != http.StatusOK {
		t.Fatalf("POST payin product = %d body=%s", rec.Code, rec.Body.String())
	}
	if pi.lastUpsertProdReq == nil || !pi.lastUpsertProdReq.PayInfoEnabled || pi.lastUpsertProdReq.Currency != "BRL" {
		t.Fatalf("unexpected UpsertPayinMerchantProductReq: %+v", pi.lastUpsertProdReq)
	}

	if rec := performMerchantReq(rt, http.MethodPost, "/v1/access/payin/fee-rules",
		`{"target_type":4,"target_value":"101","fee_scene":5,"calc_mode":2,"fixed_fee":"25.00","priority":10}`); rec.Code != http.StatusOK {
		t.Fatalf("POST payin fee-rule = %d body=%s", rec.Code, rec.Body.String())
	}
	if pi.lastUpsertFeeReq == nil || pi.lastUpsertFeeReq.FeeScene != 5 || pi.lastUpsertFeeReq.FixedFee != "25.00" || pi.lastUpsertFeeReq.OperatorId != 888 {
		t.Fatalf("unexpected UpsertPayinFeeRuleReq: %+v", pi.lastUpsertFeeReq)
	}
}

// TestPayoutAccessHandlersForwarding 验证代付密钥、阶梯费率与代付风控策略（含突发挂起解除与催办字段）转发逻辑。
func TestPayoutAccessHandlersForwarding(t *testing.T) {
	pi := &stubPayinRPC{}
	po := &stubPayoutRPC{}
	rt := buildAccessTestRouter(t, pi, po)

	if rec := performMerchantReq(rt, http.MethodGet, "/v1/access/payout/fee-rules?target_type=1&fee_scene=1&status=1", ""); rec.Code != http.StatusOK {
		t.Fatalf("GET payout fee-rules = %d body=%s", rec.Code, rec.Body.String())
	}
	if po.lastListFeeReq == nil || po.lastListFeeReq.TargetType != 1 || po.lastListFeeReq.FeeScene != 1 || po.lastListFeeReq.Status != 1 {
		t.Fatalf("unexpected ListPayoutFeeRulesReq: %+v", po.lastListFeeReq)
	}

	if rec := performMerchantReq(rt, http.MethodPost, "/v1/access/payout/fee-rules",
		`{"target_type":1,"fee_scene":1,"tier_type":1,"tier_min_amount":"100","tier_max_amount":"10000","calc_mode":3,"rate":"0.015","fixed_fee":"2.00"}`); rec.Code != http.StatusOK {
		t.Fatalf("POST payout fee-rules = %d body=%s", rec.Code, rec.Body.String())
	}
	if po.lastUpsertFeeReq == nil || po.lastUpsertFeeReq.TierType != 1 || po.lastUpsertFeeReq.TierMaxAmount != "10000" {
		t.Fatalf("unexpected UpsertPayoutFeeRuleReq: %+v", po.lastUpsertFeeReq)
	}

	if rec := performMerchantReq(rt, http.MethodPost, "/v1/access/payout/policies",
		`{"merchant_id":101,"currency":"BRL","deduct_mode":2,"balance_ratio_limit":"0.8","dup_check_interval_sec":60,"confirm_amount_threshold":"50000","burst_window_sec":5,"burst_count_threshold":10,"release_burst_hold":true,"confirm_approvers":"alice,bob","confirm_remind_1_min":10,"confirm_remind_2_min":20,"confirm_timeout_min":30,"unclaimed_enabled":true}`); rec.Code != http.StatusOK {
		t.Fatalf("POST payout policies = %d body=%s", rec.Code, rec.Body.String())
	}
	if po.lastUpsertPolReq == nil ||
		po.lastUpsertPolReq.DeductMode != 2 ||
		!po.lastUpsertPolReq.ReleaseBurstHold ||
		po.lastUpsertPolReq.ConfirmRemind_1Min != 10 ||
		po.lastUpsertPolReq.ConfirmRemind_2Min != 20 ||
		po.lastUpsertPolReq.ConfirmTimeoutMin != 30 ||
		po.lastUpsertPolReq.OperatorId != 888 {
		t.Fatalf("unexpected UpsertPayoutMerchantPolicyReq: %+v", po.lastUpsertPolReq)
	}
}

// TestAccessHandlersErrorMappingAndValidation 验证非法路径参数拦截及 gRPC 错误码到 HTTP 状态码映射。
func TestAccessHandlersErrorMappingAndValidation(t *testing.T) {
	pi := &stubPayinRPC{}
	po := &stubPayoutRPC{}
	rt := buildAccessTestRouter(t, pi, po)

	for _, tc := range []struct {
		method, path, body string
	}{
		{http.MethodPost, "/v1/access/payin/keys/0/status", `{"target_status":2}`},
		{http.MethodDelete, "/v1/access/payout/ips/abc", ""},
		{http.MethodPost, "/v1/access/payin/products", `{bad`},
	} {
		rec := performMerchantReq(rt, tc.method, tc.path, tc.body)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("%s %s status=%d want 400", tc.method, tc.path, rec.Code)
		}
	}

	cases := []struct {
		grpcCode codes.Code
		wantHTTP int
		wantCode string
	}{
		{codes.InvalidArgument, http.StatusBadRequest, errx.CodeBadRequest},
		{codes.FailedPrecondition, http.StatusBadRequest, errx.CodeBadRequest},
		{codes.NotFound, http.StatusNotFound, errx.CodeNotFound},
		{codes.AlreadyExists, http.StatusConflict, errx.CodeConflict},
	}
	for _, tc := range cases {
		po.err = status.Error(tc.grpcCode, "error detail")
		rec := performMerchantReq(rt, http.MethodGet, "/v1/access/payout/policies?merchant_id=1", "")
		if rec.Code != tc.wantHTTP {
			t.Fatalf("grpc %v -> http %d, want %d", tc.grpcCode, rec.Code, tc.wantHTTP)
		}
		var errBody errx.ResponseBody
		if err := json.Unmarshal(rec.Body.Bytes(), &errBody); err != nil {
			t.Fatalf("unmarshal errBody: %v", err)
		}
		if errBody.Code != tc.wantCode {
			t.Fatalf("grpc %v -> code %q, want %q", tc.grpcCode, errBody.Code, tc.wantCode)
		}
	}
}
