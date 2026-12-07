package adminapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"

	"github.com/zeromicro/go-zero/rest/router"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/admin_api/handler"
	"trade_go/app/admin_api/svc"
	"trade_go/app/merchant/rpc/pb"
	"trade_go/pkg/adminauth"
	"trade_go/pkg/errx"
	"trade_go/pkg/health"
)

// stubMerchantRPC 为 admin_api 商户域单测提供内存桩实现，用于校验请求透传与错误码映射。
type stubMerchantRPC struct {
	err error

	lastListReq         *pb.ListMerchantsReq
	lastCheckNoReq      *pb.CheckMerchantNoReq
	lastCreateReq       *pb.CreateMerchantReq
	lastGetReq          *pb.GetMerchantReq
	lastUpdateReq       *pb.UpdateMerchantReq
	lastStatusReq       *pb.UpdateMerchantStatusReq
	lastPortalIPReq     *pb.UpdateMerchantPortalIPReq
	lastBindReferrerReq *pb.BindReferrerReq
	lastListUsersReq    *pb.ListMerchantUsersReq
	lastUserStatusReq   *pb.UpdateMerchantUserStatusReq
	lastResetCredReq    *pb.ResetMerchantUserCredentialReq
	lastListAppsReq     *pb.ListMerchantAppsReq
	lastUpsertAppReq    *pb.UpsertMerchantAppReq
	lastListGroupsReq   *pb.ListMerchantGroupsReq
	lastCreateGroupReq  *pb.CreateMerchantGroupReq
	lastUpdateGroupReq  *pb.UpdateMerchantGroupReq
}

func (s *stubMerchantRPC) CreateMerchant(_ context.Context, in *pb.CreateMerchantReq, _ ...grpc.CallOption) (*pb.CreateMerchantResp, error) {
	s.lastCreateReq = in
	if s.err != nil {
		return nil, s.err
	}
	return &pb.CreateMerchantResp{
		Merchant: &pb.MerchantInfo{Id: 101, MerchantNo: in.MerchantNo, MerchantName: in.MerchantName},
		InitialUser: &pb.InitialUserCredential{
			UserId:   1001,
			UserName: "admin_" + in.MerchantNo,
		},
	}, nil
}

func (s *stubMerchantRPC) GetMerchant(_ context.Context, in *pb.GetMerchantReq, _ ...grpc.CallOption) (*pb.GetMerchantResp, error) {
	s.lastGetReq = in
	if s.err != nil {
		return nil, s.err
	}
	return &pb.GetMerchantResp{
		Merchant: &pb.MerchantInfo{Id: in.Id, MerchantNo: "M2026001", MerchantName: "Acme"},
	}, nil
}

func (s *stubMerchantRPC) ListMerchants(_ context.Context, in *pb.ListMerchantsReq, _ ...grpc.CallOption) (*pb.ListMerchantsResp, error) {
	s.lastListReq = in
	if s.err != nil {
		return nil, s.err
	}
	return &pb.ListMerchantsResp{Total: 1, Items: []*pb.MerchantInfo{{Id: 1, MerchantNo: "M1"}}}, nil
}

func (s *stubMerchantRPC) UpdateMerchantStatus(_ context.Context, in *pb.UpdateMerchantStatusReq, _ ...grpc.CallOption) (*pb.UpdateMerchantStatusResp, error) {
	s.lastStatusReq = in
	if s.err != nil {
		return nil, s.err
	}
	return &pb.UpdateMerchantStatusResp{BeforeStatus: 1, AfterStatus: in.TargetStatus}, nil
}

func (s *stubMerchantRPC) BindReferrer(_ context.Context, in *pb.BindReferrerReq, _ ...grpc.CallOption) (*pb.BindReferrerResp, error) {
	s.lastBindReferrerReq = in
	if s.err != nil {
		return nil, s.err
	}
	return &pb.BindReferrerResp{BindingId: 9}, nil
}

func (s *stubMerchantRPC) VerifyMerchantAccess(_ context.Context, _ *pb.VerifyMerchantAccessReq, _ ...grpc.CallOption) (*pb.VerifyMerchantAccessResp, error) {
	return &pb.VerifyMerchantAccessResp{Allowed: true}, nil
}

func (s *stubMerchantRPC) ListReferrers(_ context.Context, _ *pb.ListReferrersReq, _ ...grpc.CallOption) (*pb.ListReferrersResp, error) {
	return &pb.ListReferrersResp{}, nil
}

func (s *stubMerchantRPC) CheckMerchantNo(_ context.Context, in *pb.CheckMerchantNoReq, _ ...grpc.CallOption) (*pb.CheckMerchantNoResp, error) {
	s.lastCheckNoReq = in
	if s.err != nil {
		return nil, s.err
	}
	return &pb.CheckMerchantNoResp{Available: true}, nil
}

func (s *stubMerchantRPC) UpdateMerchant(_ context.Context, in *pb.UpdateMerchantReq, _ ...grpc.CallOption) (*pb.UpdateMerchantResp, error) {
	s.lastUpdateReq = in
	if s.err != nil {
		return nil, s.err
	}
	return &pb.UpdateMerchantResp{
		Merchant: &pb.MerchantInfo{Id: in.MerchantId, MerchantName: in.MerchantName},
	}, nil
}

func (s *stubMerchantRPC) UpdateMerchantPortalIP(_ context.Context, in *pb.UpdateMerchantPortalIPReq, _ ...grpc.CallOption) (*pb.UpdateMerchantPortalIPResp, error) {
	s.lastPortalIPReq = in
	if s.err != nil {
		return nil, s.err
	}
	return &pb.UpdateMerchantPortalIPResp{
		EnableIpWhitelist: in.EnableIpWhitelist,
		IpWhitelist:       in.IpWhitelist,
	}, nil
}

func (s *stubMerchantRPC) ListMerchantGroups(_ context.Context, in *pb.ListMerchantGroupsReq, _ ...grpc.CallOption) (*pb.ListMerchantGroupsResp, error) {
	s.lastListGroupsReq = in
	if s.err != nil {
		return nil, s.err
	}
	return &pb.ListMerchantGroupsResp{Total: 1, Items: []*pb.MerchantGroupInfo{{Id: 5, GroupCode: "vip", GroupName: "VIP"}}}, nil
}

func (s *stubMerchantRPC) CreateMerchantGroup(_ context.Context, in *pb.CreateMerchantGroupReq, _ ...grpc.CallOption) (*pb.CreateMerchantGroupResp, error) {
	s.lastCreateGroupReq = in
	if s.err != nil {
		return nil, s.err
	}
	return &pb.CreateMerchantGroupResp{
		Group: &pb.MerchantGroupInfo{Id: 5, GroupCode: in.GroupCode, GroupName: in.GroupName, Status: in.Status},
	}, nil
}

func (s *stubMerchantRPC) UpdateMerchantGroup(_ context.Context, in *pb.UpdateMerchantGroupReq, _ ...grpc.CallOption) (*pb.UpdateMerchantGroupResp, error) {
	s.lastUpdateGroupReq = in
	if s.err != nil {
		return nil, s.err
	}
	return &pb.UpdateMerchantGroupResp{
		Group: &pb.MerchantGroupInfo{Id: in.Id, GroupName: in.GroupName, Status: in.Status},
	}, nil
}

func (s *stubMerchantRPC) ListMerchantUsers(_ context.Context, in *pb.ListMerchantUsersReq, _ ...grpc.CallOption) (*pb.ListMerchantUsersResp, error) {
	s.lastListUsersReq = in
	if s.err != nil {
		return nil, s.err
	}
	return &pb.ListMerchantUsersResp{Items: []*pb.MerchantUserInfo{{Id: 77, MerchantId: in.MerchantId, UserName: "master"}}}, nil
}

func (s *stubMerchantRPC) UpdateMerchantUserStatus(_ context.Context, in *pb.UpdateMerchantUserStatusReq, _ ...grpc.CallOption) (*pb.UpdateMerchantUserStatusResp, error) {
	s.lastUserStatusReq = in
	if s.err != nil {
		return nil, s.err
	}
	return &pb.UpdateMerchantUserStatusResp{BeforeStatus: 3, AfterStatus: in.TargetStatus}, nil
}

func (s *stubMerchantRPC) ResetMerchantUserCredential(_ context.Context, in *pb.ResetMerchantUserCredentialReq, _ ...grpc.CallOption) (*pb.ResetMerchantUserCredentialResp, error) {
	s.lastResetCredReq = in
	if s.err != nil {
		return nil, s.err
	}
	return &pb.ResetMerchantUserCredentialResp{
		UserId:         in.UserId,
		UserName:       "master",
		CredentialType: in.CredentialType,
	}, nil
}

func (s *stubMerchantRPC) ListMerchantApps(_ context.Context, in *pb.ListMerchantAppsReq, _ ...grpc.CallOption) (*pb.ListMerchantAppsResp, error) {
	s.lastListAppsReq = in
	if s.err != nil {
		return nil, s.err
	}
	return &pb.ListMerchantAppsResp{Items: []*pb.MerchantAppInfo{{Id: 9, MerchantId: in.MerchantId, AppNo: "APP001"}}}, nil
}

func (s *stubMerchantRPC) UpsertMerchantApp(_ context.Context, in *pb.UpsertMerchantAppReq, _ ...grpc.CallOption) (*pb.UpsertMerchantAppResp, error) {
	s.lastUpsertAppReq = in
	if s.err != nil {
		return nil, s.err
	}
	return &pb.UpsertMerchantAppResp{
		App: &pb.MerchantAppInfo{Id: 9, MerchantId: in.MerchantId, AppNo: in.AppNo, AppName: in.AppName},
	}, nil
}

func (s *stubMerchantRPC) UpsertMerchantUser(_ context.Context, in *pb.UpsertMerchantUserReq, _ ...grpc.CallOption) (*pb.UpsertMerchantUserResp, error) {
	if s.err != nil {
		return nil, s.err
	}
	return &pb.UpsertMerchantUserResp{
		User: &pb.MerchantUserInfo{Id: 11, MerchantId: in.MerchantId, UserName: in.UserName},
	}, nil
}

func (s *stubMerchantRPC) AuthenticateMerchantUser(_ context.Context, _ *pb.AuthenticateMerchantUserReq, _ ...grpc.CallOption) (*pb.AuthenticateMerchantUserResp, error) {
	if s.err != nil {
		return nil, s.err
	}
	return &pb.AuthenticateMerchantUserResp{Authenticated: true}, nil
}

// buildMerchantTestRouter 将全部 admin_api 路由挂入真实 go-zero 路由器，验证路径匹配与 pathvar 参数提取。
func buildMerchantTestRouter(t *testing.T, stub *stubMerchantRPC) http.Handler {
	t.Helper()
	svcCtx := &svc.ServiceContext{
		HealthProbe: health.NewProbe("trade-admin-api-test", time.Second),
		MerchantRpc: stub,
	}
	r := router.NewRouter()
	specs := handler.BuildRouteSpecs(svcCtx)
	for _, sp := range specs {
		if err := r.Handle(sp.Method, sp.Path, sp.Handler); err != nil {
			t.Fatalf("register route %s %s failed: %v", sp.Method, sp.Path, err)
		}
	}
	return r
}

// performMerchantReq 构造带管理员上下文的 HTTP 请求并执行路由分发。
func performMerchantReq(rt http.Handler, method, target, body string) *httptest.ResponseRecorder {
	var req *http.Request
	if body == "" {
		req = httptest.NewRequest(method, target, nil)
	} else {
		req = httptest.NewRequest(method, target, bytes.NewBufferString(body))
	}
	ctx := adminauth.WithAdminContext(req.Context(), &adminauth.AdminContext{
		BizDomain: "acquiring",
		AccountID: 888,
		LoginName: "ops_admin",
		IsSuper:   true,
		ClientIP:  "10.20.30.40",
	})
	rec := httptest.NewRecorder()
	rt.ServeHTTP(rec, req.WithContext(ctx))
	return rec
}

// TestMerchantRouterCoexistenceAndParamForwarding 验证 /v1/merchants/check-no 与 /v1/merchants/:id 在真实路由器中共存且列表筛选参数透传准确。
func TestMerchantRouterCoexistenceAndParamForwarding(t *testing.T) {
	stub := &stubMerchantRPC{}
	rt := buildMerchantTestRouter(t, stub)

	recList := performMerchantReq(rt, http.MethodGet, "/v1/merchants?page=2&page_size=50&group_id=3&agent_path_id=9&currency=BRL&keyword=acme", "")
	if recList.Code != http.StatusOK {
		t.Fatalf("GET /v1/merchants status = %d, want 200, body=%s", recList.Code, recList.Body.String())
	}
	if stub.lastListReq == nil ||
		stub.lastListReq.Page != 2 ||
		stub.lastListReq.PageSize != 50 ||
		stub.lastListReq.GroupId != 3 ||
		stub.lastListReq.AgentPathId != 9 ||
		stub.lastListReq.Currency != "BRL" ||
		stub.lastListReq.Keyword != "acme" {
		t.Fatalf("unexpected ListMerchantsReq: %+v", stub.lastListReq)
	}

	recCheck := performMerchantReq(rt, http.MethodGet, "/v1/merchants/check-no?merchant_no=%20M1001%20", "")
	if recCheck.Code != http.StatusOK {
		t.Fatalf("GET /v1/merchants/check-no status = %d, want 200, body=%s", recCheck.Code, recCheck.Body.String())
	}
	if stub.lastCheckNoReq == nil || stub.lastCheckNoReq.MerchantNo != "M1001" {
		t.Fatalf("expected CheckMerchantNo(M1001), got %+v", stub.lastCheckNoReq)
	}
	if stub.lastGetReq != nil {
		t.Fatalf("expected check-no not to match :id, got GetMerchantReq %+v", stub.lastGetReq)
	}

	recGet := performMerchantReq(rt, http.MethodGet, "/v1/merchants/42", "")
	if recGet.Code != http.StatusOK {
		t.Fatalf("GET /v1/merchants/42 status = %d, want 200, body=%s", recGet.Code, recGet.Body.String())
	}
	if stub.lastGetReq == nil || stub.lastGetReq.Id != 42 {
		t.Fatalf("expected GetMerchant(42), got %+v", stub.lastGetReq)
	}
}

// TestCreateMerchantDefaultMasterUserAndFields 验证创建商户接口默认同步生成主账号，支持显式关闭并透传币种、分组及后台白名单配置。
func TestCreateMerchantDefaultMasterUserAndFields(t *testing.T) {
	stub := &stubMerchantRPC{}
	rt := buildMerchantTestRouter(t, stub)

	body := `{
		"merchant_no": "M2026001",
		"merchant_name": "Acme Pay",
		"merchant_type": 2,
		"country_code": "BR",
		"currencies": ["BRL", "USD"],
		"group_ids": [1, 5],
		"enable_ip_whitelist": true,
		"ip_whitelist": "1.2.3.4/32"
	}`
	rec := performMerchantReq(rt, http.MethodPost, "/v1/merchants", body)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST /v1/merchants status = %d, want 201, body=%s", rec.Code, rec.Body.String())
	}
	req := stub.lastCreateReq
	if req == nil || !req.CreateMasterUser {
		t.Fatalf("expected CreateMasterUser default true, got %+v", req)
	}
	if !reflect.DeepEqual(req.Currencies, []string{"BRL", "USD"}) || !reflect.DeepEqual(req.GroupIds, []uint64{1, 5}) {
		t.Fatalf("unexpected currencies/groups forwarded: %+v", req)
	}
	if !req.EnableIpWhitelist || req.IpWhitelist != "1.2.3.4/32" {
		t.Fatalf("unexpected ip whitelist forwarded: %+v", req)
	}
	if req.OperatorId != 888 || req.CreateIp != "10.20.30.40" {
		t.Fatalf("unexpected operator/ip forwarded: %+v", req)
	}

	recNoMaster := performMerchantReq(rt, http.MethodPost, "/v1/merchants", `{"merchant_name":"Agent1","merchant_type":1,"create_master_user":false}`)
	if recNoMaster.Code != http.StatusCreated {
		t.Fatalf("POST /v1/merchants (no master) status = %d, want 201", recNoMaster.Code)
	}
	if stub.lastCreateReq.CreateMasterUser {
		t.Fatal("expected CreateMasterUser=false when explicitly disabled")
	}
}

// TestMerchantProfileAndPortalIPHandlers 验证商户档案编辑与后台登录 IP 白名单独立配置接口的参数透传。
func TestMerchantProfileAndPortalIPHandlers(t *testing.T) {
	stub := &stubMerchantRPC{}
	rt := buildMerchantTestRouter(t, stub)

	updateBody := `{
		"merchant_name": "Acme Updated",
		"business_type": "ECOM",
		"country_code": "BR",
		"payin_enabled": true,
		"payout_enabled": false,
		"withdraw_enabled": true,
		"risk_level": 2,
		"update_currencies": true,
		"currencies": ["BRL"],
		"update_groups": true,
		"group_ids": [2, 3]
	}`
	recUpd := performMerchantReq(rt, http.MethodPut, "/v1/merchants/12", updateBody)
	if recUpd.Code != http.StatusOK {
		t.Fatalf("PUT /v1/merchants/12 status = %d, want 200, body=%s", recUpd.Code, recUpd.Body.String())
	}
	if stub.lastUpdateReq == nil ||
		stub.lastUpdateReq.MerchantId != 12 ||
		!stub.lastUpdateReq.UpdateCurrencies ||
		!reflect.DeepEqual(stub.lastUpdateReq.Currencies, []string{"BRL"}) ||
		!stub.lastUpdateReq.UpdateGroups ||
		!reflect.DeepEqual(stub.lastUpdateReq.GroupIds, []uint64{2, 3}) ||
		stub.lastUpdateReq.OperatorId != 888 ||
		stub.lastUpdateReq.ClientIp != "10.20.30.40" {
		t.Fatalf("unexpected UpdateMerchantReq: %+v", stub.lastUpdateReq)
	}

	ipBody := `{"enable_ip_whitelist":true,"ip_whitelist":"192.168.1.0/24"}`
	recIP := performMerchantReq(rt, http.MethodPut, "/v1/merchants/12/portal-ip-whitelist", ipBody)
	if recIP.Code != http.StatusOK {
		t.Fatalf("PUT /v1/merchants/12/portal-ip-whitelist status = %d, want 200, body=%s", recIP.Code, recIP.Body.String())
	}
	if stub.lastPortalIPReq == nil ||
		stub.lastPortalIPReq.MerchantId != 12 ||
		!stub.lastPortalIPReq.EnableIpWhitelist ||
		stub.lastPortalIPReq.IpWhitelist != "192.168.1.0/24" ||
		stub.lastPortalIPReq.OperatorId != 888 ||
		stub.lastPortalIPReq.ClientIp != "10.20.30.40" {
		t.Fatalf("unexpected UpdateMerchantPortalIPReq: %+v", stub.lastPortalIPReq)
	}
}

// TestMerchantUserAndAppAndGroupHandlers 验证子账号查询/启停/三类凭证重置、应用管理与商户分组增改查接口的参数透传。
func TestMerchantUserAndAppAndGroupHandlers(t *testing.T) {
	stub := &stubMerchantRPC{}
	rt := buildMerchantTestRouter(t, stub)

	if rec := performMerchantReq(rt, http.MethodGet, "/v1/merchants/12/users?status=3", ""); rec.Code != http.StatusOK {
		t.Fatalf("GET users status = %d", rec.Code)
	}
	if stub.lastListUsersReq == nil || stub.lastListUsersReq.MerchantId != 12 || stub.lastListUsersReq.Status != 3 {
		t.Fatalf("unexpected ListMerchantUsersReq: %+v", stub.lastListUsersReq)
	}

	if rec := performMerchantReq(rt, http.MethodPost, "/v1/merchants/12/users/77/status", `{"target_status":1,"reason":"manual unlock"}`); rec.Code != http.StatusOK {
		t.Fatalf("POST user status = %d", rec.Code)
	}
	if stub.lastUserStatusReq == nil ||
		stub.lastUserStatusReq.MerchantId != 12 ||
		stub.lastUserStatusReq.UserId != 77 ||
		stub.lastUserStatusReq.TargetStatus != 1 ||
		stub.lastUserStatusReq.Reason != "manual unlock" {
		t.Fatalf("unexpected UpdateMerchantUserStatusReq: %+v", stub.lastUserStatusReq)
	}

	// 验证登录密码(1)、资金密码(2)、GA(3) 重置均兼容有请求体或空请求体
	resetCases := []struct {
		path     string
		body     string
		wantType int32
	}{
		{path: "/v1/merchants/12/users/77/reset-password", body: `{"reason":"forgot"}`, wantType: 1},
		{path: "/v1/merchants/12/users/77/reset-funds-password", body: "", wantType: 2},
		{path: "/v1/merchants/12/users/77/reset-ga", body: "", wantType: 3},
	}
	for _, tc := range resetCases {
		rec := performMerchantReq(rt, http.MethodPost, tc.path, tc.body)
		if rec.Code != http.StatusOK {
			t.Fatalf("POST %s status = %d, body=%s", tc.path, rec.Code, rec.Body.String())
		}
		if stub.lastResetCredReq == nil ||
			stub.lastResetCredReq.MerchantId != 12 ||
			stub.lastResetCredReq.UserId != 77 ||
			stub.lastResetCredReq.CredentialType != tc.wantType {
			t.Fatalf("POST %s unexpected ResetReq: %+v", tc.path, stub.lastResetCredReq)
		}
	}

	if rec := performMerchantReq(rt, http.MethodGet, "/v1/merchants/12/apps?status=1", ""); rec.Code != http.StatusOK {
		t.Fatalf("GET apps status = %d", rec.Code)
	}
	if stub.lastListAppsReq == nil || stub.lastListAppsReq.MerchantId != 12 || stub.lastListAppsReq.Status != 1 {
		t.Fatalf("unexpected ListMerchantAppsReq: %+v", stub.lastListAppsReq)
	}

	appBody := `{"id":9,"app_no":"APP001","app_name":"Shop","app_type":1,"domain":"https://shop.example","mcc":"5999","billing_descriptor":"SHOP","status":1}`
	if rec := performMerchantReq(rt, http.MethodPost, "/v1/merchants/12/apps", appBody); rec.Code != http.StatusOK {
		t.Fatalf("POST apps status = %d", rec.Code)
	}
	if stub.lastUpsertAppReq == nil ||
		stub.lastUpsertAppReq.MerchantId != 12 ||
		stub.lastUpsertAppReq.Id != 9 ||
		stub.lastUpsertAppReq.AppNo != "APP001" ||
		stub.lastUpsertAppReq.Mcc != "5999" {
		t.Fatalf("unexpected UpsertMerchantAppReq: %+v", stub.lastUpsertAppReq)
	}

	if rec := performMerchantReq(rt, http.MethodGet, "/v1/merchant-groups?page=2&page_size=10&status=1&keyword=vip", ""); rec.Code != http.StatusOK {
		t.Fatalf("GET merchant-groups status = %d", rec.Code)
	}
	if stub.lastListGroupsReq == nil || stub.lastListGroupsReq.Page != 2 || stub.lastListGroupsReq.Status != 1 || stub.lastListGroupsReq.Keyword != "vip" {
		t.Fatalf("unexpected ListMerchantGroupsReq: %+v", stub.lastListGroupsReq)
	}

	if rec := performMerchantReq(rt, http.MethodPost, "/v1/merchant-groups", `{"group_code":"VIP","group_name":"大客户","status":1}`); rec.Code != http.StatusCreated {
		t.Fatalf("POST merchant-groups status = %d", rec.Code)
	}
	if stub.lastCreateGroupReq == nil || stub.lastCreateGroupReq.GroupCode != "VIP" || stub.lastCreateGroupReq.OperatorId != 888 {
		t.Fatalf("unexpected CreateMerchantGroupReq: %+v", stub.lastCreateGroupReq)
	}

	if rec := performMerchantReq(rt, http.MethodPut, "/v1/merchant-groups/5", `{"group_name":"VIP2","status":2,"remark":"off"}`); rec.Code != http.StatusOK {
		t.Fatalf("PUT merchant-groups/5 status = %d", rec.Code)
	}
	if stub.lastUpdateGroupReq == nil || stub.lastUpdateGroupReq.Id != 5 || stub.lastUpdateGroupReq.GroupName != "VIP2" || stub.lastUpdateGroupReq.Status != 2 {
		t.Fatalf("unexpected UpdateMerchantGroupReq: %+v", stub.lastUpdateGroupReq)
	}
}

// TestMerchantHandlersValidationAndErrorMapping 验证路径参数校验、非法 JSON 拦截及 gRPC 错误码到 HTTP 400/404/409/500 的映射。
func TestMerchantHandlersValidationAndErrorMapping(t *testing.T) {
	stub := &stubMerchantRPC{}
	rt := buildMerchantTestRouter(t, stub)

	badReqCases := []struct {
		method string
		path   string
		body   string
	}{
		{http.MethodGet, "/v1/merchants/0", ""},
		{http.MethodGet, "/v1/merchants/abc", ""},
		{http.MethodPut, "/v1/merchants/0", `{}`},
		{http.MethodPut, "/v1/merchants/12", `{bad`},
		{http.MethodPut, "/v1/merchants/12/portal-ip-whitelist", `{bad`},
		{http.MethodPost, "/v1/merchants/12/users/0/status", `{"target_status":1}`},
		{http.MethodPost, "/v1/merchants/12/users/xyz/reset-password", ""},
		{http.MethodPost, "/v1/merchants/12/users/77/reset-password", `{bad`},
		{http.MethodPut, "/v1/merchant-groups/0", `{}`},
	}
	for _, tc := range badReqCases {
		rec := performMerchantReq(rt, tc.method, tc.path, tc.body)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("%s %s status = %d, want 400, body=%s", tc.method, tc.path, rec.Code, rec.Body.String())
		}
	}

	grpcCases := []struct {
		grpcCode codes.Code
		wantHTTP int
		wantCode string
	}{
		{codes.InvalidArgument, http.StatusBadRequest, errx.CodeBadRequest},
		{codes.FailedPrecondition, http.StatusBadRequest, errx.CodeBadRequest},
		{codes.NotFound, http.StatusNotFound, errx.CodeNotFound},
		{codes.AlreadyExists, http.StatusConflict, errx.CodeConflict},
		{codes.Aborted, http.StatusConflict, errx.CodeConflict},
		{codes.Internal, http.StatusInternalServerError, errx.CodeInternalError},
	}
	for _, tc := range grpcCases {
		stub.err = status.Error(tc.grpcCode, "rpc failed detail")
		rec := performMerchantReq(rt, http.MethodGet, "/v1/merchants/99", "")
		if rec.Code != tc.wantHTTP {
			t.Fatalf("grpc %v -> http %d, want %d, body=%s", tc.grpcCode, rec.Code, tc.wantHTTP, rec.Body.String())
		}
		var errBody errx.ResponseBody
		if err := json.Unmarshal(rec.Body.Bytes(), &errBody); err != nil {
			t.Fatalf("unmarshal errBody failed: %v", err)
		}
		if errBody.Code != tc.wantCode {
			t.Fatalf("grpc %v -> errCode %q, want %q", tc.grpcCode, errBody.Code, tc.wantCode)
		}
	}
}
