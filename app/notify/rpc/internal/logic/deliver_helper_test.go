package logic

import (
	"context"
	"testing"

	"google.golang.org/grpc"

	"trade_go/app/notify/dispatcher"
	"trade_go/app/notify/rpc/internal/svc"
	"trade_go/app/payin/rpc/payin"
	payinpb "trade_go/app/payin/rpc/pb"
	"trade_go/app/payout/rpc/payout"
	payoutpb "trade_go/app/payout/rpc/pb"
)

type stubNotifyPayinRPC struct {
	payin.Payin
	calls []*payinpb.UpdatePayinNotifyStatusReq
}

func (s *stubNotifyPayinRPC) UpdatePayinNotifyStatus(_ context.Context, in *payinpb.UpdatePayinNotifyStatusReq, _ ...grpc.CallOption) (*payinpb.UpdatePayinNotifyStatusResp, error) {
	s.calls = append(s.calls, in)
	return &payinpb.UpdatePayinNotifyStatusResp{Updated: true}, nil
}

type stubNotifyPayoutRPC struct {
	payout.Payout
	calls []*payoutpb.UpdatePayoutNotifyStatusReq
}

func (s *stubNotifyPayoutRPC) UpdatePayoutNotifyStatus(_ context.Context, in *payoutpb.UpdatePayoutNotifyStatusReq, _ ...grpc.CallOption) (*payoutpb.UpdatePayoutNotifyStatusResp, error) {
	s.calls = append(s.calls, in)
	return &payoutpb.UpdatePayoutNotifyStatusResp{Updated: true}, nil
}

// TestSyncOrderNotifyStatus 验证商户回调仅在投递成功(2)或进入死信失败(3)时回写对应域订单 notify_status，中间重试态不误标失败。
func TestSyncOrderNotifyStatus(t *testing.T) {
	payinStub := &stubNotifyPayinRPC{}
	payoutStub := &stubNotifyPayoutRPC{}
	svcCtx := &svc.ServiceContext{
		PayinRpc:  payinStub,
		PayoutRpc: payoutStub,
	}

	// 1. 代收首次失败等待重试（非死信）不应提前标为失败
	syncOrderNotifyStatus(context.Background(), svcCtx, &webhookTaskRecord{
		BizType:  1,
		OrderNo:  "PI001",
		NotifyNo: "NI001",
		Status:   int64(dispatcher.TaskStatusWaitingRetry),
	}, false, "tr-1")
	if len(payinStub.calls) != 0 {
		t.Fatalf("waiting retry should not write terminal notify_status, got %d calls", len(payinStub.calls))
	}

	// 2. 代收投递成功 -> 回写 notify_status = 2
	syncOrderNotifyStatus(context.Background(), svcCtx, &webhookTaskRecord{
		BizType:  1,
		OrderNo:  "PI001",
		NotifyNo: "NI001",
		Status:   int64(dispatcher.TaskStatusSucceeded),
	}, true, "tr-2")
	if len(payinStub.calls) != 1 || payinStub.calls[0].NotifyStatus != 2 || payinStub.calls[0].OrderNo != "PI001" {
		t.Fatalf("expected payin notify_status=2, got %+v", payinStub.calls)
	}

	// 3. 代付重试耗尽进入死信 -> 回写 notify_status = 3
	syncOrderNotifyStatus(context.Background(), svcCtx, &webhookTaskRecord{
		BizType:  2,
		OrderNo:  "PO001",
		NotifyNo: "NO001",
		Status:   int64(dispatcher.TaskStatusDeadLetter),
	}, false, "tr-3")
	if len(payoutStub.calls) != 1 || payoutStub.calls[0].NotifyStatus != 3 || payoutStub.calls[0].OrderNo != "PO001" {
		t.Fatalf("expected payout notify_status=3, got %+v", payoutStub.calls)
	}
}
