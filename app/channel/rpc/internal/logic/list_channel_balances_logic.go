package logic

import (
	"context"
	"strings"
	"time"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/charliswen/trade_go/app/channel/model"
	"github.com/charliswen/trade_go/app/channel/rpc/internal/svc"
	"github.com/charliswen/trade_go/app/channel/rpc/pb"
)

// ListChannelBalancesLogic 负责查询各上游通道账号的余额快照看板及低水位预警状态。
type ListChannelBalancesLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewListChannelBalancesLogic 创建通道余额看板查询处理器。
func NewListChannelBalancesLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListChannelBalancesLogic {
	return &ListChannelBalancesLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ListChannelBalances 按通道、账号、币种与是否仅看低水位告警筛选 t_channel_balance 快照。
func (l *ListChannelBalancesLogic) ListChannelBalances(in *pb.ListChannelBalancesReq) (*pb.ListChannelBalancesResp, error) {
	where := make([]string, 0, 4)
	args := make([]any, 0, 4)
	if ch := strings.TrimSpace(in.ChannelCode); ch != "" {
		where = append(where, "`channel_code` = ?")
		args = append(args, ch)
	}
	if acc := strings.TrimSpace(in.AccountCode); acc != "" {
		where = append(where, "`account_code` = ?")
		args = append(args, acc)
	}
	if cur := strings.ToUpper(strings.TrimSpace(in.Currency)); cur != "" {
		where = append(where, "`currency` = ?")
		args = append(args, cur)
	}
	if in.OnlyLowBalance {
		where = append(where, "`alert_threshold` > 0 AND `available_balance` < `alert_threshold`")
	}

	q := "SELECT `id`,`channel_id`,`channel_code`,`channel_account_id`,`account_code`,`currency`," +
		"`total_balance`,`available_balance`,`frozen_balance`,`pending_balance`,`alert_threshold`," +
		"`auto_query_supported`,`last_query_status`,`last_query_error`,`last_query_at`,`last_success_at`,`created_at`,`updated_at` " +
		"FROM `t_channel_balance`"
	if len(where) > 0 {
		q += " WHERE " + strings.Join(where, " AND ")
	}
	q += " ORDER BY `channel_code` ASC, `account_code` ASC, `currency` ASC"

	var rows []model.TChannelBalance
	if err := l.svcCtx.DB.QueryRowsCtx(l.ctx, &rows, q, args...); err != nil {
		return nil, status.Errorf(codes.Internal, "query channel balances failed: %v", err)
	}

	items := make([]*pb.ChannelBalanceInfo, 0, len(rows))
	for i := range rows {
		items = append(items, buildChannelBalanceInfo(&rows[i]))
	}
	return &pb.ListChannelBalancesResp{Items: items}, nil
}

func buildChannelBalanceInfo(r *model.TChannelBalance) *pb.ChannelBalanceInfo {
	if r == nil {
		return nil
	}
	info := &pb.ChannelBalanceInfo{
		Id:                 uint64(r.Id),
		ChannelId:          uint64(r.ChannelId),
		ChannelCode:        r.ChannelCode,
		ChannelAccountId:   uint64(r.ChannelAccountId),
		AccountCode:        r.AccountCode,
		Currency:           r.Currency,
		TotalBalance:       r.TotalBalance.String(),
		AvailableBalance:   r.AvailableBalance.String(),
		FrozenBalance:      r.FrozenBalance.String(),
		PendingBalance:     r.PendingBalance.String(),
		AlertThreshold:     r.AlertThreshold.String(),
		LowBalanceAlert:    r.AlertThreshold.IsPositive() && r.AvailableBalance.LessThan(r.AlertThreshold),
		AutoQuerySupported: r.AutoQuerySupported == 1,
		LastQueryStatus:    int32(r.LastQueryStatus),
		LastQueryError:     r.LastQueryError,
	}
	if r.LastQueryAt.Valid {
		info.LastQueryAt = r.LastQueryAt.Time.UTC().Format(time.RFC3339)
	}
	if r.LastSuccessAt.Valid {
		info.LastSuccessAt = r.LastSuccessAt.Time.UTC().Format(time.RFC3339)
	}
	return info
}
