package logic

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	sq "github.com/Masterminds/squirrel"
	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/channel/governor"
	"trade_go/app/channel/model"
	"trade_go/app/channel/rpc/internal/svc"
	"trade_go/app/channel/rpc/pb"
	"trade_go/pkg/dbx"
	"trade_go/pkg/payutil"
)

// ListChannelAccountsLogic 处理后台通道子商户（MID）账号列表查询，严禁返回任何明文密钥，
// 并聚合返回所属适配器、启用产品数、开通币种、实时余额摘要及今日限额使用率。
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

// ListChannelAccounts 支持按通道编码、状态、币种、适配器编码与关键词筛选及可选分页，并聚合通道与余额/限额观测数据。
func (l *ListChannelAccountsLogic) ListChannelAccounts(in *pb.ListChannelAccountsReq) (*pb.ListChannelAccountsResp, error) {
	cond := sq.And{}
	if ch := strings.TrimSpace(in.ChannelCode); ch != "" {
		cond = append(cond, sq.Eq{"a.channel_code": ch})
	}
	if in.Status > 0 {
		cond = append(cond, sq.Eq{"a.status": in.Status})
	}
	if adp := strings.ToLower(strings.TrimSpace(in.AdapterCode)); adp != "" {
		cond = append(cond, sq.Eq{"c.adapter_code": adp})
	}
	if ccy := payutil.NormalizeCurrencyCode(in.Currency); ccy != "" {
		cond = append(cond, sq.Expr(
			"(a.settlement_currency = ? OR EXISTS (SELECT 1 FROM t_channel_product p WHERE p.channel_account_id = a.id AND p.currency = ? AND p.status = 1))",
			ccy, ccy,
		))
	}
	if kw := strings.TrimSpace(in.Keyword); kw != "" {
		like := "%" + kw + "%"
		cond = append(cond, sq.Or{
			sq.Like{"a.account_code": like},
			sq.Like{"a.account_name": like},
			sq.Like{"a.channel_code": like},
			sq.Like{"a.mid": like},
			sq.Like{"c.channel_name": like},
		})
	}

	countSQL, countArgs, err := dbx.Builder().
		Select("COUNT(1)").
		From("t_channel_account a").
		LeftJoin("t_channel c ON a.channel_id = c.id").
		Where(cond).
		ToSql()
	if err != nil {
		return nil, status.Errorf(codes.Internal, "build count accounts sql failed: %v", err)
	}
	var total int64
	if err := l.svcCtx.DB.QueryRowCtx(l.ctx, &total, countSQL, countArgs...); err != nil {
		return nil, status.Errorf(codes.Internal, "count channel accounts failed: %v", err)
	}
	if total == 0 {
		return &pb.ListChannelAccountsResp{Total: 0}, nil
	}

	sb := dbx.Builder().
		Select(
			"a.id", "a.account_code", "a.channel_id", "a.channel_code", "a.account_name", "a.mid",
			"a.mcc_whitelist", "a.credentials_ciphertext", "a.extra_config", "a.egress_proxy",
			"a.domain_pool_id", "a.proxy_pool_id", "a.settlement_currency", "a.settle_cycle",
			"a.daily_limit", "a.monthly_limit", "a.limit_currency", "a.limit_timezone", "a.weight",
			"a.polling_min", "a.polling_max", "a.polling_round_limit", "a.polling_force_drain",
			"a.linked_payout_account_id", "a.sync_order_enabled", "a.sync_order_interval_sec",
			"a.sync_balance_enabled", "a.sync_balance_interval_sec", "a.status", "a.remark",
			"a.created_at", "a.updated_at",
		).
		From("t_channel_account a").
		LeftJoin("t_channel c ON a.channel_id = c.id").
		Where(cond).
		OrderBy("a.id DESC")
	if in.Page > 0 || in.PageSize > 0 {
		_, size, offset := (dbx.PageReq{Page: in.Page, PageSize: in.PageSize}).Normalize()
		sb = sb.Limit(size).Offset(offset)
	}

	querySQL, args, err := sb.ToSql()
	if err != nil {
		return nil, status.Errorf(codes.Internal, "build list accounts sql failed: %v", err)
	}

	var rows []*model.TChannelAccount
	if err := l.svcCtx.DB.QueryRowsCtx(l.ctx, &rows, querySQL, args...); err != nil {
		return nil, status.Errorf(codes.Internal, "list channel accounts failed: %v", err)
	}

	// 批量聚合所属通道元信息、启用产品币种与余额快照（消除 N+1）
	accIDs := make([]int64, 0, len(rows))
	chIDSet := make(map[int64]struct{}, len(rows))
	for _, r := range rows {
		accIDs = append(accIDs, r.Id)
		if r.ChannelId > 0 {
			chIDSet[r.ChannelId] = struct{}{}
		}
	}

	type chBrief struct {
		Id          int64  `db:"id"`
		ChannelName string `db:"channel_name"`
		AdapterCode string `db:"adapter_code"`
	}
	chMap := make(map[int64]chBrief, len(chIDSet))
	if len(chIDSet) > 0 {
		chIDs := make([]int64, 0, len(chIDSet))
		for id := range chIDSet {
			chIDs = append(chIDs, id)
		}
		if cSQL, cArgs, cErr := dbx.Builder().Select("id", "channel_name", "adapter_code").From("t_channel").Where(sq.Eq{"id": chIDs}).ToSql(); cErr == nil {
			var chRows []chBrief
			if l.svcCtx.DB.QueryRowsCtx(l.ctx, &chRows, cSQL, cArgs...) == nil {
				for _, cr := range chRows {
					chMap[cr.Id] = cr
				}
			}
		}
	}

	type prodAgg struct {
		AccountID int64  `db:"channel_account_id"`
		Currency  string `db:"currency"`
	}
	prodCountByAcc := make(map[int64]int32, len(accIDs))
	ccySetByAcc := make(map[int64]map[string]struct{}, len(accIDs))
	if len(accIDs) > 0 {
		if pSQL, pArgs, pErr := dbx.Builder().
			Select("channel_account_id", "currency").
			From("t_channel_product").
			Where(sq.And{sq.Eq{"channel_account_id": accIDs}, sq.Eq{"status": 1}}).
			ToSql(); pErr == nil {
			var pRows []prodAgg
			if l.svcCtx.DB.QueryRowsCtx(l.ctx, &pRows, pSQL, pArgs...) == nil {
				for _, pr := range pRows {
					prodCountByAcc[pr.AccountID]++
					if ccy := strings.ToUpper(strings.TrimSpace(pr.Currency)); ccy != "" {
						if ccySetByAcc[pr.AccountID] == nil {
							ccySetByAcc[pr.AccountID] = make(map[string]struct{})
						}
						ccySetByAcc[pr.AccountID][ccy] = struct{}{}
					}
				}
			}
		}
	}

	type balAgg struct {
		AccountID        int64           `db:"channel_account_id"`
		Currency         string          `db:"currency"`
		AvailableBalance decimal.Decimal `db:"available_balance"`
	}
	balPartsByAcc := make(map[int64][]string, len(accIDs))
	if len(accIDs) > 0 {
		if bSQL, bArgs, bErr := dbx.Builder().
			Select("channel_account_id", "currency", "available_balance").
			From("t_channel_balance").
			Where(sq.And{sq.Eq{"channel_account_id": accIDs}, sq.Eq{"last_query_status": 1}}).
			OrderBy("currency ASC").
			ToSql(); bErr == nil {
			var bRows []balAgg
			if l.svcCtx.DB.QueryRowsCtx(l.ctx, &bRows, bSQL, bArgs...) == nil {
				for _, br := range bRows {
					balPartsByAcc[br.AccountID] = append(balPartsByAcc[br.AccountID],
						fmt.Sprintf("%s %s", strings.ToUpper(strings.TrimSpace(br.Currency)), br.AvailableBalance.StringFixed(2)))
				}
			}
		}
	}

	hundred := decimal.NewFromInt(100)
	items := make([]*pb.ChannelAccountInfo, 0, len(rows))
	for _, r := range rows {
		info := buildChannelAccountInfo(r)
		if ch, ok := chMap[r.ChannelId]; ok {
			info.AdapterCode = ch.AdapterCode
			info.ChannelName = ch.ChannelName
		}
		info.ActiveProductCount = prodCountByAcc[r.Id]
		if cset := ccySetByAcc[r.Id]; len(cset) > 0 {
			ccys := make([]string, 0, len(cset))
			for c := range cset {
				ccys = append(ccys, c)
			}
			sort.Strings(ccys)
			info.ActiveCurrencies = ccys
		}
		if parts := balPartsByAcc[r.Id]; len(parts) > 0 {
			info.AvailableBalanceSummary = strings.Join(parts, " / ")
		}
		if l.svcCtx.QuotaTracker != nil {
			if used, uErr := l.svcCtx.QuotaTracker.GetDailyUsed(l.ctx, governor.QuotaScopeAccount, r.Id, r.LimitTimezone); uErr == nil {
				info.DailyUsedAmount = used.StringFixed(2)
				if r.DailyLimit.IsPositive() {
					pct := used.Mul(hundred).Div(r.DailyLimit).Round(2)
					info.DailyUsedPct = pct.StringFixed(2)
				}
			}
		}
		items = append(items, info)
	}
	return &pb.ListChannelAccountsResp{Items: items, Total: total}, nil
}

// buildChannelAccountInfo 将 t_channel_account 数据行转为 pb.ChannelAccountInfo（严禁暴露明文凭据）。
func buildChannelAccountInfo(r *model.TChannelAccount) *pb.ChannelAccountInfo {
	return &pb.ChannelAccountInfo{
		Id:                     uint64(r.Id),
		AccountCode:            r.AccountCode,
		ChannelId:              uint64(r.ChannelId),
		ChannelCode:            r.ChannelCode,
		AccountName:            r.AccountName,
		Mid:                    r.Mid,
		HasCredentials:         r.CredentialsCiphertext.Valid && strings.TrimSpace(r.CredentialsCiphertext.String) != "",
		ExtraConfigJson:        r.ExtraConfig.String,
		EgressProxy:            r.EgressProxy,
		SettlementCurrency:     r.SettlementCurrency,
		DailyLimit:             r.DailyLimit.String(),
		MonthlyLimit:           r.MonthlyLimit.String(),
		LimitCurrency:          r.LimitCurrency,
		LimitTimezone:          r.LimitTimezone,
		Weight:                 r.Weight,
		Status:                 int32(r.Status),
		Remark:                 r.Remark,
		CreatedAt:              r.CreatedAt.UTC().Format(time.RFC3339),
		ProxyPoolId:            uint64(r.ProxyPoolId),
		PollingMin:             r.PollingMin.String(),
		PollingMax:             r.PollingMax.String(),
		PollingRoundLimit:      r.PollingRoundLimit.String(),
		PollingForceDrain:      r.PollingForceDrain == 1,
		LinkedPayoutAccountId:  uint64(r.LinkedPayoutAccountId),
		SyncOrderEnabled:       r.SyncOrderEnabled == 1,
		SyncOrderIntervalSec:   int32(r.SyncOrderIntervalSec),
		SyncBalanceEnabled:     r.SyncBalanceEnabled == 1,
		SyncBalanceIntervalSec: int32(r.SyncBalanceIntervalSec),
		SettleCycle:            r.SettleCycle,
	}
}
