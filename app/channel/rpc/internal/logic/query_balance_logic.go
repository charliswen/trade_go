package logic

import (
	"context"
	"strings"
	"time"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/charliswen/trade_go/app/channel/adapter"
	"github.com/charliswen/trade_go/app/channel/rpc/internal/svc"
	"github.com/charliswen/trade_go/app/channel/rpc/pb"
)

// QueryBalanceLogic 负责通过 Dispatcher 自动加载通道配置并实时查询上游渠道账户四维余额。
type QueryBalanceLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewQueryBalanceLogic 创建上游渠道余额查询处理器。
func NewQueryBalanceLogic(ctx context.Context, svcCtx *svc.ServiceContext) *QueryBalanceLogic {
	return &QueryBalanceLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// QueryBalance 按自定义通道/账号编码自动加载配置并查询总余额、可用、冻结与待结算余额。
func (l *QueryBalanceLogic) QueryBalance(in *pb.QueryBalanceReq) (*pb.QueryBalanceResp, error) {
	targetCode := resolveTargetCode(in.AccountCode, in.ChannelCode)
	if targetCode == "" {
		return nil, status.Error(codes.InvalidArgument, "channel_code or account_code is required")
	}

	resp, callErr := l.svcCtx.Dispatcher.QueryBalance(l.ctx, targetCode, adapter.BalanceRequest{
		Currency: strings.ToUpper(strings.TrimSpace(in.Currency)),
	})
	if grpcErr := mapAdapterErr(targetCode, callErr); grpcErr != nil {
		return nil, grpcErr
	}
	if callErr != nil {
		return nil, status.Errorf(codes.Unavailable, "query balance upstream error: %v", callErr)
	}
	if resp == nil {
		return &pb.QueryBalanceResp{}, nil
	}

	refreshedAt := formatTimePtr(resp.UpdatedAt)
	if refreshedAt == "" {
		refreshedAt = time.Now().UTC().Format(time.RFC3339)
	}
	return &pb.QueryBalanceResp{
		Currency:    resp.Currency,
		Total:       resp.Total.String(),
		Available:   resp.Available.String(),
		Frozen:      resp.Frozen.String(),
		Pending:     resp.Unsettled.String(),
		RefreshedAt: refreshedAt,
	}, nil
}
