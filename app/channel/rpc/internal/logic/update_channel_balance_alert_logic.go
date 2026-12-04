package logic

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/charliswen/trade_go/app/channel/model"
	"github.com/charliswen/trade_go/app/channel/rpc/internal/svc"
	"github.com/charliswen/trade_go/app/channel/rpc/pb"
	"github.com/charliswen/trade_go/pkg/payutil"
)

// UpdateChannelBalanceAlertLogic 负责为指定通道子商户账号与币种配置低水位余额预警阈值。
type UpdateChannelBalanceAlertLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewUpdateChannelBalanceAlertLogic 创建渠道余额预警阈值配置处理器。
func NewUpdateChannelBalanceAlertLogic(ctx context.Context, svcCtx *svc.ServiceContext) *UpdateChannelBalanceAlertLogic {
	return &UpdateChannelBalanceAlertLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// UpdateChannelBalanceAlert 幂等更新 t_channel_balance.alert_threshold（记录不存在时自动建档）并写审计日志。
func (l *UpdateChannelBalanceAlertLogic) UpdateChannelBalanceAlert(in *pb.UpdateChannelBalanceAlertReq) (*pb.UpdateChannelBalanceAlertResp, error) {
	accCode := strings.TrimSpace(in.AccountCode)
	ccy := payutil.NormalizeCurrencyCode(in.Currency)
	if accCode == "" || ccy == "" {
		return nil, status.Error(codes.InvalidArgument, "account_code and valid ISO currency are required")
	}
	threshold, err := parseOptionalDecimal(in.AlertThreshold)
	if err != nil || threshold.IsNegative() {
		return nil, status.Errorf(codes.InvalidArgument, "invalid alert_threshold %q", in.AlertThreshold)
	}

	acc, err := l.svcCtx.AccountModel.FindOneByAccountCode(l.ctx, accCode)
	if err != nil {
		if errors.Is(err, model.ErrNotFound) {
			return nil, status.Errorf(codes.NotFound, "channel account %q not found", accCode)
		}
		return nil, status.Errorf(codes.Internal, "query channel account failed: %v", err)
	}

	existing, findErr := l.svcCtx.BalanceModel.FindOneByChannelAccountIdCurrency(l.ctx, acc.Id, ccy)
	if findErr != nil && !errors.Is(findErr, model.ErrNotFound) {
		return nil, status.Errorf(codes.Internal, "query channel balance failed: %v", findErr)
	}

	var row *model.TChannelBalance
	var beforeSnap string
	action := "CREATE"
	if existing == nil {
		row = &model.TChannelBalance{
			ChannelId:          acc.ChannelId,
			ChannelCode:        acc.ChannelCode,
			ChannelAccountId:   acc.Id,
			AccountCode:        acc.AccountCode,
			Currency:           ccy,
			AlertThreshold:     threshold,
			AutoQuerySupported: 1,
		}
		res, err := l.svcCtx.BalanceModel.Insert(l.ctx, row)
		if err != nil {
			return nil, status.Errorf(codes.Internal, "insert channel balance alert failed: %v", err)
		}
		if id, err := res.LastInsertId(); err == nil {
			row.Id = id
		}
	} else {
		action = "UPDATE"
		if b, err := json.Marshal(existing); err == nil {
			beforeSnap = string(b)
		}
		row = existing
		row.AlertThreshold = threshold
		if err := l.svcCtx.BalanceModel.Update(l.ctx, row); err != nil {
			return nil, status.Errorf(codes.Internal, "update channel balance alert failed: %v", err)
		}
	}

	if l.svcCtx.AuditLogModel != nil {
		afterBytes, _ := json.Marshal(row)
		_, _ = l.svcCtx.AuditLogModel.Insert(l.ctx, &model.TChannelAuditLog{
			TargetType:    6,
			TargetId:      row.Id,
			ChannelCode:   acc.ChannelCode,
			Action:        action,
			BeforeData:    nullString(beforeSnap),
			AfterData:     nullString(string(afterBytes)),
			TriggerSource: 2,
			OperatorId:    int64(in.OperatorId),
			Reason:        strings.TrimSpace(in.Reason),
		})
	}

	if reloaded, err := l.svcCtx.BalanceModel.FindOneByChannelAccountIdCurrency(l.ctx, acc.Id, ccy); err == nil && reloaded != nil {
		row = reloaded
	}
	return &pb.UpdateChannelBalanceAlertResp{Balance: buildChannelBalanceInfo(row)}, nil
}
