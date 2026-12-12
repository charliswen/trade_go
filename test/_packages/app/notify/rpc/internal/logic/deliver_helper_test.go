package logic

import (
	"context"
	"fmt"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
	"os"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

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
	err   error
}

func (s *stubNotifyPayoutRPC) UpdatePayoutNotifyStatus(_ context.Context, in *payoutpb.UpdatePayoutNotifyStatusReq, _ ...grpc.CallOption) (*payoutpb.UpdatePayoutNotifyStatusResp, error) {
	s.calls = append(s.calls, in)
	if s.err != nil {
		return nil, s.err
	}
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

// TestNotifyStatusRecoveryWithMySQL 验证订单服务故障后终态会补写，且恢复不再次触发商户 HTTP。
func TestNotifyStatusRecoveryWithMySQL(t *testing.T) {
	dsn := os.Getenv("TRADE_NOTIFY_RECOVERY_TEST_DSN")
	if dsn == "" {
		t.Skip("需要隔离的通知 MySQL 测试实例")
	}
	db := sqlx.NewMysql(dsn)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	no := fmt.Sprintf("REC-%d", time.Now().UnixNano())
	res, err := db.ExecCtx(ctx, `INSERT INTO t_notify_payout_task
  (notify_no, order_no, merchant_id, biz_type, event_type, notify_url, status)
  VALUES (?,?,1,2,'PAYOUT_SUCCESS','https://merchant.example/callback',?)`, no, no, dispatcher.TaskStatusSucceeded)
	if err != nil {
		t.Fatal(err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = db.ExecCtx(context.Background(), "DELETE FROM t_notify_payout_task WHERE id=?", id) })
	orderRPC := &stubNotifyPayoutRPC{err: status.Error(codes.Unavailable, "payout offline")}
	svcCtx := &svc.ServiceContext{DB: db, PayoutRpc: orderRPC}
	RunNotifyStatusSyncBatch(ctx, svcCtx, 2, 10)
	RunNotifyStatusSyncBatch(ctx, svcCtx, 2, 10)
	if len(orderRPC.calls) != 1 {
		t.Fatalf("expected one attempt before backoff, got %d", len(orderRPC.calls))
	}
	if _, err := db.ExecCtx(ctx, "UPDATE t_notify_payout_task SET next_status_sync_at=UTC_TIMESTAMP() WHERE id=?", id); err != nil {
		t.Fatal(err)
	}
	orderRPC.err = nil
	RunNotifyStatusSyncBatch(ctx, svcCtx, 2, 10)
	RunNotifyStatusSyncBatch(ctx, svcCtx, 2, 10)
	if len(orderRPC.calls) != 2 || orderRPC.calls[1].NotifyStatus != 2 || orderRPC.calls[1].OrderNo != no {
		t.Fatalf("expected one successful writeback after recovery, got %+v", orderRPC.calls)
	}
	var synced int32
	if err := db.QueryRowCtx(ctx, &synced, "SELECT synced_delivery_status FROM t_notify_payout_task WHERE id=?", id); err != nil {
		t.Fatal(err)
	}
	if synced != dispatcher.TaskStatusSucceeded {
		t.Fatalf("status synchronization marker = %d", synced)
	}
}
