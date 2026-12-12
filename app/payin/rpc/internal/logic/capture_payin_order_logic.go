package logic

import (
	"context"
	"errors"
	"fmt"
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
	"trade_go/pkg/money"
)

// CapturePayinOrderLogic 处理国际卡预授权请款（AUTH_ONLY -> CAPTURED），支持全额或部分请款，
// 成功后驱动主订单进入 SUCCESS、完成账务入账与商户回调，并同步更新 t_payin_card_ext 请款状态。
type CapturePayinOrderLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewCapturePayinOrderLogic 创建国际卡预授权请款处理器。
func NewCapturePayinOrderLogic(ctx context.Context, svcCtx *svc.ServiceContext) *CapturePayinOrderLogic {
	return &CapturePayinOrderLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// CapturePayinOrder 校验预授权订单状态与金额后向上游发起请款，并幂等推进主单状态与卡扩展记录。
func (l *CapturePayinOrderLogic) CapturePayinOrder(in *pb.CapturePayinOrderReq) (*pb.CapturePayinOrderResp, error) {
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

	// 幂等重放：若订单已完成请款并进入 SUCCESS，直接回查返回最新结果
	if int32(order.Status) == statemachine.OrderStatusSuccess && order.TradeMode == 2 {
		var pbExt *pb.PayinCardExtInfo
		if l.svcCtx.CardExtModel != nil {
			if ext, extErr := l.svcCtx.CardExtModel.FindOneByOrderNo(l.ctx, order.OrderNo); extErr == nil {
				pbExt = cardExtToPB(ext)
			}
		}
		capAmt := order.ActualPaidAmount
		if !capAmt.IsPositive() {
			capAmt = order.Amount
		}
		return &pb.CapturePayinOrderResp{
			Captured:       true,
			CapturedAmount: capAmt.String(),
			Order:          orderToPB(order),
			CardExt:        pbExt,
		}, nil
	}

	if int32(order.Status) != statemachine.OrderStatusAuthorized {
		return nil, status.Errorf(codes.FailedPrecondition,
			"only AUTHORIZED payin order can be captured, current status=%s", statemachine.OrderStatusName(int32(order.Status)))
	}

	capAmt := order.Amount
	if rawAmt := strings.TrimSpace(in.CaptureAmount); rawAmt != "" {
		parsed, pErr := money.Parse(rawAmt)
		if pErr != nil || !parsed.IsPositive() {
			return nil, status.Errorf(codes.InvalidArgument, "invalid capture_amount %q", rawAmt)
		}
		if parsed.GreaterThan(order.Amount) {
			return nil, status.Errorf(codes.InvalidArgument, "capture_amount %s exceeds authorized amount %s", parsed.String(), order.Amount.String())
		}
		capAmt = money.RoundAmount(parsed)
	}

	captureNo := strings.TrimSpace(in.IdempotentKey)
	if captureNo == "" {
		captureNo = "CAP_" + order.OrderNo
	}
	opType := in.OperatorType
	if opType <= 0 {
		opType = 3
	}
	if l.svcCtx.ChannelRpc == nil {
		return nil, status.Error(codes.Unavailable, "channel rpc unavailable")
	}

	chResp, err := l.svcCtx.ChannelRpc.CapturePayin(l.ctx, &chpb.CapturePayinReq{
		TraceId:        strings.TrimSpace(in.TraceId),
		OrderNo:        order.OrderNo,
		MerchantId:     uint64(order.MerchantId),
		ChannelOrderNo: order.ChannelOrderNo,
		ChannelCode:    order.ChannelCode,
		AccountCode:    order.AccountCode,
		CaptureNo:      captureNo,
		Currency:       order.Currency,
		Amount:         capAmt.String(),
		TriggerType:    opType,
		OperatorId:     in.OperatorId,
	})
	if err != nil {
		return nil, status.Errorf(codes.Unavailable, "channel CapturePayin failed: %v", err)
	}

	std := strings.ToUpper(strings.TrimSpace(chResp.StandardStatus))
	if std == "SUCCESS" || std == "CAPTURED" {
		actualCaptured := capAmt
		if parsed, pErr := money.Parse(chResp.CapturedAmount); pErr == nil && parsed.IsPositive() {
			actualCaptured = money.RoundAmount(parsed)
		}
		remark := strings.TrimSpace(in.Remark)
		if remark == "" {
			remark = fmt.Sprintf("preauth captured amount=%s %s", actualCaptured.String(), order.Currency)
		}
		if _, _, transErr := applyPayinTransition(l.ctx, l.svcCtx, order, transitionInput{
			TraceID:        strings.TrimSpace(in.TraceId),
			EventType:      statemachine.EventPreauthAction,
			OperatorType:   opType,
			OperatorID:     in.OperatorId,
			ChannelOrderNo: chResp.ChannelOrderNo,
			StandardStatus: "SUCCESS",
			PaidAmount:     actualCaptured.String(),
			ChannelLogID:   chResp.ChannelLogId,
			StdErrorCode:   "CAPTURED",
			FailReason:     remark,
		}); transErr != nil {
			return nil, transErr
		}

		now := time.Now().UTC()
		authAmt := order.Amount
		capStatus := CardCaptureStatusFull
		if actualCaptured.LessThan(order.Amount) {
			capStatus = CardCaptureStatusPartial
		}
		ext := upsertPayinCardExt(l.ctx, l.svcCtx, order, cardExtPatch{
			Meta:             chResp.CardMeta,
			AuthorizedAmount: &authAmt,
			CapturedAmount:   &actualCaptured,
			CaptureStatus:    &capStatus,
			CapturedAt:       &now,
		})
		return &pb.CapturePayinOrderResp{
			Captured:       true,
			CapturedAmount: actualCaptured.String(),
			Order:          orderToPB(order),
			CardExt:        cardExtToPB(ext),
		}, nil
	}

	// 上游未明确请款成功：记录轨迹并保持 AUTHORIZED 等待重试或人工核实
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
		ResultCode:   firstNonEmpty(chResp.StdCode, std, "CAPTURE_UNKNOWN"),
		Remark:       firstNonEmpty(chResp.RawMessage, "upstream capture did not reach SUCCESS"),
	})
	if std == "FINAL_FAIL" || std == "FAILED" {
		return nil, status.Errorf(codes.FailedPrecondition, "upstream capture rejected: %s", firstNonEmpty(chResp.RawMessage, chResp.RawCode, "capture failed"))
	}
	return &pb.CapturePayinOrderResp{
		Captured:       false,
		CapturedAmount: "0",
		Order:          orderToPB(order),
	}, nil
}
