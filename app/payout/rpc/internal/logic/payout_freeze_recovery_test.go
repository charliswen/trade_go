package logic

import (
	"context"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/redis"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/channel/rpc/channel"
	chpb "trade_go/app/channel/rpc/pb"
	"trade_go/app/ledger/rpc/ledger"
	ledgerpb "trade_go/app/ledger/rpc/pb"
	"trade_go/app/payout/model"
	"trade_go/app/payout/rpc/internal/svc"
	"trade_go/app/payout/statemachine"
	"trade_go/pkg/idgen"
)

type freezeReplyLossLedger struct {
	ledger.Ledger
	key   string
	calls atomic.Int32
}

func (f *freezeReplyLossLedger) FreezeForPayout(_ context.Context, req *ledgerpb.FreezeForPayoutReq, _ ...grpc.CallOption) (*ledgerpb.FreezeForPayoutResp, error) {
	if req.IdempotencyKey != f.key {
		return nil, status.Error(codes.Internal, "freeze was retried with a different key")
	}
	if f.calls.Add(1) == 1 {
		return nil, status.Error(codes.DeadlineExceeded, "ledger committed but response was lost")
	}
	return &ledgerpb.FreezeForPayoutResp{FreezeNo: "FZ-RECOVERY"}, nil
}

type dispatchReplyLossChannel struct {
	channel.Channel
	calls atomic.Int32
}

func (f *dispatchReplyLossChannel) CreatePayout(_ context.Context, _ *chpb.CreatePayoutReq, _ ...grpc.CallOption) (*chpb.CreatePayoutResp, error) {
	f.calls.Add(1)
	return nil, status.Error(codes.DeadlineExceeded, "channel accepted but response was lost")
}

// TestPayoutRecoveryWithMySQL 验证冻结回包丢失时复用原幂等键，以及并发接管和派发回包丢失时只提交一次出款。
// 测试使用独立 MySQL 基线库和 Redis，账务和通道在 RPC 边界注入故障。
func TestPayoutRecoveryWithMySQL(t *testing.T) {
	dsn, redisAddr := os.Getenv("TRADE_PAYOUT_RECOVERY_TEST_DSN"), os.Getenv("TRADE_PAYOUT_RECOVERY_TEST_REDIS")
	if dsn == "" || redisAddr == "" {
		t.Skip("需要隔离的代付 MySQL 和 Redis 测试实例")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	db := sqlx.NewMysql(dsn)
	cc := cache.CacheConf{{RedisConf: redis.RedisConf{Host: redisAddr, Type: "node"}, Weight: 100}}
	gen, err := idgen.NewGenerator(991)
	if err != nil {
		t.Fatal(err)
	}
	no := gen.Next(idgen.PrefixPayout)
	ledgerRPC := &freezeReplyLossLedger{key: "PAYOUT_FREEZE:" + no}
	channelRPC := &dispatchReplyLossChannel{}
	svcCtx := &svc.ServiceContext{
		DB: db, IDGen: gen, OrderModel: model.NewTPayoutOrderModel(db, cc),
		OrderLogModel: model.NewTPayoutOrderLogModel(db, cc),
		ConfirmModel:  model.NewTPayoutConfirmModel(db, cc),
		LedgerRpc:     ledgerRPC, ChannelRpc: channelRPC,
	}
	t.Cleanup(func() {
		_, _ = db.ExecCtx(context.Background(), "DELETE FROM t_payout_order_log WHERE order_no=?", no)
		_, _ = db.ExecCtx(context.Background(), "DELETE FROM t_payout_order WHERE order_no=?", no)
	})
	order := &model.TPayoutOrder{
		OrderNo: no, MerchantId: 1, MerchantNo: "RECOVERY", MerchantOrderNo: no,
		CountryCode: "BR", Currency: "BRL", MethodCode: "PIX", PayeeAccount: "recipient", PayeeName: "Recovery",
		ApplyAmount: decimal.NewFromInt(10), ActualDeductAmount: decimal.NewFromInt(10), PayeeReceiveAmount: decimal.NewFromInt(10),
		ChannelCode: "primary", AccountCode: "primary-mid", Status: int64(statemachine.OrderStatusFreezePending),
	}
	if err := db.TransactCtx(ctx, func(ctx context.Context, session sqlx.Session) error {
		return model.InsertFreezeIntentTx(ctx, session, order, "member", "EU-RECOVERY", "digest")
	}); err != nil {
		t.Fatal(err)
	}
	if err := finishPayoutFreeze(ctx, svcCtx, order, "freeze-1"); status.Code(err) != codes.Unavailable {
		t.Fatalf("expected unresolved freeze, got %v", err)
	}
	if order.Status != int64(statemachine.OrderStatusFreezePending) {
		t.Fatalf("freeze pending: %+v", order)
	}

	if _, err := db.ExecCtx(ctx, "UPDATE t_payout_order SET updated_at=UTC_TIMESTAMP() - INTERVAL 31 SECOND WHERE id=?", order.Id); err != nil {
		t.Fatal(err)
	}
	recoverPayoutFreezes(ctx, svcCtx, 1)
	ready, err := svcCtx.OrderModel.FindOneByOrderNo(ctx, no)
	if err != nil {
		t.Fatal(err)
	}
	if ready.Status != int64(statemachine.OrderStatusQueued) || ready.FreezeNo != "FZ-RECOVERY" || ledgerRPC.calls.Load() != 2 {
		t.Fatalf("freeze was not recovered on the original order: %+v calls=%d", ready, ledgerRPC.calls.Load())
	}

	candidates := []*chpb.RouteCandidate{
		{ChannelCode: ready.ChannelCode, AccountCode: ready.AccountCode, AllowFailover: true},
		{ChannelCode: "secondary", AccountCode: "secondary-mid"},
	}
	errs := make(chan error, 2)
	var wg sync.WaitGroup
	for range 2 {
		wg.Go(func() {
			copy := *ready
			errs <- dispatchPayoutToChannel(ctx, svcCtx, &copy, candidates, "dispatch", 0, nil)
		})
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	if channelRPC.calls.Load() != 1 {
		t.Fatalf("submitted payout %d times", channelRPC.calls.Load())
	}
	current, err := svcCtx.OrderModel.FindOneByOrderNo(ctx, no)
	if err != nil {
		t.Fatal(err)
	}
	if current.Status != int64(statemachine.OrderStatusProcessing) || current.AccountCode != "primary-mid" || current.FreezeNo != "FZ-RECOVERY" {
		t.Fatalf("uncertain submission must stay frozen on the first channel: %+v", current)
	}

	// 二次确认和风控快照同订单持久化，冻结未知时不能提前审批或投递确认通知。
	review := *order
	review.OrderNo = gen.Next(idgen.PrefixPayout)
	review.MerchantOrderNo = review.OrderNo
	review.Status = int64(statemachine.OrderStatusFreezePending)
	review.FreezeNo = ""
	confirmNo := gen.Next("CF")
	t.Cleanup(func() {
		_, _ = db.ExecCtx(context.Background(), "DELETE FROM t_outbox_event WHERE event_key=?", review.OrderNo)
		_, _ = db.ExecCtx(context.Background(), "DELETE FROM t_payout_confirm WHERE order_no=?", review.OrderNo)
		_, _ = db.ExecCtx(context.Background(), "DELETE FROM t_payout_order_log WHERE order_no=?", review.OrderNo)
		_, _ = db.ExecCtx(context.Background(), "DELETE FROM t_payout_order WHERE order_no=?", review.OrderNo)
	})
	if err := db.TransactCtx(ctx, func(ctx context.Context, session sqlx.Session) error {
		if err := model.InsertFreezeIntentTx(ctx, session, &review, "member", "EU-RECOVERY", "digest"); err != nil {
			return err
		}
		_, err := session.ExecCtx(ctx, `INSERT INTO t_payout_confirm
   (confirm_no, order_no, merchant_id, merchant_no, currency, amount, status, expire_at, risk_score, risk_eval_no)
   VALUES (?,?,1,'RECOVERY','BRL',10,0,UTC_TIMESTAMP()+INTERVAL 30 MINUTE,410,'RISK-RECOVERY')`, confirmNo, review.OrderNo)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	svcCtx.LedgerRpc = &freezeReplyLossLedger{key: "PAYOUT_FREEZE:" + review.OrderNo}
	if err := finishPayoutFreeze(ctx, svcCtx, &review, "freeze-review"); status.Code(err) != codes.Unavailable {
		t.Fatalf("expected unresolved freeze, got %v", err)
	}
	var confirmStatus int32
	if err := db.QueryRowCtx(ctx, &confirmStatus, "SELECT status FROM t_payout_confirm WHERE order_no=?", review.OrderNo); err != nil || confirmStatus != 0 {
		t.Fatalf("confirmation was activated before freeze resolved: status=%d err=%v", confirmStatus, err)
	}
	if err := finishPayoutFreeze(ctx, svcCtx, &review, "freeze-review"); err != nil {
		t.Fatal(err)
	}
	var riskEval string
	if err := db.QueryRowCtx(ctx, &riskEval, `SELECT JSON_UNQUOTE(JSON_EXTRACT(payload,'$.risk_eval_no')) FROM t_outbox_event WHERE event_key=?`, review.OrderNo); err != nil || riskEval != "RISK-RECOVERY" {
		t.Fatalf("confirmation event lost risk information: %s %v", riskEval, err)
	}
	if review.Status != int64(statemachine.OrderStatusPendingConfirm) || channelRPC.calls.Load() != 1 {
		t.Fatalf("recovered order must await confirmation: %+v", review)
	}

}
