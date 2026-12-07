package logic

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/charliswen/trade_go/app/merchant/domain"
	"github.com/charliswen/trade_go/app/merchant/model"
	"github.com/charliswen/trade_go/app/merchant/rpc/internal/svc"
	"github.com/charliswen/trade_go/app/merchant/rpc/pb"
	"github.com/charliswen/trade_go/pkg/outbox"
)

// UpdateMerchantPortalIPLogic 负责独立更新商户后台登录 IP 白名单（对应 AccessPortalIPManage 权限）。
type UpdateMerchantPortalIPLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewUpdateMerchantPortalIPLogic 创建商户后台登录 IP 白名单更新逻辑处理器。
func NewUpdateMerchantPortalIPLogic(ctx context.Context, svcCtx *svc.ServiceContext) *UpdateMerchantPortalIPLogic {
	return &UpdateMerchantPortalIPLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// UpdateMerchantPortalIP 校验并规范化 IP/CIDR 白名单，更新主表并写入变更审计与 Outbox 事件，随后失效缓存。
func (l *UpdateMerchantPortalIPLogic) UpdateMerchantPortalIP(in *pb.UpdateMerchantPortalIPReq) (*pb.UpdateMerchantPortalIPResp, error) {
	if in.MerchantId == 0 {
		return nil, status.Error(codes.InvalidArgument, "merchant_id is required")
	}
	normalized, err := domain.NormalizeAndValidateIPWhitelist(in.IpWhitelist)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	if in.EnableIpWhitelist && normalized == "" {
		return nil, status.Error(codes.InvalidArgument, "ip_whitelist is required when enable_ip_whitelist is true")
	}

	current, err := l.svcCtx.MerchantModel.FindOne(l.ctx, int64(in.MerchantId))
	if err != nil {
		if errors.Is(err, model.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "merchant not found")
		}
		return nil, status.Errorf(codes.Internal, "query merchant failed: %v", err)
	}

	newEnable := boolToInt64(in.EnableIpWhitelist)
	beforeVal := truncateAuditValue(nullableString(current.IpWhitelist), 64)
	afterVal := truncateAuditValue(normalized, 64)
	reason := fmt.Sprintf("enable_ip_whitelist: %d -> %d", current.EnableIpWhitelist, newEnable)

	err = l.svcCtx.DB.TransactCtx(l.ctx, func(ctx context.Context, session sqlx.Session) error {
		if _, err := session.ExecCtx(ctx,
			"UPDATE t_merchant SET enable_ip_whitelist = ?, ip_whitelist = ? WHERE id = ?",
			newEnable, normalized, current.Id,
		); err != nil {
			return err
		}

		if _, err := session.ExecCtx(ctx,
			`INSERT INTO t_merchant_status_log
				(target_type, target_id, merchant_id, field_name, before_value, after_value, trigger_type, operator_id, reason)
			 VALUES (1, ?, ?, 'ip_whitelist', ?, ?, 2, ?, ?)`,
			current.Id, current.Id, beforeVal, afterVal, in.OperatorId, reason,
		); err != nil {
			return err
		}

		eventID := l.svcCtx.IDGen.Next("EV")
		return outbox.InsertSessionTx(ctx, session, eventID, "trade.merchant.portal_ip_updated", current.MerchantNo, map[string]any{
			"merchant_id":         current.Id,
			"merchant_no":         current.MerchantNo,
			"enable_ip_whitelist": in.EnableIpWhitelist,
			"operator_id":         in.OperatorId,
			"client_ip":           strings.TrimSpace(in.ClientIp),
		})
	})
	if err != nil {
		return nil, status.Errorf(codes.Internal, "update merchant portal ip whitelist failed: %v", err)
	}

	if evictErr := l.svcCtx.MerchantModel.EvictCache(l.ctx, current.Id, current.MerchantNo); evictErr != nil {
		l.Errorf("evict merchant cache after portal ip update failed: merchant_id=%d err=%v", current.Id, evictErr)
	}

	return &pb.UpdateMerchantPortalIPResp{
		EnableIpWhitelist: in.EnableIpWhitelist,
		IpWhitelist:       normalized,
	}, nil
}

// truncateAuditValue 将审计字段快照安全截断至指定字节上限（适配 t_merchant_status_log.before_value/after_value）。
func truncateAuditValue(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	if maxLen <= 3 {
		return s[:maxLen]
	}
	return s[:maxLen-3] + "..."
}
