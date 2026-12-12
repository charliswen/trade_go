package logic

import (
	"context"
	"errors"
	"strings"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	chpb "trade_go/app/channel/rpc/pb"
	"trade_go/app/payout/model"
	"trade_go/app/payout/rpc/internal/svc"
	"trade_go/app/payout/rpc/pb"
	"trade_go/app/payout/statemachine"
)

// GetPayoutReceiptLogic 负责向 channel-rpc 获取成功或部分成功代付订单的电子出款回执单（URL / Base64 / HTML / 结构化 JSON）。
type GetPayoutReceiptLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewGetPayoutReceiptLogic 创建代付回执单获取处理器。
func NewGetPayoutReceiptLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetPayoutReceiptLogic {
	return &GetPayoutReceiptLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// GetPayoutReceipt 校验代付订单已出款成功（全额成功或部分成功）后，透传至 channel-rpc.GetPayoutReceipt 获取凭证。
func (l *GetPayoutReceiptLogic) GetPayoutReceipt(in *pb.GetPayoutReceiptReq) (*pb.GetPayoutReceiptResp, error) {
	orderNo := strings.TrimSpace(in.OrderNo)
	if orderNo == "" {
		return nil, status.Error(codes.InvalidArgument, "order_no is required")
	}

	order, err := l.svcCtx.OrderModel.FindOneByOrderNo(l.ctx, orderNo)
	if err != nil {
		if errors.Is(err, model.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "payout order not found")
		}
		return nil, status.Errorf(codes.Internal, "query payout order for receipt: %v", err)
	}
	cur := int32(order.Status)
	if cur != statemachine.OrderStatusSuccess && cur != statemachine.OrderStatusPartialSuccess {
		return nil, status.Errorf(codes.FailedPrecondition, "payout receipt is only available for succeeded orders (current status=%d)", cur)
	}
	if strings.TrimSpace(order.ChannelCode) == "" && strings.TrimSpace(order.AccountCode) == "" {
		return nil, status.Error(codes.FailedPrecondition, "payout order has no bound channel")
	}
	if l.svcCtx.ChannelRpc == nil {
		return nil, status.Error(codes.Unavailable, "channel rpc unavailable")
	}

	chResp, err := l.svcCtx.ChannelRpc.GetPayoutReceipt(l.ctx, &chpb.GetPayoutReceiptReq{
		TraceId:         strings.TrimSpace(in.TraceId),
		OrderNo:         order.OrderNo,
		ChannelOrderNo:  order.ChannelOrderNo,
		ChannelCode:     order.ChannelCode,
		AccountCode:     order.AccountCode,
		Currency:        order.Currency,
		Format:          strings.TrimSpace(in.Format),
		Lang:            strings.TrimSpace(in.Lang),
		ShowFee:         in.ShowFee,
		ShowRemark:      in.ShowRemark,
		UseActualAmount: in.UseActualAmount,
	})
	if err != nil {
		return nil, err
	}
	if chResp == nil {
		return &pb.GetPayoutReceiptResp{OrderNo: order.OrderNo}, nil
	}
	return &pb.GetPayoutReceiptResp{
		OrderNo:         order.OrderNo,
		ChannelOrderNo:  firstNonEmpty(chResp.ChannelOrderNo, order.ChannelOrderNo),
		BankReferenceNo: chResp.BankReferenceNo,
		ReceiptType:     chResp.ReceiptType,
		ContentType:     chResp.ContentType,
		FileName:        chResp.FileName,
		ReceiptUrl:      chResp.ReceiptUrl,
		UrlExpiresAt:    chResp.UrlExpiresAt,
		ContentBase64:   chResp.ContentBase64,
		HtmlContent:     chResp.HtmlContent,
		StructuredJson:  chResp.StructuredJson,
		IssuedAt:        chResp.IssuedAt,
		RawCode:         chResp.RawCode,
		RawMessage:      chResp.RawMessage,
	}, nil
}
