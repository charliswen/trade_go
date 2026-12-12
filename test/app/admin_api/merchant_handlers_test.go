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
	"trade_go/app/admin_api/perm"
	"trade_go/app/admin_api/svc"
	"trade_go/app/merchant/rpc/pb"
	payinpb "trade_go/app/payin/rpc/pb"
	payoutpb "trade_go/app/payout/rpc/pb"
	"trade_go/pkg/adminauth"
	"trade_go/pkg/errx"
	"trade_go/pkg/health"
)

// stubMerchantRPC 为 admin_api 商户域单测提供内存桩实现，用于校验请求透传与错误码映射。
type stubMerchantRPC struct {
	err error

	lastListReq              *pb.ListMerchantsReq
	lastCheckNoReq           *pb.CheckMerchantNoReq
	lastCreateReq            *pb.CreateMerchantReq
	lastGetReq               *pb.GetMerchantReq
	lastUpdateReq            *pb.UpdateMerchantReq
	lastStatusReq            *pb.UpdateMerchantStatusReq
	lastPortalIPReq          *pb.UpdateMerchantPortalIPReq
	lastBindReferrerReq      *pb.BindReferrerReq
	lastUnbindReferrerReq    *pb.UnbindReferrerReq
	lastListReferrersReq     *pb.ListReferrersReq
	lastListUsersReq         *pb.ListMerchantUsersReq
	lastUserStatusReq        *pb.UpdateMerchantUserStatusReq
	lastResetCredReq         *pb.ResetMerchantUserCredentialReq
	lastListAppsReq          *pb.ListMerchantAppsReq
	lastUpsertAppReq         *pb.UpsertMerchantAppReq
	lastListGroupsReq        *pb.ListMerchantGroupsReq
	lastCreateGroupReq       *pb.CreateMerchantGroupReq
	lastUpdateGroupReq       *pb.UpdateMerchantGroupReq
	lastListLoginLogsReq     *pb.ListMerchantLoginLogsReq
	lastListOperLogsReq      *pb.ListMerchantOperateLogsReq
	lastListStatusLogsReq    *pb.ListMerchantStatusLogsReq
	lastListKYBsReq          *pb.ListMerchantKYBsReq
	lastGetKYBReq            *pb.GetMerchantKYBReq
	lastUpsertKYBReq         *pb.UpsertMerchantKYBReq
	lastReviewKYBReq         *pb.ReviewMerchantKYBReq
	lastListTemplatesReq     *pb.ListMerchantTemplatesReq
	lastUpsertTemplateReq    *pb.UpsertMerchantTemplateReq
	lastDeleteTemplateReq    *pb.DeleteMerchantTemplateReq
	lastUseTemplateReq       *pb.IncrementTemplateUsageReq
	lastCreateBatchTaskReq   *pb.CreateMerchantBatchTaskReq
	lastListBatchTasksReq    *pb.ListMerchantBatchTasksReq
	lastGetBatchTaskReq      *pb.GetMerchantBatchTaskReq
	lastFinalizeBatchTaskReq *pb.FinalizeMerchantBatchTaskReq
	getBatchTaskResp         *pb.GetMerchantBatchTaskResp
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

func (s *stubMerchantRPC) GetMerchantSummary(_ context.Context, _ *pb.GetMerchantSummaryReq, _ ...grpc.CallOption) (*pb.GetMerchantSummaryResp, error) {
	return &pb.GetMerchantSummaryResp{}, s.err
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

func (s *stubMerchantRPC) UnbindReferrer(_ context.Context, in *pb.UnbindReferrerReq, _ ...grpc.CallOption) (*pb.UnbindReferrerResp, error) {
	s.lastUnbindReferrerReq = in
	if s.err != nil {
		return nil, s.err
	}
	return &pb.UnbindReferrerResp{Ok: true}, nil
}

func (s *stubMerchantRPC) VerifyMerchantAccess(_ context.Context, _ *pb.VerifyMerchantAccessReq, _ ...grpc.CallOption) (*pb.VerifyMerchantAccessResp, error) {
	return &pb.VerifyMerchantAccessResp{Allowed: true}, nil
}

func (s *stubMerchantRPC) ListReferrers(_ context.Context, in *pb.ListReferrersReq, _ ...grpc.CallOption) (*pb.ListReferrersResp, error) {
	s.lastListReferrersReq = in
	if s.err != nil {
		return nil, s.err
	}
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

func (s *stubMerchantRPC) ListMerchantLoginLogs(_ context.Context, in *pb.ListMerchantLoginLogsReq, _ ...grpc.CallOption) (*pb.ListMerchantLoginLogsResp, error) {
	s.lastListLoginLogsReq = in
	if s.err != nil {
		return nil, s.err
	}
	return &pb.ListMerchantLoginLogsResp{Total: 1, Items: []*pb.MerchantLoginLogInfo{{Id: 1, MerchantId: in.MerchantId, UserName: "alice"}}}, nil
}

func (s *stubMerchantRPC) ListMerchantOperateLogs(_ context.Context, in *pb.ListMerchantOperateLogsReq, _ ...grpc.CallOption) (*pb.ListMerchantOperateLogsResp, error) {
	s.lastListOperLogsReq = in
	if s.err != nil {
		return nil, s.err
	}
	return &pb.ListMerchantOperateLogsResp{Total: 1, Items: []*pb.MerchantOperateLogInfo{{Id: 2, MerchantId: in.MerchantId, PermissionCode: "payin:order:list"}}}, nil
}

func (s *stubMerchantRPC) ListMerchantStatusLogs(_ context.Context, in *pb.ListMerchantStatusLogsReq, _ ...grpc.CallOption) (*pb.ListMerchantStatusLogsResp, error) {
	s.lastListStatusLogsReq = in
	if s.err != nil {
		return nil, s.err
	}
	return &pb.ListMerchantStatusLogsResp{Total: 1, Items: []*pb.MerchantStatusLogInfo{{Id: 3, MerchantId: in.MerchantId, FieldName: "status"}}}, nil
}

func (s *stubMerchantRPC) ListMerchantKYBs(_ context.Context, in *pb.ListMerchantKYBsReq, _ ...grpc.CallOption) (*pb.ListMerchantKYBsResp, error) {
	s.lastListKYBsReq = in
	if s.err != nil {
		return nil, s.err
	}
	return &pb.ListMerchantKYBsResp{Total: 1, Items: []*pb.MerchantKYBInfo{{Id: 1, MerchantId: in.MerchantId, LegalName: "Acme Ltd", KybStatus: 1}}}, nil
}

func (s *stubMerchantRPC) GetMerchantKYB(_ context.Context, in *pb.GetMerchantKYBReq, _ ...grpc.CallOption) (*pb.GetMerchantKYBResp, error) {
	s.lastGetKYBReq = in
	if s.err != nil {
		return nil, s.err
	}
	return &pb.GetMerchantKYBResp{Exists: true, Kyb: &pb.MerchantKYBInfo{Id: 1, MerchantId: in.MerchantId, LegalName: "Acme Ltd", KybStatus: 1}}, nil
}

func (s *stubMerchantRPC) UpsertMerchantKYB(_ context.Context, in *pb.UpsertMerchantKYBReq, _ ...grpc.CallOption) (*pb.UpsertMerchantKYBResp, error) {
	s.lastUpsertKYBReq = in
	if s.err != nil {
		return nil, s.err
	}
	return &pb.UpsertMerchantKYBResp{Kyb: &pb.MerchantKYBInfo{Id: 1, MerchantId: in.MerchantId, LegalName: in.LegalName, KybStatus: 1}}, nil
}

func (s *stubMerchantRPC) ReviewMerchantKYB(_ context.Context, in *pb.ReviewMerchantKYBReq, _ ...grpc.CallOption) (*pb.ReviewMerchantKYBResp, error) {
	s.lastReviewKYBReq = in
	if s.err != nil {
		return nil, s.err
	}
	return &pb.ReviewMerchantKYBResp{Kyb: &pb.MerchantKYBInfo{Id: 1, MerchantId: in.MerchantId, KybStatus: in.TargetStatus, RejectReason: in.RejectReason}}, nil
}

func (s *stubMerchantRPC) ListMerchantTemplates(_ context.Context, in *pb.ListMerchantTemplatesReq, _ ...grpc.CallOption) (*pb.ListMerchantTemplatesResp, error) {
	s.lastListTemplatesReq = in
	if s.err != nil {
		return nil, s.err
	}
	return &pb.ListMerchantTemplatesResp{Total: 1, Items: []*pb.MerchantConfigTemplateInfo{{Id: 2, TemplateNo: "TM1", TemplateName: "BR Default", Version: 1, Status: 1}}}, nil
}

func (s *stubMerchantRPC) UpsertMerchantTemplate(_ context.Context, in *pb.UpsertMerchantTemplateReq, _ ...grpc.CallOption) (*pb.UpsertMerchantTemplateResp, error) {
	s.lastUpsertTemplateReq = in
	if s.err != nil {
		return nil, s.err
	}
	return &pb.UpsertMerchantTemplateResp{Template: &pb.MerchantConfigTemplateInfo{Id: 2, TemplateNo: "TM1", TemplateName: in.TemplateName, Version: 2, Status: in.Status}}, nil
}

func (s *stubMerchantRPC) DeleteMerchantTemplate(_ context.Context, in *pb.DeleteMerchantTemplateReq, _ ...grpc.CallOption) (*pb.DeleteMerchantTemplateResp, error) {
	s.lastDeleteTemplateReq = in
	if s.err != nil {
		return nil, s.err
	}
	return &pb.DeleteMerchantTemplateResp{Deleted: true}, nil
}

func (s *stubMerchantRPC) IncrementTemplateUsage(_ context.Context, in *pb.IncrementTemplateUsageReq, _ ...grpc.CallOption) (*pb.IncrementTemplateUsageResp, error) {
	s.lastUseTemplateReq = in
	if s.err != nil {
		return nil, s.err
	}
	return &pb.IncrementTemplateUsageResp{UsedCount: 3}, nil
}

func (s *stubMerchantRPC) CreateMerchantBatchTask(_ context.Context, in *pb.CreateMerchantBatchTaskReq, _ ...grpc.CallOption) (*pb.CreateMerchantBatchTaskResp, error) {
	s.lastCreateBatchTaskReq = in
	if s.err != nil {
		return nil, s.err
	}
	return &pb.CreateMerchantBatchTaskResp{
		Task: &pb.MerchantBatchTaskInfo{Id: 1, BatchNo: in.BatchNo, BizType: in.BizType, Status: 1, OperatorId: in.OperatorId},
	}, nil
}

func (s *stubMerchantRPC) ListMerchantBatchTasks(_ context.Context, in *pb.ListMerchantBatchTasksReq, _ ...grpc.CallOption) (*pb.ListMerchantBatchTasksResp, error) {
	s.lastListBatchTasksReq = in
	if s.err != nil {
		return nil, s.err
	}
	return &pb.ListMerchantBatchTasksResp{Total: 1, Items: []*pb.MerchantBatchTaskInfo{{Id: 1, BatchNo: "BT1", BizType: 1, Status: 1}}}, nil
}

func (s *stubMerchantRPC) GetMerchantBatchTask(_ context.Context, in *pb.GetMerchantBatchTaskReq, _ ...grpc.CallOption) (*pb.GetMerchantBatchTaskResp, error) {
	s.lastGetBatchTaskReq = in
	if s.err != nil {
		return nil, s.err
	}
	if s.getBatchTaskResp != nil {
		return s.getBatchTaskResp, nil
	}
	return &pb.GetMerchantBatchTaskResp{Task: &pb.MerchantBatchTaskInfo{Id: 1, BatchNo: in.BatchNo, BizType: 1, Status: 1, OperatorId: 701}}, nil
}

func (s *stubMerchantRPC) FinalizeMerchantBatchTask(_ context.Context, in *pb.FinalizeMerchantBatchTaskReq, _ ...grpc.CallOption) (*pb.FinalizeMerchantBatchTaskResp, error) {
	s.lastFinalizeBatchTaskReq = in
	if s.err != nil {
		return nil, s.err
	}
	return &pb.FinalizeMerchantBatchTaskResp{
		Task: &pb.MerchantBatchTaskInfo{Id: 1, BatchNo: in.BatchNo, Status: 3, ReviewerId: in.ReviewerId},
	}, nil
}

func (s *stubMerchantRPC) ResolveEndUser(_ context.Context, in *pb.ResolveEndUserReq, _ ...grpc.CallOption) (*pb.ResolveEndUserResp, error) {
	if s.err != nil {
		return nil, s.err
	}
	return &pb.ResolveEndUserResp{
		User: &pb.EndUserProfileInfo{
			MerchantId:     in.MerchantId,
			MerchantUserId: in.MerchantUserId,
			PlatformUserNo: "EUSTUB00000001",
		},
	}, nil
}

// buildMerchantTestRouter 将全部 admin_api 路由挂入真实 go-zero 路由器，验证路径匹配与 pathvar 参数提取。
func buildMerchantTestRouter(t *testing.T, stub *stubMerchantRPC) http.Handler {
	t.Helper()
	return buildMerchantTestRouterWithContext(t, &svc.ServiceContext{
		HealthProbe: health.NewProbe("trade-admin-api-test", time.Second),
		MerchantRpc: stub,
	})
}

func buildMerchantTestRouterWithContext(t *testing.T, svcCtx *svc.ServiceContext) http.Handler {
	t.Helper()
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

	recList := performMerchantReq(rt, http.MethodGet, "/v1/merchants?page=2&page_size=50&group_id=3&agent_path_id=9&currency=BRL&keyword=acme&direct_only=1&exclude_referrer=true", "")
	if recList.Code != http.StatusOK {
		t.Fatalf("GET /v1/merchants status = %d, want 200, body=%s", recList.Code, recList.Body.String())
	}
	if stub.lastListReq == nil ||
		stub.lastListReq.Page != 2 ||
		stub.lastListReq.PageSize != 50 ||
		stub.lastListReq.GroupId != 3 ||
		stub.lastListReq.AgentPathId != 9 ||
		stub.lastListReq.Currency != "BRL" ||
		stub.lastListReq.Keyword != "acme" ||
		!stub.lastListReq.GetDirectOnly() || !stub.lastListReq.GetExcludeReferrer() {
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

// TestMerchantCurrencyPermissionsForwarding 验证开户和编辑均透传分币种权限，且保留旧字段和显式关闭。
func TestMerchantCurrencyPermissionsForwarding(t *testing.T) {
	stub := &stubMerchantRPC{}
	rt := buildMerchantTestRouter(t, stub)
	body := `{
		"merchant_name":"Acme", "payin_enabled":true, "currencies":["EUR"], "update_currencies":true,
		"currency_permissions":[
			{"currency":" brl ","payin_enabled":false,"payout_enabled":true,"withdraw_enabled":false},
			{"currency":"USD","payin_enabled":true,"withdraw_enabled":true}
		]
	}`
	rec := performMerchantReq(rt, http.MethodPost, "/v1/merchants", body)
	if rec.Code != http.StatusCreated || stub.lastCreateReq == nil {
		t.Fatalf("create failed: %d %s", rec.Code, rec.Body)
	}
	rec = performMerchantReq(rt, http.MethodPut, "/v1/merchants/12", body)
	if rec.Code != http.StatusOK || stub.lastUpdateReq == nil || !stub.lastUpdateReq.GetUpdateCurrencies() {
		t.Fatalf("update failed: %d %s", rec.Code, rec.Body)
	}
	for _, req := range []interface {
		GetCurrencies() []string
		GetCurrencyPermissions() []*pb.MerchantCurrencyPermission
		GetPayinEnabled() bool
	}{stub.lastCreateReq, stub.lastUpdateReq} {
		got := req.GetCurrencyPermissions()
		if !req.GetPayinEnabled() || !reflect.DeepEqual(req.GetCurrencies(), []string{"EUR"}) ||
			len(got) != 2 || got[0].GetCurrency() != " brl " || got[0].GetPayinEnabled() ||
			!got[0].GetPayoutEnabled() || got[0].GetWithdrawEnabled() || got[1].GetCurrency() != "USD" ||
			!got[1].GetPayinEnabled() || got[1].GetPayoutEnabled() || !got[1].GetWithdrawEnabled() {
			t.Fatalf("permissions or legacy fields not forwarded: %+v", req)
		}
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

// TestMerchantAuditLogsParamsAndPermissions 验证 3 条审计日志路由与 :id 共存、参数透传及 403 权限拦截。
func TestMerchantAuditLogsParamsAndPermissions(t *testing.T) {
	stub := &stubMerchantRPC{}
	svcCtx := &svc.ServiceContext{
		HealthProbe: health.NewProbe("trade-admin-api-test", time.Second),
		MerchantRpc: stub,
	}
	r := router.NewRouter()
	for _, sp := range handler.BuildRouteSpecs(svcCtx) {
		h := sp.Handler
		if sp.Auth == handler.AuthPerm {
			h = adminauth.RequireAnyPermission(sp.Perms...)(h)
		}
		if err := r.Handle(sp.Method, sp.Path, h); err != nil {
			t.Fatalf("register route %s %s failed: %v", sp.Method, sp.Path, err)
		}
	}

	viewAdmin := permFinanceAdmin(701, perm.MerchantView)
	noPermAdmin := permFinanceAdmin(702, perm.FinanceView)

	if rec := performIMReq(r, viewAdmin, http.MethodGet, "/v1/merchants/logs/login?page=2&page_size=15&merchant_id=9&user_name=alice&ip=1.2.3.4&code=200&start_time=2026-12-01&end_time=2026-12-08", ""); rec.Code != http.StatusOK {
		t.Fatalf("GET /v1/merchants/logs/login status = %d, body=%s", rec.Code, rec.Body.String())
	}
	if stub.lastListLoginLogsReq == nil || stub.lastListLoginLogsReq.Page != 2 || stub.lastListLoginLogsReq.PageSize != 15 ||
		stub.lastListLoginLogsReq.MerchantId != 9 || stub.lastListLoginLogsReq.UserName != "alice" ||
		stub.lastListLoginLogsReq.Ip != "1.2.3.4" || stub.lastListLoginLogsReq.Code != "200" ||
		stub.lastListLoginLogsReq.StartTime != "2026-12-01" || stub.lastListLoginLogsReq.EndTime != "2026-12-08" {
		t.Fatalf("unexpected ListMerchantLoginLogsReq: %+v", stub.lastListLoginLogsReq)
	}

	if rec := performIMReq(r, viewAdmin, http.MethodGet, "/v1/merchants/logs/operate?page=1&page_size=25&merchant_id=9&operator=88&permission_code=payin:order:list&ip=5.6.7.8&code=200", ""); rec.Code != http.StatusOK {
		t.Fatalf("GET /v1/merchants/logs/operate status = %d", rec.Code)
	}
	if stub.lastListOperLogsReq == nil || stub.lastListOperLogsReq.Operator != 88 ||
		stub.lastListOperLogsReq.PermissionCode != "payin:order:list" || stub.lastListOperLogsReq.Ip != "5.6.7.8" {
		t.Fatalf("unexpected ListMerchantOperateLogsReq: %+v", stub.lastListOperLogsReq)
	}

	if rec := performIMReq(r, viewAdmin, http.MethodGet, "/v1/merchants/logs/status?page=1&page_size=30&merchant_id=9&target_type=2&field_name=status", ""); rec.Code != http.StatusOK {
		t.Fatalf("GET /v1/merchants/logs/status status = %d", rec.Code)
	}
	if stub.lastListStatusLogsReq == nil || stub.lastListStatusLogsReq.TargetType != 2 || stub.lastListStatusLogsReq.FieldName != "status" {
		t.Fatalf("unexpected ListMerchantStatusLogsReq: %+v", stub.lastListStatusLogsReq)
	}

	for _, path := range []string{"/v1/merchants/logs/login", "/v1/merchants/logs/operate", "/v1/merchants/logs/status"} {
		if rec := performIMReq(r, noPermAdmin, http.MethodGet, path, ""); rec.Code != http.StatusForbidden {
			t.Fatalf("noPerm GET %s code = %d, want 403", path, rec.Code)
		}
	}
}

type govPayinRPC struct {
	stubPayinRPC
	listProdCalls   int
	upsertProdCalls int
	listFeeCalls    int
	upsertFeeCalls  int
	failFeeTarget   string
}

func (g *govPayinRPC) ListPayinMerchantProducts(ctx context.Context, in *payinpb.ListPayinMerchantProductsReq, opts ...grpc.CallOption) (*payinpb.ListPayinMerchantProductsResp, error) {
	g.listProdCalls++
	return g.stubPayinRPC.ListPayinMerchantProducts(ctx, in, opts...)
}

func (g *govPayinRPC) UpsertPayinMerchantProduct(ctx context.Context, in *payinpb.UpsertPayinMerchantProductReq, opts ...grpc.CallOption) (*payinpb.UpsertPayinMerchantProductResp, error) {
	g.upsertProdCalls++
	return g.stubPayinRPC.UpsertPayinMerchantProduct(ctx, in, opts...)
}

func (g *govPayinRPC) ListPayinFeeRules(ctx context.Context, in *payinpb.ListPayinFeeRulesReq, opts ...grpc.CallOption) (*payinpb.ListPayinFeeRulesResp, error) {
	g.listFeeCalls++
	return g.stubPayinRPC.ListPayinFeeRules(ctx, in, opts...)
}

func (g *govPayinRPC) UpsertPayinFeeRule(ctx context.Context, in *payinpb.UpsertPayinFeeRuleReq, opts ...grpc.CallOption) (*payinpb.UpsertPayinFeeRuleResp, error) {
	g.upsertFeeCalls++
	if g.failFeeTarget != "" && in.TargetValue == g.failFeeTarget {
		return nil, status.Error(codes.InvalidArgument, "invalid payin fee rate for merchant")
	}
	return g.stubPayinRPC.UpsertPayinFeeRule(ctx, in, opts...)
}

type govPayoutRPC struct {
	stubPayoutRPC
	listProdCalls     int
	upsertProdCalls   int
	listFeeCalls      int
	upsertFeeCalls    int
	listPolicyCalls   int
	upsertPolicyCalls int
}

func (g *govPayoutRPC) ListPayoutMerchantProducts(ctx context.Context, in *payoutpb.ListPayoutMerchantProductsReq, opts ...grpc.CallOption) (*payoutpb.ListPayoutMerchantProductsResp, error) {
	g.listProdCalls++
	return g.stubPayoutRPC.ListPayoutMerchantProducts(ctx, in, opts...)
}

func (g *govPayoutRPC) UpsertPayoutMerchantProduct(ctx context.Context, in *payoutpb.UpsertPayoutMerchantProductReq, opts ...grpc.CallOption) (*payoutpb.UpsertPayoutMerchantProductResp, error) {
	g.upsertProdCalls++
	return g.stubPayoutRPC.UpsertPayoutMerchantProduct(ctx, in, opts...)
}

func (g *govPayoutRPC) ListPayoutFeeRules(ctx context.Context, in *payoutpb.ListPayoutFeeRulesReq, opts ...grpc.CallOption) (*payoutpb.ListPayoutFeeRulesResp, error) {
	g.listFeeCalls++
	return g.stubPayoutRPC.ListPayoutFeeRules(ctx, in, opts...)
}

func (g *govPayoutRPC) UpsertPayoutFeeRule(ctx context.Context, in *payoutpb.UpsertPayoutFeeRuleReq, opts ...grpc.CallOption) (*payoutpb.UpsertPayoutFeeRuleResp, error) {
	g.upsertFeeCalls++
	return g.stubPayoutRPC.UpsertPayoutFeeRule(ctx, in, opts...)
}

func (g *govPayoutRPC) ListPayoutMerchantPolicies(ctx context.Context, in *payoutpb.ListPayoutMerchantPoliciesReq, opts ...grpc.CallOption) (*payoutpb.ListPayoutMerchantPoliciesResp, error) {
	g.listPolicyCalls++
	return g.stubPayoutRPC.ListPayoutMerchantPolicies(ctx, in, opts...)
}

func (g *govPayoutRPC) UpsertPayoutMerchantPolicy(ctx context.Context, in *payoutpb.UpsertPayoutMerchantPolicyReq, opts ...grpc.CallOption) (*payoutpb.UpsertPayoutMerchantPolicyResp, error) {
	g.upsertPolicyCalls++
	return g.stubPayoutRPC.UpsertPayoutMerchantPolicy(ctx, in, opts...)
}

// TestMerchantGovernanceRoutesAndBatchOrchestration 验证 4C 治理路由权限、模板引用保护、Maker-Checker 复核、代收/代付严格隔离及单户失败隔离。
func TestMerchantGovernanceRoutesAndBatchOrchestration(t *testing.T) {
	merchantStub := &stubMerchantRPC{}
	payinStub := &govPayinRPC{}
	payoutStub := &govPayoutRPC{}
	ledgerStub := &stubLedgerRPC{}

	svcCtx := &svc.ServiceContext{
		HealthProbe: health.NewProbe("trade-admin-api-test", time.Second),
		MerchantRpc: merchantStub,
		PayinRpc:    payinStub,
		PayoutRpc:   payoutStub,
		LedgerRpc:   ledgerStub,
	}
	r := router.NewRouter()
	for _, sp := range handler.BuildRouteSpecs(svcCtx) {
		h := sp.Handler
		if sp.Auth == handler.AuthPerm {
			h = adminauth.RequireAnyPermission(sp.Perms...)(h)
		}
		if err := r.Handle(sp.Method, sp.Path, h); err != nil {
			t.Fatalf("register route %s %s failed: %v", sp.Method, sp.Path, err)
		}
	}

	kybAdmin := permFinanceAdmin(701, perm.MerchantView, perm.MerchantKYBReview, perm.MerchantEdit, perm.MerchantTemplateManage, perm.MerchantBatchEdit)
	reviewerAdmin := permFinanceAdmin(702, perm.MerchantBatchEdit)
	noPermAdmin := permFinanceAdmin(703, perm.FinanceView)

	// 1. KYB 路由透传与权限校验
	if rec := performIMReq(r, kybAdmin, http.MethodGet, "/v1/merchant-kybs?page=1&page_size=20&kyb_status=0&reg_country=BR&keyword=acme", ""); rec.Code != http.StatusOK {
		t.Fatalf("GET /v1/merchant-kybs status = %d, body=%s", rec.Code, rec.Body.String())
	}
	if merchantStub.lastListKYBsReq == nil || !merchantStub.lastListKYBsReq.FilterStatus || merchantStub.lastListKYBsReq.KybStatus != 0 || merchantStub.lastListKYBsReq.RegCountry != "BR" {
		t.Fatalf("unexpected ListMerchantKYBsReq: %+v", merchantStub.lastListKYBsReq)
	}
	if rec := performIMReq(r, kybAdmin, http.MethodPut, "/v1/merchants/12/kyb", `{"legal_name":"Acme Corp","reg_country":"BR","mcc":"5999","submit_for_review":true}`); rec.Code != http.StatusOK {
		t.Fatalf("PUT /v1/merchants/12/kyb status = %d, body=%s", rec.Code, rec.Body.String())
	}
	if merchantStub.lastUpsertKYBReq == nil || !merchantStub.lastUpsertKYBReq.SubmitForReview || merchantStub.lastUpsertKYBReq.Mcc != "5999" {
		t.Fatalf("unexpected UpsertMerchantKYBReq: %+v", merchantStub.lastUpsertKYBReq)
	}
	if rec := performIMReq(r, kybAdmin, http.MethodPost, "/v1/merchants/12/kyb/review", `{"target_status":2}`); rec.Code != http.StatusOK {
		t.Fatalf("POST /v1/merchants/12/kyb/review status = %d, body=%s", rec.Code, rec.Body.String())
	}
	if rec := performIMReq(r, noPermAdmin, http.MethodPost, "/v1/merchants/12/kyb/review", `{"target_status":2}`); rec.Code != http.StatusForbidden {
		t.Fatalf("noPerm POST kyb review status = %d, want 403", rec.Code)
	}

	// 2. 模板管理与引用保护错误映射
	if rec := performIMReq(r, kybAdmin, http.MethodPost, "/v1/merchant-templates", `{"template_name":"ID ECOM","config_payload":"{\"country_code\":\"ID\"}","status":1}`); rec.Code != http.StatusOK {
		t.Fatalf("POST /v1/merchant-templates status = %d, body=%s", rec.Code, rec.Body.String())
	}
	if rec := performIMReq(r, kybAdmin, http.MethodPost, "/v1/merchant-templates/2/use", ""); rec.Code != http.StatusOK {
		t.Fatalf("POST /v1/merchant-templates/2/use status = %d", rec.Code)
	}
	merchantStub.err = status.Error(codes.FailedPrecondition, "template is in use")
	if rec := performIMReq(r, kybAdmin, http.MethodDelete, "/v1/merchant-templates/2", ""); rec.Code != http.StatusBadRequest {
		t.Fatalf("DELETE referenced template status = %d, want 400", rec.Code)
	}
	merchantStub.err = nil

	// 3. 批量任务 Maker-Checker 拦截（自己批自己 -> 403，且零下游调用）
	merchantStub.getBatchTaskResp = &pb.GetMerchantBatchTaskResp{
		Task: &pb.MerchantBatchTaskInfo{
			Id:               1,
			BatchNo:          "BT-PAYIN-1",
			BizType:          1,
			ChangeFields:     "payment_method,fee_rule,settle_policy",
			MethodOpType:     1,
			Status:           1,
			OperatorId:       701,
			NewConfigPayload: `{"payment_method":{"method_code":"PIX","country_code":"BR","currency":"BRL"},"fee_rule":{"fee_scene":1,"method_code":"PIX","country_code":"BR","currency":"BRL","calc_mode":1,"rate":"0.025"},"settle_policy":{"currency":"BRL","settle_cycle_type":2,"settle_days":1}}`,
		},
		Items: []*pb.MerchantBatchTaskItemInfo{
			{MerchantId: 101, MerchantNo: "M101", Status: 1},
			{MerchantId: 102, MerchantNo: "M102", Status: 1},
		},
	}
	if rec := performIMReq(r, kybAdmin, http.MethodPost, "/v1/merchant-batch-tasks/BT-PAYIN-1/review", `{"action":1}`); rec.Code != http.StatusForbidden {
		t.Fatalf("self review status = %d, want 403", rec.Code)
	}
	if payinStub.upsertProdCalls != 0 || payoutStub.upsertProdCalls != 0 || ledgerStub.lastUpsertPolicyReq != nil {
		t.Fatalf("maker-checker violation should trigger 0 downstream RPCs")
	}

	// 4. 代收批次执行：M101 全成功，M102 费率报错单户失败隔离，PayoutRpc 0 调用
	payinStub.failFeeTarget = "102"
	if rec := performIMReq(r, reviewerAdmin, http.MethodPost, "/v1/merchant-batch-tasks/BT-PAYIN-1/review", `{"action":1}`); rec.Code != http.StatusOK {
		t.Fatalf("payin review approve status = %d, body=%s", rec.Code, rec.Body.String())
	}
	if payoutStub.listProdCalls != 0 || payoutStub.upsertProdCalls != 0 || payoutStub.upsertFeeCalls != 0 || payoutStub.upsertPolicyCalls != 0 {
		t.Fatalf("payin batch must never touch PayoutRpc")
	}
	if payinStub.upsertProdCalls != 2 || payinStub.upsertFeeCalls != 2 || ledgerStub.lastUpsertPolicyReq == nil {
		t.Fatalf("expected PayinRpc + LedgerRpc calls, got prod=%d fee=%d policy=%v", payinStub.upsertProdCalls, payinStub.upsertFeeCalls, ledgerStub.lastUpsertPolicyReq)
	}
	if merchantStub.lastFinalizeBatchTaskReq == nil || len(merchantStub.lastFinalizeBatchTaskReq.ItemResults) != 2 {
		t.Fatalf("unexpected FinalizeMerchantBatchTaskReq: %+v", merchantStub.lastFinalizeBatchTaskReq)
	}
	r0 := merchantStub.lastFinalizeBatchTaskReq.ItemResults[0]
	r1 := merchantStub.lastFinalizeBatchTaskReq.ItemResults[1]
	if r0.Status != 2 || r0.BeforeConfig == "" || r0.AfterConfig == "" {
		t.Fatalf("expected merchant 101 success with snapshots, got %+v", r0)
	}
	if r1.Status != 3 || r1.FailReason == "" {
		t.Fatalf("expected merchant 102 isolated failure, got %+v", r1)
	}

	// 5. 代付批次隔离执行：PayinRpc & LedgerRpc 零增量调用
	prevPayinProd := payinStub.upsertProdCalls
	prevPayinFee := payinStub.upsertFeeCalls
	ledgerStub.lastUpsertPolicyReq = nil
	merchantStub.getBatchTaskResp = &pb.GetMerchantBatchTaskResp{
		Task: &pb.MerchantBatchTaskInfo{
			Id:               2,
			BatchNo:          "BT-PAYOUT-1",
			BizType:          2,
			ChangeFields:     "payment_method,fee_rule,payout_policy",
			MethodOpType:     1,
			Status:           1,
			OperatorId:       701,
			NewConfigPayload: `{"payment_method":{"method_code":"PIX_OUT","country_code":"BR","currency":"BRL"},"fee_rule":{"fee_scene":1,"method_code":"PIX_OUT","country_code":"BR","currency":"BRL","calc_mode":2,"fixed_fee":"2.00"},"payout_policy":{"currency":"BRL","deduct_mode":1,"balance_ratio_limit":"0.8"}}`,
		},
		Items: []*pb.MerchantBatchTaskItemInfo{
			{MerchantId: 201, MerchantNo: "M201", Status: 1},
		},
	}
	if rec := performIMReq(r, reviewerAdmin, http.MethodPost, "/v1/merchant-batch-tasks/BT-PAYOUT-1/review", `{"action":1}`); rec.Code != http.StatusOK {
		t.Fatalf("payout review approve status = %d, body=%s", rec.Code, rec.Body.String())
	}
	if payinStub.upsertProdCalls != prevPayinProd || payinStub.upsertFeeCalls != prevPayinFee || ledgerStub.lastUpsertPolicyReq != nil {
		t.Fatalf("payout batch must never touch PayinRpc or LedgerRpc")
	}
	if payoutStub.upsertProdCalls != 1 || payoutStub.upsertFeeCalls != 1 || payoutStub.upsertPolicyCalls != 1 {
		t.Fatalf("expected PayoutRpc prod/fee/policy calls, got %d/%d/%d", payoutStub.upsertProdCalls, payoutStub.upsertFeeCalls, payoutStub.upsertPolicyCalls)
	}

	// 6. 驳回批次：直接结单，不调用下游
	merchantStub.getBatchTaskResp.Task.BatchNo = "BT-REJECT-1"
	if rec := performIMReq(r, reviewerAdmin, http.MethodPost, "/v1/merchant-batch-tasks/BT-REJECT-1/review", `{"action":2,"reject_reason":"费率配置有误"}`); rec.Code != http.StatusOK {
		t.Fatalf("batch reject status = %d, body=%s", rec.Code, rec.Body.String())
	}
	if merchantStub.lastFinalizeBatchTaskReq.Action != 2 || payoutStub.upsertProdCalls != 1 {
		t.Fatalf("reject should finalize directly without calling downstream RPCs")
	}
}

func TestMerchantReferrerHandlers(t *testing.T) {
	stub := &stubMerchantRPC{}
	svcCtx := &svc.ServiceContext{
		HealthProbe: health.NewProbe("trade-admin-api-test", time.Second),
		MerchantRpc: stub,
	}
	r := router.NewRouter()
	for _, sp := range handler.BuildRouteSpecs(svcCtx) {
		h := sp.Handler
		if sp.Auth == handler.AuthPerm {
			h = adminauth.RequireAnyPermission(sp.Perms...)(h)
		}
		if err := r.Handle(sp.Method, sp.Path, h); err != nil {
			t.Fatalf("register route %s %s failed: %v", sp.Method, sp.Path, err)
		}
	}
	ac := permFinanceAdmin(88, perm.MerchantView, perm.MerchantEdit, perm.FinanceCommissionManage)

	if rec := performIMReq(r, ac, http.MethodGet, "/v1/merchants/referrers?merchant_id=12&referrer_id=34&only_active=true", ""); rec.Code != http.StatusOK {
		t.Fatalf("list referrers status = %d, body=%s", rec.Code, rec.Body.String())
	}
	if stub.lastListReferrersReq == nil || stub.lastListReferrersReq.MerchantId != 12 || stub.lastListReferrersReq.ReferrerId != 34 || !stub.lastListReferrersReq.OnlyActive {
		t.Fatalf("unexpected ListReferrersReq: %+v", stub.lastListReferrersReq)
	}

	if rec := performIMReq(r, ac, http.MethodDelete, "/v1/merchants/12/referrers/56?reason=expired", ""); rec.Code != http.StatusOK {
		t.Fatalf("unbind referrer status = %d, body=%s", rec.Code, rec.Body.String())
	}
	if stub.lastUnbindReferrerReq == nil || stub.lastUnbindReferrerReq.MerchantId != 12 || stub.lastUnbindReferrerReq.BindingId != 56 || stub.lastUnbindReferrerReq.OperatorId != 88 || stub.lastUnbindReferrerReq.Reason != "expired" {
		t.Fatalf("unexpected UnbindReferrerReq: %+v", stub.lastUnbindReferrerReq)
	}
}
