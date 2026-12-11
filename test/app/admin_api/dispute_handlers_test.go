package adminapi_test

import (
	"bytes"
	"context"
	"encoding/json"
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
	"trade_go/app/payin/rpc/payin"
	payinpb "trade_go/app/payin/rpc/pb"
	"trade_go/pkg/adminauth"
	"trade_go/pkg/health"
)

type stubDisputePayinRPC struct {
	payin.Payin
	failOrderNo       string
	lastListPreReq    *payinpb.ListPayinPreDisputesReq
	lastHandlePreReq  *payinpb.HandlePayinPreDisputeReq
	lastListDispReq   *payinpb.ListPayinDisputesReq
	lastHandleDispReq *payinpb.HandlePayinDisputeReq
	lastTimelineReq   *payinpb.ListPayinCaseTimelinesReq
	refundCalls       int
	preCreateCalls    int
	dispCreateCalls   int
}

func (s *stubDisputePayinRPC) CreateRefund(_ context.Context, in *payinpb.CreateRefundReq, _ ...grpc.CallOption) (*payinpb.CreateRefundResp, error) {
	s.refundCalls++
	if in.OrderNo == s.failOrderNo {
		return nil, status.Error(codes.FailedPrecondition, "refund_amount exceeds remaining refundable")
	}
	return &payinpb.CreateRefundResp{RefundNo: "RF2612110001", Status: 3, DeductStatus: 3}, nil
}

func (s *stubDisputePayinRPC) ListPayinPreDisputes(_ context.Context, in *payinpb.ListPayinPreDisputesReq, _ ...grpc.CallOption) (*payinpb.ListPayinPreDisputesResp, error) {
	s.lastListPreReq = in
	return &payinpb.ListPayinPreDisputesResp{
		Total: 1,
		Items: []*payinpb.PayinPreDisputeInfo{{PreDisputeNo: "PD2612110001", OrderNo: "PI2612110001", Status: 1}},
	}, nil
}

func (s *stubDisputePayinRPC) CreatePayinPreDispute(_ context.Context, in *payinpb.CreatePayinPreDisputeReq, _ ...grpc.CallOption) (*payinpb.CreatePayinPreDisputeResp, error) {
	s.preCreateCalls++
	if in.OrderNo == s.failOrderNo {
		return nil, status.Error(codes.InvalidArgument, "channel_code is required")
	}
	return &payinpb.CreatePayinPreDisputeResp{
		Item: &payinpb.PayinPreDisputeInfo{PreDisputeNo: "PD2612110002", OrderNo: in.OrderNo, Status: 1},
	}, nil
}

func (s *stubDisputePayinRPC) HandlePayinPreDispute(_ context.Context, in *payinpb.HandlePayinPreDisputeReq, _ ...grpc.CallOption) (*payinpb.HandlePayinPreDisputeResp, error) {
	s.lastHandlePreReq = in
	return &payinpb.HandlePayinPreDisputeResp{
		Item:               &payinpb.PayinPreDisputeInfo{PreDisputeNo: in.PreDisputeNo, Status: 5, ConvertedDisputeNo: "CB2612110001"},
		ConvertedDisputeNo: "CB2612110001",
	}, nil
}

func (s *stubDisputePayinRPC) ListPayinDisputes(_ context.Context, in *payinpb.ListPayinDisputesReq, _ ...grpc.CallOption) (*payinpb.ListPayinDisputesResp, error) {
	s.lastListDispReq = in
	return &payinpb.ListPayinDisputesResp{
		Total: 1,
		Items: []*payinpb.PayinDisputeInfo{{DisputeNo: "CB2612110001", OrderNo: "PI2612110001", IsAfterRefund: true}},
	}, nil
}

func (s *stubDisputePayinRPC) CreatePayinDispute(_ context.Context, in *payinpb.CreatePayinDisputeReq, _ ...grpc.CallOption) (*payinpb.CreatePayinDisputeResp, error) {
	s.dispCreateCalls++
	if in.OrderNo == s.failOrderNo {
		return nil, status.Error(codes.InvalidArgument, "invalid dispute_amount")
	}
	return &payinpb.CreatePayinDisputeResp{
		Item: &payinpb.PayinDisputeInfo{DisputeNo: "CB2612110002", OrderNo: in.OrderNo, Status: 1},
	}, nil
}

func (s *stubDisputePayinRPC) HandlePayinDispute(_ context.Context, in *payinpb.HandlePayinDisputeReq, _ ...grpc.CallOption) (*payinpb.HandlePayinDisputeResp, error) {
	s.lastHandleDispReq = in
	return &payinpb.HandlePayinDisputeResp{
		Item: &payinpb.PayinDisputeInfo{DisputeNo: in.DisputeNo, Status: 2, EvidenceStatus: 2},
	}, nil
}

func (s *stubDisputePayinRPC) ListPayinCaseTimelines(_ context.Context, in *payinpb.ListPayinCaseTimelinesReq, _ ...grpc.CallOption) (*payinpb.ListPayinCaseTimelinesResp, error) {
	s.lastTimelineReq = in
	return &payinpb.ListPayinCaseTimelinesResp{
		Total: 1,
		Items: []*payinpb.PayinCaseTimelineInfo{{CaseType: in.CaseType, CaseNo: in.CaseNo, Action: "CREATE"}},
	}, nil
}

// TestDisputeHandlersAndBatchImports 验证预拒付/正式拒付查询、处置、时间轴以及退款/预拒付/正式拒付批量导入（含部分行失败隔离）。
func TestDisputeHandlersAndBatchImports(t *testing.T) {
	stub := &stubDisputePayinRPC{failOrderNo: "PI_BAD"}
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

	call := func(method, target string, body any) *httptest.ResponseRecorder {
		var buf bytes.Buffer
		if body != nil {
			_ = json.NewEncoder(&buf).Encode(body)
		}
		req := httptest.NewRequest(method, target, &buf)
		ctx := adminauth.WithAdminContext(req.Context(), &adminauth.AdminContext{
			BizDomain: "acquiring",
			AccountID: 9001,
			LoginName: "ops_dispute",
			IsSuper:   true,
		})
		rec := httptest.NewRecorder()
		rt.ServeHTTP(rec, req.WithContext(ctx))
		return rec
	}

	// 1. 预拒付查询与转正式拒付处置
	rec := call(http.MethodGet, "/v1/payin/pre-disputes?merchant_id=1001&status=1", nil)
	if rec.Code != http.StatusOK || stub.lastListPreReq == nil || stub.lastListPreReq.MerchantId != 1001 {
		t.Fatalf("list pre-disputes failed: code=%d req=%+v", rec.Code, stub.lastListPreReq)
	}
	rec = call(http.MethodPost, "/v1/payin/pre-disputes/PD2612110001/handle", map[string]any{
		"action": "convert_dispute",
		"remark": "escalated by issuer",
	})
	if rec.Code != http.StatusOK || stub.lastHandlePreReq == nil || stub.lastHandlePreReq.PreDisputeNo != "PD2612110001" || stub.lastHandlePreReq.OperatorId != 9001 {
		t.Fatalf("handle pre-dispute failed: code=%d req=%+v", rec.Code, stub.lastHandlePreReq)
	}

	// 2. 正式拒付按退款转争议筛选与举证处置
	rec = call(http.MethodGet, "/v1/payin/disputes?is_after_refund=1", nil)
	if rec.Code != http.StatusOK || stub.lastListDispReq == nil || stub.lastListDispReq.IsAfterRefund != 1 {
		t.Fatalf("list disputes failed: code=%d req=%+v", rec.Code, stub.lastListDispReq)
	}
	rec = call(http.MethodPost, "/v1/payin/disputes/CB2612110001/handle", map[string]any{
		"action":         "submit_evidence",
		"evidence_files": `["s3://evidence/receipt.pdf"]`,
		"remark":         "shipping proof",
	})
	if rec.Code != http.StatusOK || stub.lastHandleDispReq == nil || stub.lastHandleDispReq.Action != "submit_evidence" {
		t.Fatalf("handle dispute failed: code=%d req=%+v", rec.Code, stub.lastHandleDispReq)
	}

	// 3. 批量导入退款（2 行中 1 成功 1 失败，互不影响）
	rec = call(http.MethodPost, "/v1/payin/refunds/batch-import", map[string]any{
		"items": []map[string]any{
			{"order_no": "PI_OK", "refund_amount": "10.00", "reason_type": 3},
			{"order_no": "PI_BAD", "refund_amount": "999.00", "reason_type": 3},
		},
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("batch refund import failed: code=%d body=%s", rec.Code, rec.Body.String())
	}
	var batchResp struct {
		Total     int `json:"total"`
		Succeeded int `json:"succeeded"`
		Failed    int `json:"failed"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &batchResp); err != nil || batchResp.Total != 2 || batchResp.Succeeded != 1 || batchResp.Failed != 1 {
		t.Fatalf("unexpected batch refund summary: %+v err=%v", batchResp, err)
	}

	// 4. 批量导入预拒付 & 正式拒付 & 时间轴查询
	rec = call(http.MethodPost, "/v1/payin/pre-disputes/batch-import", map[string]any{
		"items": []map[string]any{{"order_no": "PI_OK", "pre_dispute_amount": "20.00", "auto_refund": true}},
	})
	if rec.Code != http.StatusOK || stub.preCreateCalls != 1 {
		t.Fatalf("batch pre-dispute import failed: code=%d calls=%d", rec.Code, stub.preCreateCalls)
	}
	rec = call(http.MethodPost, "/v1/payin/disputes/batch-import", map[string]any{
		"items": []map[string]any{{"order_no": "PI_OK", "dispute_amount": "25.00", "reason_code": "10.4"}},
	})
	if rec.Code != http.StatusOK || stub.dispCreateCalls != 1 {
		t.Fatalf("batch dispute import failed: code=%d calls=%d", rec.Code, stub.dispCreateCalls)
	}
	rec = call(http.MethodGet, "/v1/payin/case-timelines?case_type=3&case_no=CB2612110001", nil)
	if rec.Code != http.StatusOK || stub.lastTimelineReq == nil || stub.lastTimelineReq.CaseNo != "CB2612110001" {
		t.Fatalf("list case timelines failed: code=%d req=%+v", rec.Code, stub.lastTimelineReq)
	}
}
