package logic

import (
	"context"
	"strings"
	"time"

	sq "github.com/Masterminds/squirrel"
	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/channel/model"
	"trade_go/app/channel/rpc/internal/svc"
	"trade_go/app/channel/rpc/pb"
	"trade_go/pkg/dbx"
)

// ListChannelAccountsLogic 处理后台通道子商户（MID）账号列表查询，严禁返回任何明文密钥。
type ListChannelAccountsLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewListChannelAccountsLogic 创建通道子商户列表查询处理器。
func NewListChannelAccountsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListChannelAccountsLogic {
	return &ListChannelAccountsLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ListChannelAccounts 按所属通道编码与状态查询全部子商户账号信息（仅返回脱敏状态与非敏感 extra_config）。
func (l *ListChannelAccountsLogic) ListChannelAccounts(in *pb.ListChannelAccountsReq) (*pb.ListChannelAccountsResp, error) {
	cond := sq.And{}
	if ch := strings.TrimSpace(in.ChannelCode); ch != "" {
		cond = append(cond, sq.Eq{"channel_code": ch})
	}
	if in.Status > 0 {
		cond = append(cond, sq.Eq{"status": in.Status})
	}

	querySQL, args, err := dbx.Builder().
		Select("id", "account_code", "channel_id", "channel_code", "account_name", "mid",
			"mcc_whitelist", "credentials_ciphertext", "extra_config", "egress_proxy",
			"domain_pool_id", "proxy_pool_id", "settlement_currency", "settle_cycle", "daily_limit", "monthly_limit",
			"limit_currency", "limit_timezone", "weight", "polling_min", "polling_max",
			"polling_round_limit", "polling_force_drain", "linked_payout_account_id",
			"sync_order_enabled", "sync_order_interval_sec", "sync_balance_enabled", "sync_balance_interval_sec",
			"status", "remark", "created_at", "updated_at").
		From("t_channel_account").
		Where(cond).
		OrderBy("id DESC").
		ToSql()
	if err != nil {
		return nil, status.Errorf(codes.Internal, "build list accounts sql failed: %v", err)
	}

	var rows []*model.TChannelAccount
	if err := l.svcCtx.DB.QueryRowsCtx(l.ctx, &rows, querySQL, args...); err != nil {
		return nil, status.Errorf(codes.Internal, "list channel accounts failed: %v", err)
	}

	items := make([]*pb.ChannelAccountInfo, 0, len(rows))
	for _, r := range rows {
		items = append(items, buildChannelAccountInfo(r))
	}
	return &pb.ListChannelAccountsResp{Items: items}, nil
}

// buildChannelAccountInfo 将 t_channel_account 数据行转为 pb.ChannelAccountInfo（严禁暴露明文凭据）。
func buildChannelAccountInfo(r *model.TChannelAccount) *pb.ChannelAccountInfo {
	return &pb.ChannelAccountInfo{
		Id:                 uint64(r.Id),
		AccountCode:        r.AccountCode,
		ChannelId:          uint64(r.ChannelId),
		ChannelCode:        r.ChannelCode,
		AccountName:        r.AccountName,
		Mid:                r.Mid,
		HasCredentials:     r.CredentialsCiphertext.Valid && strings.TrimSpace(r.CredentialsCiphertext.String) != "",
		ExtraConfigJson:    r.ExtraConfig.String,
		EgressProxy:        r.EgressProxy,
		SettlementCurrency: r.SettlementCurrency,
		DailyLimit:         r.DailyLimit.String(),
		MonthlyLimit:       r.MonthlyLimit.String(),
		LimitCurrency:      r.LimitCurrency,
		LimitTimezone:      r.LimitTimezone,
		Weight:                r.Weight,
		Status:                int32(r.Status),
		Remark:                r.Remark,
		CreatedAt:             r.CreatedAt.UTC().Format(time.RFC3339),
		ProxyPoolId:           uint64(r.ProxyPoolId),
		PollingMin:            r.PollingMin.String(),
		PollingMax:            r.PollingMax.String(),
		PollingRoundLimit:     r.PollingRoundLimit.String(),
		PollingForceDrain:      r.PollingForceDrain == 1,
		LinkedPayoutAccountId:  uint64(r.LinkedPayoutAccountId),
		SyncOrderEnabled:       r.SyncOrderEnabled == 1,
		SyncOrderIntervalSec:   int32(r.SyncOrderIntervalSec),
		SyncBalanceEnabled:     r.SyncBalanceEnabled == 1,
		SyncBalanceIntervalSec: int32(r.SyncBalanceIntervalSec),
		SettleCycle:            r.SettleCycle,
	}
}
