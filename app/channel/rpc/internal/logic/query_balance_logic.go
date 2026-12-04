package logic

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/charliswen/trade_go/app/channel/adapter"
	"github.com/charliswen/trade_go/app/channel/model"
	"github.com/charliswen/trade_go/app/channel/rpc/internal/svc"
	"github.com/charliswen/trade_go/app/channel/rpc/pb"
	"github.com/charliswen/trade_go/pkg/outbox"
)

// QueryBalanceLogic 负责通过 Dispatcher 自动加载通道配置实时查询上游渠道四维余额，
// 并同步落库 t_channel_balance 快照、检查低水位阈值触发运维告警 Outbox。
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

// QueryBalance 按自定义通道/账号编码查询四维余额，自动刷新快照表并检测低水位预警。
func (l *QueryBalanceLogic) QueryBalance(in *pb.QueryBalanceReq) (*pb.QueryBalanceResp, error) {
	targetCode := resolveTargetCode(in.AccountCode, in.ChannelCode)
	if targetCode == "" {
		return nil, status.Error(codes.InvalidArgument, "channel_code or account_code is required")
	}
	reqCcy := strings.ToUpper(strings.TrimSpace(in.Currency))

	// 预先定位数据库子商户账号（用于落库余额快照与读取低水位告警阈值）
	var acc *model.TChannelAccount
	if l.svcCtx.AccountModel != nil && strings.TrimSpace(in.AccountCode) != "" {
		if loaded, err := l.svcCtx.AccountModel.FindOneByAccountCode(l.ctx, strings.TrimSpace(in.AccountCode)); err == nil {
			acc = loaded
		}
	}

	now := time.Now().UTC()
	resp, callErr := l.svcCtx.Dispatcher.QueryBalance(l.ctx, targetCode, adapter.BalanceRequest{
		Currency: reqCcy,
	})
	if callErr != nil {
		// 即使上游不支持或查询失败，也刷新快照表的最近查询状态与失败原因，便于后台排障
		if acc != nil && reqCcy != "" {
			qStatus := int64(2) // 2: 失败
			autoSup := int64(1)
			if errors.Is(callErr, adapter.ErrNotSupported) {
				qStatus = 3 // 3: 不支持
				autoSup = 0
			}
			l.persistBalanceSnapshot(acc, reqCcy, nil, autoSup, qStatus, callErr.Error(), now, in.OperatorId)
		}
		if grpcErr := mapAdapterErr(targetCode, callErr); grpcErr != nil {
			return nil, grpcErr
		}
		return nil, status.Errorf(codes.Unavailable, "query balance upstream error: %v", callErr)
	}
	if resp == nil {
		return &pb.QueryBalanceResp{}, nil
	}

	effCcy := strings.ToUpper(strings.TrimSpace(resp.Currency))
	if effCcy == "" {
		effCcy = reqCcy
	}
	refreshedAt := formatTimePtr(resp.UpdatedAt)
	if refreshedAt == "" {
		refreshedAt = now.Format(time.RFC3339)
	}

	alertThreshold := decimal.Zero
	lowAlert := false
	if acc != nil && effCcy != "" {
		alertThreshold, lowAlert = l.persistBalanceSnapshot(acc, effCcy, resp, 1, 1, "", now, in.OperatorId)
	}

	return &pb.QueryBalanceResp{
		Currency:        effCcy,
		Total:           resp.Total.String(),
		Available:       resp.Available.String(),
		Frozen:          resp.Frozen.String(),
		Pending:         resp.Unsettled.String(),
		RefreshedAt:     refreshedAt,
		AlertThreshold:  alertThreshold.String(),
		LowBalanceAlert: lowAlert,
	}, nil
}

// persistBalanceSnapshot 将本次查询结果幂等写入 t_channel_balance；
// 当查询成功且 available < alert_threshold (>0) 时自动写入审计日志与 Outbox 预警事件。
func (l *QueryBalanceLogic) persistBalanceSnapshot(
	acc *model.TChannelAccount,
	currency string,
	bal *adapter.BalanceResponse,
	autoSupported, queryStatus int64,
	queryErr string,
	now time.Time,
	operatorID uint64,
) (decimal.Decimal, bool) {
	if l.svcCtx.BalanceModel == nil || acc == nil {
		return decimal.Zero, false
	}

	existing, err := l.svcCtx.BalanceModel.FindOneByChannelAccountIdCurrency(l.ctx, acc.Id, currency)
	if err != nil && !errors.Is(err, model.ErrNotFound) {
		l.Errorf("load t_channel_balance failed: account=%s currency=%s err=%v", acc.AccountCode, currency, err)
		return decimal.Zero, false
	}

	row := &model.TChannelBalance{
		ChannelId:          acc.ChannelId,
		ChannelCode:        acc.ChannelCode,
		ChannelAccountId:   acc.Id,
		AccountCode:        acc.AccountCode,
		Currency:           currency,
		AutoQuerySupported: autoSupported,
		LastQueryStatus:    queryStatus,
		LastQueryError:     truncateStr(queryErr, 250),
		LastQueryAt:        sql.NullTime{Time: now, Valid: true},
	}
	if existing != nil {
		row.Id = existing.Id
		row.TotalBalance = existing.TotalBalance
		row.AvailableBalance = existing.AvailableBalance
		row.FrozenBalance = existing.FrozenBalance
		row.PendingBalance = existing.PendingBalance
		row.AlertThreshold = existing.AlertThreshold
		row.LastSuccessAt = existing.LastSuccessAt
	}
	if bal != nil && queryStatus == 1 {
		row.TotalBalance = bal.Total
		row.AvailableBalance = bal.Available
		row.FrozenBalance = bal.Frozen
		row.PendingBalance = bal.Unsettled
		row.LastSuccessAt = sql.NullTime{Time: now, Valid: true}
	}

	if existing == nil {
		if res, insErr := l.svcCtx.BalanceModel.Insert(l.ctx, row); insErr != nil {
			l.Errorf("insert t_channel_balance failed: %v", insErr)
			return row.AlertThreshold, false
		} else if id, idErr := res.LastInsertId(); idErr == nil {
			row.Id = id
		}
	} else {
		if updErr := l.svcCtx.BalanceModel.Update(l.ctx, row); updErr != nil {
			l.Errorf("update t_channel_balance failed: %v", updErr)
			return row.AlertThreshold, false
		}
	}

	lowAlert := queryStatus == 1 && row.AlertThreshold.IsPositive() && row.AvailableBalance.LessThan(row.AlertThreshold)
	if lowAlert {
		payload := map[string]any{
			"channel_code":      row.ChannelCode,
			"account_id":        row.ChannelAccountId,
			"account_code":      row.AccountCode,
			"currency":          row.Currency,
			"available_balance": row.AvailableBalance.String(),
			"total_balance":     row.TotalBalance.String(),
			"alert_threshold":   row.AlertThreshold.String(),
		}
		if l.svcCtx.AuditLogModel != nil {
			snap, _ := json.Marshal(payload)
			_, _ = l.svcCtx.AuditLogModel.Insert(l.ctx, &model.TChannelAuditLog{
				TargetType:    6, // 6: 渠道余额
				TargetId:      row.Id,
				ChannelCode:   row.ChannelCode,
				Action:        "BALANCE_LOW_ALERT",
				AfterData:     nullString(string(snap)),
				TriggerSource: 1, // 1: 系统自动检测
				OperatorId:    int64(operatorID),
				Reason:        "available balance below alert_threshold",
			})
		}
		if l.svcCtx.DB != nil && l.svcCtx.IDGen != nil {
			eventID := l.svcCtx.IDGen.Next("EV")
			if oErr := outbox.InsertSessionTx(l.ctx, l.svcCtx.DB, eventID, "trade.channel.balance_low", row.AccountCode, payload); oErr != nil {
				l.Errorf("insert balance_low outbox event failed: %v", oErr)
			}
		}
	}
	return row.AlertThreshold, lowAlert
}

func truncateStr(s string, maxLen int) string {
	s = strings.TrimSpace(s)
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen]
}
