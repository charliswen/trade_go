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

	"trade_go/app/payin/model"
	"trade_go/app/payin/rpc/internal/svc"
	"trade_go/app/payin/rpc/pb"
	"trade_go/app/payin/statemachine"
	"trade_go/pkg/mask"
)

// GetCheckoutSessionLogic 为 web/checkout 托管收银台提供严格白名单的只读订单会话信息。
// 安全与合规红线：
//   - 严禁返回通道成本、平台利润、风控分、子商户凭据、付款人完整隐私或任何卡号明文；
//   - 首次打开收银台会话时记录 opened_at 时间戳用于延迟拉单与打开率追踪。
type GetCheckoutSessionLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewGetCheckoutSessionLogic 创建托管收银台会话查询处理器。
func NewGetCheckoutSessionLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetCheckoutSessionLogic {
	return &GetCheckoutSessionLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// GetCheckoutSession 返回收银台页面展示所需的最小安全订单摘要与第三方 PCI L1 PSP 托管跳转地址。
func (l *GetCheckoutSessionLogic) GetCheckoutSession(in *pb.GetCheckoutSessionReq) (*pb.GetCheckoutSessionResp, error) {
	orderNo := strings.TrimSpace(in.OrderNo)
	if orderNo == "" {
		return nil, status.Error(codes.InvalidArgument, "order_no is required")
	}
	order, err := l.svcCtx.OrderModel.FindOneByOrderNo(l.ctx, orderNo)
	if err != nil {
		if errors.Is(err, model.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "checkout session not found")
		}
		return nil, status.Errorf(codes.Internal, "query checkout session: %v", err)
	}

	// 首次打开收银台时记录 opened_at，便于分析拉单打开转化率
	if !order.OpenedAt.Valid && !statemachine.IsOrderTerminal(int32(order.Status)) {
		order.OpenedAt = sql.NullTime{Time: time.Now().UTC(), Valid: true}
		_ = l.svcCtx.OrderModel.Update(l.ctx, order)
	}

	expiredAt := ""
	if order.ExpiredAt.Valid {
		expiredAt = order.ExpiredAt.Time.UTC().Format(time.RFC3339)
	}
	paidAt := ""
	if order.PaidAt.Valid {
		paidAt = order.PaidAt.Time.UTC().Format(time.RFC3339)
	}
	isSandbox := strings.Contains(strings.ToLower(order.ChannelCode), "sandbox") ||
		strings.Contains(strings.ToLower(order.CheckoutUrl), "/sandbox/")

	return &pb.GetCheckoutSessionResp{
		OrderNo:           order.OrderNo,
		MerchantOrderNo:   order.MerchantOrderNo,
		MerchantNo:        order.MerchantNo,
		Subject:           order.Subject,
		MethodCode:        order.MethodCode,
		CountryCode:       order.CountryCode,
		Currency:          order.Currency,
		Amount:            order.Amount.String(),
		TradeMode:         int32(order.TradeMode),
		Status:            int32(order.Status),
		StatusName:        statemachine.OrderStatusName(int32(order.Status)),
		HostedRedirectUrl: order.CheckoutUrl,
		ReturnUrl:         order.ReturnUrl,
		IsSandbox:         isSandbox,
		ExpiredAt:         expiredAt,
		CreatedAt:         order.CreatedAt.UTC().Format(time.RFC3339),
		PaidAt:            paidAt,
		FailReason:        mask.SanitizeTextPAN(order.FailReason),
	}, nil
}
