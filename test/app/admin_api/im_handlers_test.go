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
	impb "trade_go/app/im/rpc/pb"
	"trade_go/pkg/adminauth"
	"trade_go/pkg/errx"
	"trade_go/pkg/health"
)

type stubImRPC struct {
	err error

	lastListBotsReq     *impb.ListBotsReq
	lastUpsertBotReq    *impb.UpsertBotReq
	lastListGroupsReq   *impb.ListGroupsReq
	lastUpsertGroupReq  *impb.UpsertGroupReq
	lastSendMsgReq      *impb.SendMessageReq
	lastBroadcastReq    *impb.BroadcastMerchantMessageReq
	lastListTasksReq    *impb.ListMessageTasksReq
	lastListCommandsReq *impb.ListCommandLogsReq
	lastListTplsReq     *impb.ListTemplatesReq
	lastUpsertTplReq    *impb.UpsertTemplateReq
}

func (s *stubImRPC) SendMessage(_ context.Context, in *impb.SendMessageReq, _ ...grpc.CallOption) (*impb.SendMessageResp, error) {
	s.lastSendMsgReq = in
	if s.err != nil {
		return nil, s.err
	}
	return &impb.SendMessageResp{MsgNo: "IM001", Status: 2}, nil
}

func (s *stubImRPC) HandleInboundEvent(_ context.Context, _ *impb.HandleInboundEventReq, _ ...grpc.CallOption) (*impb.HandleInboundEventResp, error) {
	return &impb.HandleInboundEventResp{}, nil
}

func (s *stubImRPC) UpsertBot(_ context.Context, in *impb.UpsertBotReq, _ ...grpc.CallOption) (*impb.UpsertBotResp, error) {
	s.lastUpsertBotReq = in
	if s.err != nil {
		return nil, s.err
	}
	return &impb.UpsertBotResp{Bot: &impb.IMBotInfo{Id: 1, BotCode: in.BotCode, BotName: in.BotName, ImPlatform: in.ImPlatform, HasSecret: in.SecretPlain != ""}}, nil
}

func (s *stubImRPC) ListBots(_ context.Context, in *impb.ListBotsReq, _ ...grpc.CallOption) (*impb.ListBotsResp, error) {
	s.lastListBotsReq = in
	if s.err != nil {
		return nil, s.err
	}
	return &impb.ListBotsResp{Items: []*impb.IMBotInfo{{Id: 1, BotCode: "TG_OPS"}}}, nil
}

func (s *stubImRPC) UpsertGroup(_ context.Context, in *impb.UpsertGroupReq, _ ...grpc.CallOption) (*impb.UpsertGroupResp, error) {
	s.lastUpsertGroupReq = in
	if s.err != nil {
		return nil, s.err
	}
	return &impb.UpsertGroupResp{Group: &impb.IMGroupInfo{Id: 2, GroupCode: in.GroupCode, GroupName: in.GroupName}}, nil
}

func (s *stubImRPC) ListGroups(_ context.Context, in *impb.ListGroupsReq, _ ...grpc.CallOption) (*impb.ListGroupsResp, error) {
	s.lastListGroupsReq = in
	if s.err != nil {
		return nil, s.err
	}
	return &impb.ListGroupsResp{Total: 1, Items: []*impb.IMGroupInfo{{Id: 2, GroupCode: "MCH_1_TG"}}}, nil
}

func (s *stubImRPC) ListMessageTasks(_ context.Context, in *impb.ListMessageTasksReq, _ ...grpc.CallOption) (*impb.ListMessageTasksResp, error) {
	s.lastListTasksReq = in
	if s.err != nil {
		return nil, s.err
	}
	return &impb.ListMessageTasksResp{Total: 1}, nil
}

func (s *stubImRPC) ListCommandLogs(_ context.Context, in *impb.ListCommandLogsReq, _ ...grpc.CallOption) (*impb.ListCommandLogsResp, error) {
	s.lastListCommandsReq = in
	if s.err != nil {
		return nil, s.err
	}
	return &impb.ListCommandLogsResp{Total: 1}, nil
}

func (s *stubImRPC) BroadcastMerchantMessage(_ context.Context, in *impb.BroadcastMerchantMessageReq, _ ...grpc.CallOption) (*impb.BroadcastMerchantMessageResp, error) {
	s.lastBroadcastReq = in
	if s.err != nil {
		return nil, s.err
	}
	return &impb.BroadcastMerchantMessageResp{
		TargetGroups:      2,
		SentCount:         1,
		DeduplicatedCount: 1,
	}, nil
}

func (s *stubImRPC) ListTemplates(_ context.Context, in *impb.ListTemplatesReq, _ ...grpc.CallOption) (*impb.ListTemplatesResp, error) {
	s.lastListTplsReq = in
	if s.err != nil {
		return nil, s.err
	}
	return &impb.ListTemplatesResp{Items: []*impb.IMTemplateInfo{{Id: 1, SceneCode: "ALERT_CREATE_FAIL"}}}, nil
}

func (s *stubImRPC) UpsertTemplate(_ context.Context, in *impb.UpsertTemplateReq, _ ...grpc.CallOption) (*impb.UpsertTemplateResp, error) {
	s.lastUpsertTplReq = in
	if s.err != nil {
		return nil, s.err
	}
	return &impb.UpsertTemplateResp{Template: &impb.IMTemplateInfo{Id: 1, SceneCode: in.SceneCode, Version: 2}}, nil
}

func buildIMTestRouter(t *testing.T, stub *stubImRPC) http.Handler {
	t.Helper()
	svcCtx := &svc.ServiceContext{
		HealthProbe: health.NewProbe("trade-admin-api-test", time.Second),
		ImRpc:       stub,
	}
	r := router.NewRouter()
	specs := handler.BuildRouteSpecs(svcCtx)
	for _, sp := range specs {
		h := sp.Handler
		if sp.Auth == handler.AuthPerm {
			h = adminauth.RequireAnyPermission(sp.Perms...)(h)
		}
		if err := r.Handle(sp.Method, sp.Path, h); err != nil {
			t.Fatalf("register route %s %s failed: %v", sp.Method, sp.Path, err)
		}
	}
	return r
}

func performIMReq(rt http.Handler, ac *adminauth.AdminContext, method, target, body string) *httptest.ResponseRecorder {
	var req *http.Request
	if body == "" {
		req = httptest.NewRequest(method, target, nil)
	} else {
		req = httptest.NewRequest(method, target, bytes.NewBufferString(body))
	}
	rec := httptest.NewRecorder()
	rt.ServeHTTP(rec, req.WithContext(adminauth.WithAdminContext(req.Context(), ac)))
	return rec
}

// TestIMRouteSpecsAndPermissions 校验全部 10 条 IM 域路由的权限码声明。
func TestIMRouteSpecsAndPermissions(t *testing.T) {
	svcCtx := &svc.ServiceContext{
		HealthProbe: health.NewProbe("trade-admin-api-test", time.Second),
	}
	specs := handler.BuildRouteSpecs(svcCtx)
	if err := handler.ValidateRouteSpecs(specs); err != nil {
		t.Fatalf("ValidateRouteSpecs failed: %v", err)
	}

	got := make(map[string][]string)
	for _, sp := range specs {
		got[sp.Method+" "+sp.Path] = sp.Perms
	}

	want := map[string][]string{
		"GET /v1/im/bots":                {perm.IMView},
		"POST /v1/im/bots":               {perm.IMBotManage},
		"GET /v1/im/groups":              {perm.IMView},
		"POST /v1/im/groups":             {perm.IMGroupManage},
		"POST /v1/im/messages/send":      {perm.IMGroupManage},
		"POST /v1/im/messages/broadcast": {perm.IMGroupManage},
		"GET /v1/im/messages":            {perm.IMView},
		"GET /v1/im/commands":            {perm.IMView},
		"GET /v1/im/templates":           {perm.IMView},
		"POST /v1/im/templates":          {perm.IMTemplateManage},
	}
	for k, wantPerms := range want {
		gotPerms, ok := got[k]
		if !ok {
			t.Fatalf("missing route %s", k)
		}
		if !reflect.DeepEqual(gotPerms, wantPerms) {
			t.Fatalf("route %s perms = %v, want %v", k, gotPerms, wantPerms)
		}
	}
}

// TestIMHandlersParamForwardingAuthAndErrorMapping 验证 IM 路由参数透传、操作员注入、403 鉴权拦截及错误码映射。
func TestIMHandlersParamForwardingAuthAndErrorMapping(t *testing.T) {
	stub := &stubImRPC{}
	rt := buildIMTestRouter(t, stub)

	superAdmin := superFinanceAdmin(901)
	viewOnly := permFinanceAdmin(902, perm.IMView)

	if rec := performIMReq(rt, superAdmin, http.MethodPost, "/v1/im/messages/broadcast",
		`{"merchant_ids":[10,11],"group_ids":[3],"title":"系统通知","content":"今晚升级","remark":"OpsNote","severity":2}`); rec.Code != http.StatusOK {
		t.Fatalf("POST /v1/im/messages/broadcast status = %d, body=%s", rec.Code, rec.Body.String())
	}
	if stub.lastBroadcastReq == nil ||
		!reflect.DeepEqual(stub.lastBroadcastReq.MerchantIds, []uint64{10, 11}) ||
		!reflect.DeepEqual(stub.lastBroadcastReq.GroupIds, []uint64{3}) ||
		stub.lastBroadcastReq.Title != "系统通知" ||
		stub.lastBroadcastReq.Content != "今晚升级" ||
		stub.lastBroadcastReq.Remark != "OpsNote" ||
		stub.lastBroadcastReq.Severity != 2 ||
		stub.lastBroadcastReq.OperatorId != 901 {
		t.Fatalf("unexpected BroadcastMerchantMessageReq: %+v", stub.lastBroadcastReq)
	}

	if rec := performIMReq(rt, viewOnly, http.MethodGet, "/v1/im/messages?page=2&page_size=30&group_id=5&biz_ref_no=BC:901&status=2&scene_code=MERCHANT_BROADCAST", ""); rec.Code != http.StatusOK {
		t.Fatalf("GET /v1/im/messages status = %d", rec.Code)
	}
	if stub.lastListTasksReq == nil || stub.lastListTasksReq.Page != 2 || stub.lastListTasksReq.PageSize != 30 ||
		stub.lastListTasksReq.GroupId != 5 || stub.lastListTasksReq.BizRefNo != "BC:901" ||
		stub.lastListTasksReq.Status != 2 || stub.lastListTasksReq.SceneCode != "MERCHANT_BROADCAST" {
		t.Fatalf("unexpected ListMessageTasksReq: %+v", stub.lastListTasksReq)
	}

	if rec := performIMReq(rt, viewOnly, http.MethodGet, "/v1/im/templates?scene_code=ALERT_CREATE_FAIL&im_platform=0&locale=zh-CN&status=1", ""); rec.Code != http.StatusOK {
		t.Fatalf("GET /v1/im/templates status = %d", rec.Code)
	}
	if stub.lastListTplsReq == nil || !stub.lastListTplsReq.FilterPlatform || stub.lastListTplsReq.ImPlatform != 0 ||
		stub.lastListTplsReq.SceneCode != "ALERT_CREATE_FAIL" || stub.lastListTplsReq.Locale != "zh-CN" || stub.lastListTplsReq.Status != 1 {
		t.Fatalf("unexpected ListTemplatesReq: %+v", stub.lastListTplsReq)
	}

	if rec := performIMReq(rt, superAdmin, http.MethodPost, "/v1/im/templates",
		`{"scene_code":"MERCHANT_BROADCAST","im_platform":1,"locale":"zh-CN","title_tpl":"通知","body_tpl":"{{.content}}","status":1}`); rec.Code != http.StatusOK {
		t.Fatalf("POST /v1/im/templates status = %d", rec.Code)
	}
	if stub.lastUpsertTplReq == nil || stub.lastUpsertTplReq.SceneCode != "MERCHANT_BROADCAST" ||
		stub.lastUpsertTplReq.ImPlatform != 1 || stub.lastUpsertTplReq.OperatorId != 901 {
		t.Fatalf("unexpected UpsertTemplateReq: %+v", stub.lastUpsertTplReq)
	}

	// 仅 im.view 无权操作 bots / groups / broadcast / templates 写入接口（403）
	for _, tc := range []struct {
		path string
		body string
	}{
		{"/v1/im/bots", `{"bot_code":"B1"}`},
		{"/v1/im/groups", `{"group_code":"G1"}`},
		{"/v1/im/messages/broadcast", `{"merchant_ids":[1],"content":"hi"}`},
		{"/v1/im/templates", `{"scene_code":"S1","title_tpl":"T","body_tpl":"B"}`},
	} {
		if rec := performIMReq(rt, viewOnly, http.MethodPost, tc.path, tc.body); rec.Code != http.StatusForbidden {
			t.Fatalf("viewOnly POST %s code = %d, want 403", tc.path, rec.Code)
		}
	}

	// gRPC 错误映射验证
	for _, tc := range []struct {
		grpcErr  error
		wantHTTP int
		wantCode string
	}{
		{status.Error(codes.InvalidArgument, "bad arg"), http.StatusBadRequest, errx.CodeBadRequest},
		{status.Error(codes.NotFound, "no enabled group"), http.StatusNotFound, errx.CodeNotFound},
		{status.Error(codes.Unavailable, "tg down"), http.StatusBadGateway, "UPSTREAM_UNAVAILABLE"},
	} {
		stub.err = tc.grpcErr
		rec := performIMReq(rt, superAdmin, http.MethodPost, "/v1/im/messages/broadcast", `{"merchant_ids":[1],"content":"hi"}`)
		if rec.Code != tc.wantHTTP {
			t.Fatalf("err %v -> status %d, want %d, body=%s", tc.grpcErr, rec.Code, tc.wantHTTP, rec.Body.String())
		}
		var errBody errx.ResponseBody
		if err := json.Unmarshal(rec.Body.Bytes(), &errBody); err != nil {
			t.Fatalf("unmarshal errBody failed: %v", err)
		}
		if errBody.Code != tc.wantCode {
			t.Fatalf("err %v -> code %q, want %q", tc.grpcErr, errBody.Code, tc.wantCode)
		}
	}
}
