package logic

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/payout/model"
	"trade_go/app/payout/rpc/internal/svc"
	"trade_go/app/payout/rpc/pb"
)

// UpdatePayoutCreateFailLogic 处理运营对代付下单失败记录（t_payout_create_fail）的状态跟进与处置闭环。
type UpdatePayoutCreateFailLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewUpdatePayoutCreateFailLogic 创建代付下单失败处置处理器。
func NewUpdatePayoutCreateFailLogic(ctx context.Context, svcCtx *svc.ServiceContext) *UpdatePayoutCreateFailLogic {
	return &UpdatePayoutCreateFailLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// UpdatePayoutCreateFail 更新失败记录的处理状态（0:待跟进 1:处理中 2:已解决）与备注。
func (l *UpdatePayoutCreateFailLogic) UpdatePayoutCreateFail(in *pb.UpdatePayoutCreateFailReq) (*pb.UpdatePayoutCreateFailResp, error) {
	failNo := strings.TrimSpace(in.FailNo)
	if failNo == "" {
		return nil, status.Error(codes.InvalidArgument, "fail_no is required")
	}
	if in.HandleStatus < 0 || in.HandleStatus > 2 {
		return nil, status.Error(codes.InvalidArgument, "handle_status must be 0, 1, or 2")
	}
	rec, err := l.svcCtx.CreateFailModel.FindOneByFailNo(l.ctx, failNo)
	if err != nil {
		if errors.Is(err, model.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "payout create fail record not found")
		}
		return nil, status.Errorf(codes.Internal, "query payout create fail: %v", err)
	}

	now := time.Now().UTC().Truncate(time.Second)
	rec.HandleStatus = int64(in.HandleStatus)
	rec.HandleRemark = truncateStr(strings.TrimSpace(in.HandleRemark), 500)
	rec.HandlerId = int64(in.HandlerId)
	rec.HandledAt = sql.NullTime{Time: now, Valid: true}
	if err := l.svcCtx.CreateFailModel.Update(l.ctx, rec); err != nil {
		return nil, status.Errorf(codes.Internal, "update payout create fail: %v", err)
	}
	return &pb.UpdatePayoutCreateFailResp{Item: payoutCreateFailToPB(rec)}, nil
}

// payoutCreateFailToPB 将 t_payout_create_fail 转换为标准 Protobuf 视图。
func payoutCreateFailToPB(r *model.TPayoutCreateFail) *pb.PayoutCreateFailInfo {
	if r == nil {
		return nil
	}
	handledAt := ""
	if r.HandledAt.Valid {
		handledAt = r.HandledAt.Time.UTC().Format(time.RFC3339)
	}
	return &pb.PayoutCreateFailInfo{
		Id:              uint64(r.Id),
		FailNo:          r.FailNo,
		MerchantId:      uint64(r.MerchantId),
		MerchantNo:      r.MerchantNo,
		MerchantOrderNo: r.MerchantOrderNo,
		OrderNo:         r.OrderNo,
		MethodCode:      r.MethodCode,
		Currency:        r.Currency,
		Amount:          r.Amount.String(),
		ChannelCode:     r.ChannelCode,
		FailStage:       int32(r.FailStage),
		StdErrorCode:    r.StdErrorCode,
		RawErrorCode:    r.RawErrorCode,
		FailReason:      r.FailReason,
		CreatedAt:       r.CreatedAt.UTC().Format(time.RFC3339),
		HandleStatus:    int32(r.HandleStatus),
		HandleRemark:    r.HandleRemark,
		HandlerId:       uint64(r.HandlerId),
		HandledAt:       handledAt,
	}
}
