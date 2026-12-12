package logic

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	chpb "trade_go/app/channel/rpc/pb"
	"trade_go/app/payin/model"
	"trade_go/app/payin/rpc/internal/svc"
	"trade_go/app/payin/rpc/pb"
	"trade_go/app/payin/statemachine"
)

// VoidPayinOrderLogic 处理国际卡预授权撤销（AUTH_ONLY -> VOIDED），释放持卡人未请款授权额度。
type VoidPayinOrderLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewVoidPayinOrderLogic 创建国际卡预授权撤销处理器。
func NewVoidPayinOrderLogic(ctx context.Context, svcCtx *svc.ServiceContext) *VoidPayinOrderLogic {
	return &VoidPayinOrderLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// VoidPayinOrder 校验订单处于 AUTHORIZED 且未请款状态后向上游发起撤销，推进终态 VOIDED 并更新卡扩展表。
func (l *VoidPayinOrderLogic) VoidPayinOrder(in *pb.VoidPayinOrderReq) (*pb.VoidPayinOrderResp, error) {
	orderNo := strings.TrimSpace(in.OrderNo)
	if orderNo == "" {
		return nil, status.Error(codes.InvalidArgument, "order_no is required")
	}
	order, err := l.svcCtx.OrderModel.FindOneByOrderNo(l.ctx, orderNo)
	if err != nil {
		if errors.Is(err, model.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "payin order not found")
		}
		return nil, status.Errorf(codes.Internal, "query payin order: %v", err)
	}
	if in.MerchantId > 0 && uint64(order.MerchantId) != in.MerchantId {
		return nil, status.Error(codes.PermissionDenied, "payin order does not belong to merchant")
	}

	// 幂等重放：已撤销直接返回成功
	if int32(order.Status) == statemachine.OrderStatusVoided {
		var pbExt *pb.PayinCardExtInfo
		if l.svcCtx.CardExtModel != nil {
			if ext, extErr := l.svcCtx.CardExtModel.FindOneByOrderNo(l.ctx, order.OrderNo); extErr == nil {
				pbExt = cardExtToPB(ext)
			}
		}
		return &pb.VoidPayinOrderResp{
			Voided:  true,
			Order:   orderToPB(order),
			CardExt: pbExt,
		}, nil
	}

	if int32(order.Status) != statemachine.OrderStatusAuthorized {
		return nil, status.Errorf(codes.FailedPrecondition,
			"only AUTHORIZED payin order can be voided, current status=%s", statemachine.OrderStatusName(int32(order.Status)))
	}

	opType := in.OperatorType
	if opType <= 0 {
		opType = 3
	}
	reason := strings.TrimSpace(in.Reason)
	if reason == "" {
		reason = "preauth voided"
	}
	if l.svcCtx.ChannelRpc == nil {
		return nil, status.Error(codes.Unavailable, "channel rpc unavailable")
	}

	chResp, err := l.svcCtx.ChannelRpc.VoidPayin(l.ctx, &chpb.VoidPayinReq{
		TraceId:        strings.TrimSpace(in.TraceId),
		OrderNo:        order.OrderNo,
		MerchantId:     uint64(order.MerchantId),
		ChannelOrderNo: order.ChannelOrderNo,
		ChannelCode:    order.ChannelCode,
		AccountCode:    order.AccountCode,
		Currency:       order.Currency,
		Reason:         reason,
		TriggerType:    opType,
		OperatorId:     in.OperatorId,
	})
	if err != nil {
		return nil, status.Errorf(codes.Unavailable, "channel VoidPayin failed: %v", err)
	}

	std := strings.ToUpper(strings.TrimSpace(chResp.StandardStatus))
	if std == "VOIDED" || std == "SUCCESS" {
		if _, _, transErr := applyPayinTransition(l.ctx, l.svcCtx, order, transitionInput{
			TraceID:        strings.TrimSpace(in.TraceId),
			EventType:      statemachine.EventPreauthAction,
			OperatorType:   opType,
			OperatorID:     in.OperatorId,
			ChannelOrderNo: chResp.ChannelOrderNo,
			StandardStatus: "VOIDED",
			ChannelLogID:   chResp.ChannelLogId,
			StdErrorCode:   "VOIDED",
			FailReason:     reason,
		}); transErr != nil {
			return nil, transErr
		}

		now := time.Now().UTC()
		authAmt := order.Amount
		voidStatus := CardCaptureStatusVoided
		ext := upsertPayinCardExt(l.ctx, l.svcCtx, order, cardExtPatch{
			AuthorizedAmount: &authAmt,
			CaptureStatus:    &voidStatus,
			VoidedAt:         &now,
		})
		return &pb.VoidPayinOrderResp{
			Voided:  true,
			Order:   orderToPB(order),
			CardExt: cardExtToPB(ext),
		}, nil
	}

	appendOrderLog(l.ctx, l.svcCtx, &model.TPayinOrderLog{
		OrderNo:      order.OrderNo,
		MerchantId:   order.MerchantId,
		EventType:    int64(statemachine.EventPreauthAction),
		FromStatus:   order.Status,
		ToStatus:     order.Status,
		ChannelCode:  order.ChannelCode,
		ChannelLogId: int64(chResp.ChannelLogId),
		OperatorType: int64(opType),
		OperatorId:   int64(in.OperatorId),
		TraceId:      strings.TrimSpace(in.TraceId),
		ResultCode:   firstNonEmpty(chResp.StdCode, std, "VOID_UNKNOWN"),
		Remark:       firstNonEmpty(chResp.RawMessage, "upstream void did not reach VOIDED"),
	})
	if std == "FINAL_FAIL" || std == "FAILED" {
		return nil, status.Errorf(codes.FailedPrecondition, "upstream void rejected: %s", firstNonEmpty(chResp.RawMessage, chResp.RawCode, "void failed"))
	}
	return &pb.VoidPayinOrderResp{
		Voided: false,
		Order:  orderToPB(order),
	}, nil
}
