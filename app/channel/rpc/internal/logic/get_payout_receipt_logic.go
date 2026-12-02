package logic

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/charliswen/trade_go/app/channel/adapter"
	"github.com/charliswen/trade_go/app/channel/rpc/internal/svc"
	"github.com/charliswen/trade_go/app/channel/rpc/pb"
)

// GetPayoutReceiptLogic 负责通过 Dispatcher 自动加载通道配置并获取代付电子回执单，
// 统一向下游前端/网关返回 URL 外链、图像或 PDF Base64、HTML 与结构化回执数据。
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

// GetPayoutReceipt 按自定义通道/账号编码自动加载配置并获取代付电子凭证。
func (l *GetPayoutReceiptLogic) GetPayoutReceipt(in *pb.GetPayoutReceiptReq) (*pb.GetPayoutReceiptResp, error) {
	targetCode := resolveTargetCode(in.AccountCode, in.ChannelCode)
	if targetCode == "" {
		return nil, status.Error(codes.InvalidArgument, "channel_code or account_code is required")
	}

	resp, callErr := l.svcCtx.Dispatcher.GetPayoutReceipt(l.ctx, targetCode, adapter.PayoutReceiptRequest{
		OrderNo:         in.OrderNo,
		ChannelOrderNo:  in.ChannelOrderNo,
		Currency:        strings.ToUpper(strings.TrimSpace(in.Currency)),
		Format:          in.Format,
		Lang:            in.Lang,
		ShowFee:         in.ShowFee,
		ShowRemark:      in.ShowRemark,
		UseActualAmount: in.UseActualAmount,
	})
	if grpcErr := mapAdapterErr(targetCode, callErr); grpcErr != nil {
		return nil, grpcErr
	}
	if callErr != nil {
		return nil, status.Errorf(codes.Unavailable, "get payout receipt upstream error: %v", callErr)
	}
	if resp == nil {
		return &pb.GetPayoutReceiptResp{}, nil
	}

	var structuredJSON string
	if len(resp.StructuredData) > 0 {
		if b, err := json.Marshal(resp.StructuredData); err == nil {
			structuredJSON = string(b)
		}
	}
	var rawCode, rawMsg string
	if resp.Error != nil {
		rawCode = resp.Error.RawCode
		rawMsg = resp.Error.RawMessage
	}

	return &pb.GetPayoutReceiptResp{
		ChannelOrderNo:  resp.ChannelOrderNo,
		BankReferenceNo: resp.BankReferenceNo,
		ReceiptType:     string(resp.ReceiptType),
		ContentType:     resp.ContentType,
		FileName:        resp.FileName,
		ReceiptUrl:      resp.ReceiptURL,
		UrlExpiresAt:    formatTimePtr(resp.URLExpiresAt),
		ContentBase64:   resp.ContentBase64,
		HtmlContent:     resp.HTMLContent,
		StructuredJson:  structuredJSON,
		IssuedAt:        formatTimePtr(resp.IssuedAt),
		RawCode:         rawCode,
		RawMessage:      rawMsg,
	}, nil
}
