package logic

import (
	"context"
	"strings"
	"sync"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/channel/rpc/internal/svc"
	"trade_go/app/channel/rpc/pb"
)

// RefreshAllChannelBalancesLogic 一键批量并发刷新所有启用中通道子商户（MID）的上游实时余额快照。
type RefreshAllChannelBalancesLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewRefreshAllChannelBalancesLogic 创建通道余额批量刷新处理器。
func NewRefreshAllChannelBalancesLogic(ctx context.Context, svcCtx *svc.ServiceContext) *RefreshAllChannelBalancesLogic {
	return &RefreshAllChannelBalancesLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// RefreshAllChannelBalances 收集启用中账号的币种清单并受限并发（上限 5 路）调用 QueryBalance 刷新 t_channel_balance。
func (l *RefreshAllChannelBalancesLogic) RefreshAllChannelBalances(in *pb.RefreshAllChannelBalancesReq) (*pb.RefreshAllChannelBalancesResp, error) {
	type targetRow struct {
		ChannelCode string `db:"channel_code"`
		AccountCode string `db:"account_code"`
		Currency    string `db:"currency"`
	}

	var (
		where []string
		args  []any
	)
	where = append(where, "a.`status` = 1", "c.`status` = 1")
	if ch := strings.TrimSpace(in.ChannelCode); ch != "" {
		where = append(where, "a.`channel_code` = ?")
		args = append(args, ch)
	}
	if ccy := strings.ToUpper(strings.TrimSpace(in.Currency)); ccy != "" {
		where = append(where, "p.`currency` = ?")
		args = append(args, ccy)
	}

	// 合并产品表启用的币种与账号结算币种，去重形成待刷新 (channel_code, account_code, currency) 集合
	q := "SELECT DISTINCT a.`channel_code`, a.`account_code`, p.`currency` " +
		"FROM `t_channel_account` a " +
		"INNER JOIN `t_channel` c ON a.`channel_id` = c.`id` " +
		"INNER JOIN `t_channel_product` p ON p.`channel_account_id` = a.`id` AND p.`status` = 1 " +
		"WHERE " + strings.Join(where, " AND ") + " ORDER BY a.`channel_code` ASC, a.`account_code` ASC, p.`currency` ASC"

	var targets []targetRow
	if err := l.svcCtx.DB.QueryRowsCtx(l.ctx, &targets, q, args...); err != nil {
		return nil, status.Errorf(codes.Internal, "query active accounts for balance refresh failed: %v", err)
	}
	if len(targets) == 0 {
		return &pb.RefreshAllChannelBalancesResp{}, nil
	}

	results := make([]*pb.RefreshBalanceItemResult, len(targets))
	sem := make(chan struct{}, 5) // 限制最大并发 5 路，避免上游限流
	var wg sync.WaitGroup
	for i, tgt := range targets {
		wg.Add(1)
		go func(idx int, t targetRow) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			qLogic := NewQueryBalanceLogic(l.ctx, l.svcCtx)
			qResp, qErr := qLogic.QueryBalance(&pb.QueryBalanceReq{
				ChannelCode: t.ChannelCode,
				AccountCode: t.AccountCode,
				Currency:    t.Currency,
				OperatorId:  in.OperatorId,
			})
			item := &pb.RefreshBalanceItemResult{
				ChannelCode: t.ChannelCode,
				AccountCode: t.AccountCode,
				Currency:    t.Currency,
			}
			if qErr != nil {
				item.Success = false
				item.ErrorMsg = qErr.Error()
			} else {
				item.Success = true
				if qResp != nil {
					item.Available = qResp.Available
				}
			}
			results[idx] = item
		}(i, tgt)
	}
	wg.Wait()

	out := &pb.RefreshAllChannelBalancesResp{
		Total:   int64(len(results)),
		Results: results,
	}
	for _, r := range results {
		if r == nil {
			out.Skipped++
			continue
		}
		if r.Success {
			out.Succeeded++
		} else {
			out.Failed++
		}
	}
	return out, nil
}
