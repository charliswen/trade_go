package adminapi_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/zeromicro/go-zero/rest/router"
	"google.golang.org/grpc"

	"trade_go/app/admin_api/handler"
	"trade_go/app/admin_api/svc"
	"trade_go/app/payin/rpc/payin"
	payinpb "trade_go/app/payin/rpc/pb"
	"trade_go/pkg/adminauth"
	"trade_go/pkg/health"
)

type stubTradePayinRPC struct {
	payin.Payin
	lastListReq *payinpb.ListPayinOrdersReq
}

func (s *stubTradePayinRPC) ListPayinOrders(_ context.Context, in *payinpb.ListPayinOrdersReq, _ ...grpc.CallOption) (*payinpb.ListPayinOrdersResp, error) {
	s.lastListReq = in
	return &payinpb.ListPayinOrdersResp{
		Total: 1,
		Items: []*payinpb.PayinOrderInfo{
			{
				OrderNo:        "PI2612120001",
				MemberId:       in.MemberId,
				PlatformUserNo: in.PlatformUserNo,
				ClientIp:       in.ClientIp,
			},
		},
	}, nil
}

// TestPayinOrdersListFiltersForwarding 验证 GET /v1/payin/orders 将商户用户编号（member_id）、
// 平台统一用户编号（platform_user_no）与付款人 IP（client_ip）作为独立参数原样透传给 payin_rpc。
func TestPayinOrdersListFiltersForwarding(t *testing.T) {
	stub := &stubTradePayinRPC{}
	svcCtx := &svc.ServiceContext{
		HealthProbe: health.NewProbe("trade-admin-api-test", time.Second),
		PayinRpc:    stub,
	}
	rt := router.NewRouter()
	for _, sp := range handler.BuildRouteSpecs(svcCtx) {
		if err := rt.Handle(sp.Method, sp.Path, sp.Handler); err != nil {
			t.Fatalf("handle %s %s: %v", sp.Method, sp.Path, err)
		}
	}

	req := httptest.NewRequest(
		http.MethodGet,
		"/v1/payin/orders?page=1&page_size=20&member_id=M_USER_888&platform_user_no=EU261212000088&client_ip=203.0.113.10",
		nil,
	)
	ctx := adminauth.WithAdminContext(req.Context(), &adminauth.AdminContext{
		BizDomain: "acquiring",
		AccountID: 9001,
		LoginName: "ops_admin",
		IsSuper:   true,
	})
	rec := httptest.NewRecorder()
	rt.ServeHTTP(rec, req.WithContext(ctx))

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d body=%s", rec.Code, rec.Body.String())
	}
	if stub.lastListReq == nil {
		t.Fatal("expected payin_rpc.ListPayinOrders to be called")
	}
	if stub.lastListReq.MemberId != "M_USER_888" {
		t.Fatalf("expected member_id=M_USER_888, got %q", stub.lastListReq.MemberId)
	}
	if stub.lastListReq.PlatformUserNo != "EU261212000088" {
		t.Fatalf("expected platform_user_no=EU261212000088, got %q", stub.lastListReq.PlatformUserNo)
	}
	if stub.lastListReq.ClientIp != "203.0.113.10" {
		t.Fatalf("expected client_ip=203.0.113.10, got %q", stub.lastListReq.ClientIp)
	}
}
