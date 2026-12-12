package adminapi_test

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/zeromicro/go-zero/rest/router"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/admin_api/handler"
	"trade_go/app/admin_api/svc"
	"trade_go/app/notify/rpc/notify"
	notifypb "trade_go/app/notify/rpc/pb"
	"trade_go/app/payin/rpc/payin"
	payinpb "trade_go/app/payin/rpc/pb"
	"trade_go/app/payout/rpc/payout"
	payoutpb "trade_go/app/payout/rpc/pb"
	"trade_go/pkg/adminauth"
	"trade_go/pkg/health"
)

type stubTradePayinRPC struct {
	payin.Payin
	lastListReq       *payinpb.ListPayinOrdersReq
	lastSyncRefundReq *payinpb.SyncPayinRefundReq
	lastCaptureReq    *payinpb.CapturePayinOrderReq
	lastVoidReq       *payinpb.VoidPayinOrderReq
}

func (s *stubTradePayinRPC) CapturePayinOrder(_ context.Context, in *payinpb.CapturePayinOrderReq, _ ...grpc.CallOption) (*payinpb.CapturePayinOrderResp, error) {
	s.lastCaptureReq = in
	return &payinpb.CapturePayinOrderResp{
		Captured:       true,
		CapturedAmount: in.CaptureAmount,
		Order:          &payinpb.PayinOrderInfo{OrderNo: in.OrderNo, Status: 4, TradeMode: 2},
	}, nil
}

func (s *stubTradePayinRPC) VoidPayinOrder(_ context.Context, in *payinpb.VoidPayinOrderReq, _ ...grpc.CallOption) (*payinpb.VoidPayinOrderResp, error) {
	s.lastVoidReq = in
	return &payinpb.VoidPayinOrderResp{
		Voided: true,
		Order:  &payinpb.PayinOrderInfo{OrderNo: in.OrderNo, Status: 8, TradeMode: 2},
	}, nil
}

func (s *stubTradePayinRPC) SyncPayinRefund(_ context.Context, in *payinpb.SyncPayinRefundReq, _ ...grpc.CallOption) (*payinpb.SyncPayinRefundResp, error) {
	s.lastSyncRefundReq = in
	return &payinpb.SyncPayinRefundResp{Transitioned: true, Refund: &payinpb.PayinRefundInfo{RefundNo: in.RefundNo, Status: 3}}, nil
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

type stubTradePayoutRPC struct {
	payout.Payout
	err                   error
	lastApproveConfirmReq *payoutpb.ApproveConfirmReq
	lastPartialRefundReq  *payoutpb.ProcessPartialRefundReq
	lastListReq           *payoutpb.ListPayoutOrdersReq
	lastReceiptReq        *payoutpb.GetPayoutReceiptReq
	lastListBatchesReq    *payoutpb.ListPayoutBatchesReq
	lastCreateBatchReq    *payoutpb.CreatePayoutBatchReq
	lastGetBatchReq       *payoutpb.GetPayoutBatchReq
	lastOperateBatchReq   *payoutpb.OperatePayoutBatchReq
	lastRemindReq         *payoutpb.RemindPayoutConfirmReq
	lastReleaseBurstReq   *payoutpb.ReleaseBurstHoldReq
	lastUpdateFailReq     *payoutpb.UpdatePayoutCreateFailReq
}

func (s *stubTradePayoutRPC) ListPayoutBatches(_ context.Context, in *payoutpb.ListPayoutBatchesReq, _ ...grpc.CallOption) (*payoutpb.ListPayoutBatchesResp, error) {
	s.lastListBatchesReq = in
	return &payoutpb.ListPayoutBatchesResp{Total: 1, Items: []*payoutpb.PayoutBatchInfo{{BatchNo: "PB2612120001"}}}, nil
}

func (s *stubTradePayoutRPC) CreatePayoutBatch(_ context.Context, in *payoutpb.CreatePayoutBatchReq, _ ...grpc.CallOption) (*payoutpb.CreatePayoutBatchResp, error) {
	s.lastCreateBatchReq = in
	return &payoutpb.CreatePayoutBatchResp{Batch: &payoutpb.PayoutBatchInfo{BatchNo: "PB2612120001"}, AcceptedCount: int64(len(in.Items))}, nil
}

func (s *stubTradePayoutRPC) GetPayoutBatch(_ context.Context, in *payoutpb.GetPayoutBatchReq, _ ...grpc.CallOption) (*payoutpb.GetPayoutBatchResp, error) {
	s.lastGetBatchReq = in
	return &payoutpb.GetPayoutBatchResp{Batch: &payoutpb.PayoutBatchInfo{BatchNo: in.BatchNo}}, nil
}

func (s *stubTradePayoutRPC) OperatePayoutBatch(_ context.Context, in *payoutpb.OperatePayoutBatchReq, _ ...grpc.CallOption) (*payoutpb.OperatePayoutBatchResp, error) {
	s.lastOperateBatchReq = in
	return &payoutpb.OperatePayoutBatchResp{Batch: &payoutpb.PayoutBatchInfo{BatchNo: in.BatchNo, Status: 3}}, nil
}

func (s *stubTradePayoutRPC) RemindPayoutConfirm(_ context.Context, in *payoutpb.RemindPayoutConfirmReq, _ ...grpc.CallOption) (*payoutpb.RemindPayoutConfirmResp, error) {
	s.lastRemindReq = in
	return &payoutpb.RemindPayoutConfirmResp{Confirm: &payoutpb.PayoutConfirmInfo{ConfirmNo: in.ConfirmNo, RemindCount: 1}}, nil
}

func (s *stubTradePayoutRPC) ReleaseBurstHold(_ context.Context, in *payoutpb.ReleaseBurstHoldReq, _ ...grpc.CallOption) (*payoutpb.ReleaseBurstHoldResp, error) {
	s.lastReleaseBurstReq = in
	return &payoutpb.ReleaseBurstHoldResp{Policy: &payoutpb.PayoutMerchantPolicyInfo{Id: in.PolicyId}}, nil
}

func (s *stubTradePayoutRPC) UpdatePayoutCreateFail(_ context.Context, in *payoutpb.UpdatePayoutCreateFailReq, _ ...grpc.CallOption) (*payoutpb.UpdatePayoutCreateFailResp, error) {
	s.lastUpdateFailReq = in
	return &payoutpb.UpdatePayoutCreateFailResp{Item: &payoutpb.PayoutCreateFailInfo{FailNo: in.FailNo, HandleStatus: in.HandleStatus}}, nil
}

func (s *stubTradePayoutRPC) ListPayoutOrders(_ context.Context, in *payoutpb.ListPayoutOrdersReq, _ ...grpc.CallOption) (*payoutpb.ListPayoutOrdersResp, error) {
	s.lastListReq = in
	return &payoutpb.ListPayoutOrdersResp{Total: 0}, nil
}

func (s *stubTradePayoutRPC) GetPayoutReceipt(_ context.Context, in *payoutpb.GetPayoutReceiptReq, _ ...grpc.CallOption) (*payoutpb.GetPayoutReceiptResp, error) {
	s.lastReceiptReq = in
	return &payoutpb.GetPayoutReceiptResp{OrderNo: in.OrderNo, ReceiptType: "URL", ReceiptUrl: "https://receipt.example.com/1"}, nil
}

type stubTradeNotifyRPC struct {
	notify.Notify
	lastResendReq *notifypb.ResendWebhookReq
}

func (s *stubTradeNotifyRPC) ResendWebhook(_ context.Context, in *notifypb.ResendWebhookReq, _ ...grpc.CallOption) (*notifypb.ResendWebhookResp, error) {
	s.lastResendReq = in
	return &notifypb.ResendWebhookResp{Accepted: true, NotifyNo: "NI2612120001"}, nil
}

func (s *stubTradePayoutRPC) ApproveConfirm(_ context.Context, in *payoutpb.ApproveConfirmReq, _ ...grpc.CallOption) (*payoutpb.ApproveConfirmResp, error) {
	s.lastApproveConfirmReq = in
	if s.err != nil {
		return nil, s.err
	}
	return &payoutpb.ApproveConfirmResp{ConfirmStatus: 2, OrderStatus: 2}, nil
}

func (s *stubTradePayoutRPC) ProcessPartialRefund(_ context.Context, in *payoutpb.ProcessPartialRefundReq, _ ...grpc.CallOption) (*payoutpb.ProcessPartialRefundResp, error) {
	s.lastPartialRefundReq = in
	if s.err != nil {
		return nil, s.err
	}
	return &payoutpb.ProcessPartialRefundResp{RefundNo: "PR001", Status: 2, RefundedAmount: "35.00"}, nil
}

// TestPayoutConfirmApproverSpoofingBlockedAndPartialRefundMapping 验证：
// 1. POST /v1/payout/confirms/approve 必须无条件以管理员登录名覆盖客户端传入的 confirmed_by，彻底堵死白名单绕过；
// 2. POST /v1/payout/partial-refunds/process 正确注入操作员 ID、透传 action 并将 gRPC 权限错误映射为 403。
func TestPayoutConfirmApproverSpoofingBlockedAndPartialRefundMapping(t *testing.T) {
	stub := &stubTradePayoutRPC{}
	svcCtx := &svc.ServiceContext{
		HealthProbe: health.NewProbe("trade-admin-api-test", time.Second),
		PayoutRpc:   stub,
	}
	rt := router.NewRouter()
	for _, sp := range handler.BuildRouteSpecs(svcCtx) {
		if err := rt.Handle(sp.Method, sp.Path, sp.Handler); err != nil {
			t.Fatalf("handle %s %s: %v", sp.Method, sp.Path, err)
		}
	}

	adminCtx := &adminauth.AdminContext{
		BizDomain: "acquiring",
		AccountID: 7002,
		LoginName: "ops_bob",
		IsSuper:   true,
	}

	// 1. 客户端恶意伪造 confirmed_by = "ops_superadmin"，服务端必须强制覆写为真实登录名 "ops_bob"
	req := httptest.NewRequest(
		http.MethodPost,
		"/v1/payout/confirms/approve",
		bytes.NewBufferString(`{"confirm_no":"CF001","order_no":"PO001","approved":true,"confirmed_by":"ops_superadmin"}`),
	)
	rec := httptest.NewRecorder()
	rt.ServeHTTP(rec, req.WithContext(adminauth.WithAdminContext(req.Context(), adminCtx)))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d body=%s", rec.Code, rec.Body.String())
	}
	if stub.lastApproveConfirmReq == nil {
		t.Fatal("expected ApproveConfirm to be called")
	}
	if stub.lastApproveConfirmReq.ConfirmedBy != "ops_bob" {
		t.Fatalf("spoofed confirmed_by was not overwritten! got %q want ops_bob", stub.lastApproveConfirmReq.ConfirmedBy)
	}
	if stub.lastApproveConfirmReq.OperatorId != 7002 || stub.lastApproveConfirmReq.SourceChannel != 1 {
		t.Fatalf("expected operator_id=7002 source_channel=1, got %+v", stub.lastApproveConfirmReq)
	}

	// 2. 部分退回双人复核透传 action 并正确映射 PermissionDenied -> 403
	req2 := httptest.NewRequest(
		http.MethodPost,
		"/v1/payout/partial-refunds/process",
		bytes.NewBufferString(`{"order_no":"PO001","refund_no":"PR001","action":"approve","upstream_verify_note":"RET-001"}`),
	)
	rec2 := httptest.NewRecorder()
	rt.ServeHTTP(rec2, req2.WithContext(adminauth.WithAdminContext(req2.Context(), adminCtx)))
	if rec2.Code != http.StatusOK || stub.lastPartialRefundReq == nil || stub.lastPartialRefundReq.Action != "approve" || stub.lastPartialRefundReq.OperatorId != 7002 {
		t.Fatalf("partial refund process failed: code=%d req=%+v", rec2.Code, stub.lastPartialRefundReq)
	}

	stub.err = status.Error(codes.PermissionDenied, "maker-checker violation")
	req3 := httptest.NewRequest(
		http.MethodPost,
		"/v1/payout/partial-refunds/process",
		bytes.NewBufferString(`{"order_no":"PO001","refund_no":"PR001","action":"approve"}`),
	)
	rec3 := httptest.NewRecorder()
	rt.ServeHTTP(rec3, req3.WithContext(adminauth.WithAdminContext(req3.Context(), adminCtx)))
	if rec3.Code != http.StatusForbidden {
		t.Fatalf("expected 403 Forbidden for maker-checker violation, got %d body=%s", rec3.Code, rec3.Body.String())
	}
}

// TestP1ATradeRoutesForwarding 验证 P1-A 新增/扩展路由：
// 1. GET /v1/payout/orders 全量独立多维参数透传（含 notify_status=0 -> HasNotifyStatus=true）；
// 2. GET /v1/payout/orders/:order_no/receipt 电子回执透传；
// 3. POST /v1/payin/refunds/:refund_no/sync 退款主动查单；
// 4. POST /v1/notify/resend 支持按 order_no + biz_domain 补发商户回调。
func TestP1ATradeRoutesForwarding(t *testing.T) {
	payinStub := &stubTradePayinRPC{}
	payoutStub := &stubTradePayoutRPC{}
	notifyStub := &stubTradeNotifyRPC{}
	svcCtx := &svc.ServiceContext{
		HealthProbe: health.NewProbe("trade-admin-api-test", time.Second),
		PayinRpc:    payinStub,
		PayoutRpc:   payoutStub,
		NotifyRpc:   notifyStub,
	}
	rt := router.NewRouter()
	for _, sp := range handler.BuildRouteSpecs(svcCtx) {
		if err := rt.Handle(sp.Method, sp.Path, sp.Handler); err != nil {
			t.Fatalf("handle %s %s: %v", sp.Method, sp.Path, err)
		}
	}
	adminCtx := &adminauth.AdminContext{BizDomain: "acquiring", AccountID: 8001, LoginName: "ops_lead", IsSuper: true}

	// 1. 代付多维独立查询
	req1 := httptest.NewRequest(
		http.MethodGet,
		"/v1/payout/orders?merchant_order_no=MPO1&channel_order_no=CHPO1&batch_no=BT1&account_code=MID1&method_code=PIX&deduct_mode=2&notify_status=0&member_id=U1&platform_user_no=EU1&payee_name=Alice&payee_account=1234&statuses=3,8&start_time=2026-12-01&end_time=2026-12-12",
		nil,
	)
	rec1 := httptest.NewRecorder()
	rt.ServeHTTP(rec1, req1.WithContext(adminauth.WithAdminContext(req1.Context(), adminCtx)))
	if rec1.Code != http.StatusOK {
		t.Fatalf("GET /v1/payout/orders status=%d body=%s", rec1.Code, rec1.Body.String())
	}
	got := payoutStub.lastListReq
	if got == nil || got.MerchantOrderNo != "MPO1" || got.ChannelOrderNo != "CHPO1" || got.BatchNo != "BT1" ||
		got.AccountCode != "MID1" || got.MethodCode != "PIX" || got.DeductMode != 2 ||
		!got.HasNotifyStatus || got.NotifyStatus != 0 || got.MemberId != "U1" || got.PlatformUserNo != "EU1" ||
		got.PayeeName != "Alice" || got.PayeeAccount != "1234" || len(got.Statuses) != 2 {
		t.Fatalf("unexpected payout list forwarding: %+v", got)
	}

	// 2. 代付电子回执单
	req2 := httptest.NewRequest(http.MethodGet, "/v1/payout/orders/PO2612120001/receipt?format=PDF&lang=en", nil)
	rec2 := httptest.NewRecorder()
	rt.ServeHTTP(rec2, req2.WithContext(adminauth.WithAdminContext(req2.Context(), adminCtx)))
	if rec2.Code != http.StatusOK || payoutStub.lastReceiptReq == nil || payoutStub.lastReceiptReq.OrderNo != "PO2612120001" || payoutStub.lastReceiptReq.Format != "PDF" {
		t.Fatalf("GET /v1/payout/orders/:order_no/receipt failed: status=%d req=%+v", rec2.Code, payoutStub.lastReceiptReq)
	}

	// 3. 退款主动查单
	req3 := httptest.NewRequest(http.MethodPost, "/v1/payin/refunds/RF2612120001/sync", nil)
	rec3 := httptest.NewRecorder()
	rt.ServeHTTP(rec3, req3.WithContext(adminauth.WithAdminContext(req3.Context(), adminCtx)))
	if rec3.Code != http.StatusOK || payinStub.lastSyncRefundReq == nil || payinStub.lastSyncRefundReq.RefundNo != "RF2612120001" {
		t.Fatalf("POST /v1/payin/refunds/:refund_no/sync failed: status=%d req=%+v", rec3.Code, payinStub.lastSyncRefundReq)
	}

	// 4. 按订单号补发商户回调
	req4 := httptest.NewRequest(http.MethodPost, "/v1/notify/resend", bytes.NewBufferString(`{"order_no":"PI2612120001","biz_domain":"payin"}`))
	rec4 := httptest.NewRecorder()
	rt.ServeHTTP(rec4, req4.WithContext(adminauth.WithAdminContext(req4.Context(), adminCtx)))
	if rec4.Code != http.StatusOK || notifyStub.lastResendReq == nil || notifyStub.lastResendReq.OrderNo != "PI2612120001" || notifyStub.lastResendReq.BizDomain != "payin" {
		t.Fatalf("POST /v1/notify/resend by order_no failed: status=%d req=%+v", rec4.Code, notifyStub.lastResendReq)
	}

	// 5. P1-C 国际卡预授权请款与撤销路由转发
	req5 := httptest.NewRequest(http.MethodPost, "/v1/payin/orders/PI2612129001/capture", bytes.NewBufferString(`{"capture_amount":"65.50","remark":"partial capture"}`))
	rec5 := httptest.NewRecorder()
	rt.ServeHTTP(rec5, req5.WithContext(adminauth.WithAdminContext(req5.Context(), adminCtx)))
	if rec5.Code != http.StatusOK || payinStub.lastCaptureReq == nil || payinStub.lastCaptureReq.OrderNo != "PI2612129001" || payinStub.lastCaptureReq.CaptureAmount != "65.50" || payinStub.lastCaptureReq.OperatorId != 8001 {
		t.Fatalf("POST /v1/payin/orders/:order_no/capture failed: status=%d req=%+v", rec5.Code, payinStub.lastCaptureReq)
	}

	req6 := httptest.NewRequest(http.MethodPost, "/v1/payin/orders/PI2612129002/void", bytes.NewBufferString(`{"reason":"customer cancelled"}`))
	rec6 := httptest.NewRecorder()
	rt.ServeHTTP(rec6, req6.WithContext(adminauth.WithAdminContext(req6.Context(), adminCtx)))
	if rec6.Code != http.StatusOK || payinStub.lastVoidReq == nil || payinStub.lastVoidReq.OrderNo != "PI2612129002" || payinStub.lastVoidReq.Reason != "customer cancelled" || payinStub.lastVoidReq.OperatorId != 8001 {
		t.Fatalf("POST /v1/payin/orders/:order_no/void failed: status=%d req=%+v", rec6.Code, payinStub.lastVoidReq)
	}

	// 6. P1-D 批量代付、手动催办、突发解除与失败跟进路由验证
	req7 := httptest.NewRequest(http.MethodGet, "/v1/payout/batches?batch_no=PB2612120001&currency=USD&status=3", nil)
	rec7 := httptest.NewRecorder()
	rt.ServeHTTP(rec7, req7.WithContext(adminauth.WithAdminContext(req7.Context(), adminCtx)))
	if rec7.Code != http.StatusOK || payoutStub.lastListBatchesReq == nil || payoutStub.lastListBatchesReq.BatchNo != "PB2612120001" {
		t.Fatalf("GET /v1/payout/batches failed: status=%d req=%+v", rec7.Code, payoutStub.lastListBatchesReq)
	}

	req8 := httptest.NewRequest(http.MethodPost, "/v1/payout/batches", bytes.NewBufferString(`{"merchant_id":1001,"currency":"USD","auto_execute":true,"items":[{"method_code":"PIX","apply_amount":"50.00","account_no":"a@b.com","account_name":"Alice"}]}`))
	rec8 := httptest.NewRecorder()
	rt.ServeHTTP(rec8, req8.WithContext(adminauth.WithAdminContext(req8.Context(), adminCtx)))
	if rec8.Code != http.StatusOK || payoutStub.lastCreateBatchReq == nil || len(payoutStub.lastCreateBatchReq.Items) != 1 || payoutStub.lastCreateBatchReq.OperatorId != 8001 {
		t.Fatalf("POST /v1/payout/batches failed: status=%d req=%+v", rec8.Code, payoutStub.lastCreateBatchReq)
	}

	req9 := httptest.NewRequest(http.MethodGet, "/v1/payout/batches/PB2612120001?page=1&page_size=20", nil)
	rec9 := httptest.NewRecorder()
	rt.ServeHTTP(rec9, req9.WithContext(adminauth.WithAdminContext(req9.Context(), adminCtx)))
	if rec9.Code != http.StatusOK || payoutStub.lastGetBatchReq == nil || payoutStub.lastGetBatchReq.BatchNo != "PB2612120001" {
		t.Fatalf("GET /v1/payout/batches/:batch_no failed: status=%d", rec9.Code)
	}

	req10 := httptest.NewRequest(http.MethodPost, "/v1/payout/batches/PB2612120001/operate", bytes.NewBufferString(`{"action":"approve","reason":"ok"}`))
	rec10 := httptest.NewRecorder()
	rt.ServeHTTP(rec10, req10.WithContext(adminauth.WithAdminContext(req10.Context(), adminCtx)))
	if rec10.Code != http.StatusOK || payoutStub.lastOperateBatchReq == nil || payoutStub.lastOperateBatchReq.Action != "approve" {
		t.Fatalf("POST /v1/payout/batches/:batch_no/operate failed: status=%d", rec10.Code)
	}

	req11 := httptest.NewRequest(http.MethodPost, "/v1/payout/confirms/CF2612120001/remind", bytes.NewBufferString(`{"note":"urgent"}`))
	rec11 := httptest.NewRecorder()
	rt.ServeHTTP(rec11, req11.WithContext(adminauth.WithAdminContext(req11.Context(), adminCtx)))
	if rec11.Code != http.StatusOK || payoutStub.lastRemindReq == nil || payoutStub.lastRemindReq.ConfirmNo != "CF2612120001" {
		t.Fatalf("POST /v1/payout/confirms/:confirm_no/remind failed: status=%d", rec11.Code)
	}

	req12 := httptest.NewRequest(http.MethodPost, "/v1/payout/policies/42/release-burst", bytes.NewBufferString(`{"reason":"verified normal traffic"}`))
	rec12 := httptest.NewRecorder()
	rt.ServeHTTP(rec12, req12.WithContext(adminauth.WithAdminContext(req12.Context(), adminCtx)))
	if rec12.Code != http.StatusOK || payoutStub.lastReleaseBurstReq == nil || payoutStub.lastReleaseBurstReq.PolicyId != 42 {
		t.Fatalf("POST /v1/payout/policies/:id/release-burst failed: status=%d", rec12.Code)
	}

	req13 := httptest.NewRequest(http.MethodPut, "/v1/payout/create-fails/CF_FAIL_01", bytes.NewBufferString(`{"handle_status":2,"handle_remark":"fixed"}`))
	rec13 := httptest.NewRecorder()
	rt.ServeHTTP(rec13, req13.WithContext(adminauth.WithAdminContext(req13.Context(), adminCtx)))
	if rec13.Code != http.StatusOK || payoutStub.lastUpdateFailReq == nil || payoutStub.lastUpdateFailReq.FailNo != "CF_FAIL_01" || payoutStub.lastUpdateFailReq.HandleStatus != 2 {
		t.Fatalf("PUT /v1/payout/create-fails/:fail_no failed: status=%d", rec13.Code)
	}
}
