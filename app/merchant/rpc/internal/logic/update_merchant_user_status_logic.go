package logic

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"strings"

	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/charliswen/trade_go/app/merchant/model"
	"github.com/charliswen/trade_go/app/merchant/rpc/internal/svc"
	"github.com/charliswen/trade_go/app/merchant/rpc/pb"
	"github.com/charliswen/trade_go/pkg/dbx"
	"github.com/charliswen/trade_go/pkg/outbox"
)

// UpdateMerchantUserStatusLogic 负责变更商户子账号状态（1正常/2禁用/3冻结），并在启用时清零失败计数。
type UpdateMerchantUserStatusLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewUpdateMerchantUserStatusLogic 创建商户子账号状态更新逻辑处理器。
func NewUpdateMerchantUserStatusLogic(ctx context.Context, svcCtx *svc.ServiceContext) *UpdateMerchantUserStatusLogic {
	return &UpdateMerchantUserStatusLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// UpdateMerchantUserStatus 以 CAS 方式变更子账号状态，恢复正常时同步清零失败次数并清空冻结原因，
// 写状态变更审计日志与 Outbox 事件后失效行缓存。
func (l *UpdateMerchantUserStatusLogic) UpdateMerchantUserStatus(in *pb.UpdateMerchantUserStatusReq) (*pb.UpdateMerchantUserStatusResp, error) {
	if in.MerchantId == 0 || in.UserId == 0 || in.TargetStatus < 1 || in.TargetStatus > 3 {
		return nil, status.Error(codes.InvalidArgument, "invalid merchant_id, user_id or target_status")
	}

	current, err := l.svcCtx.UserModel.FindOne(l.ctx, int64(in.UserId))
	if err != nil {
		if errors.Is(err, model.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "merchant user not found")
		}
		return nil, status.Errorf(codes.Internal, "query merchant user failed: %v", err)
	}
	if current.MerchantId != int64(in.MerchantId) {
		return nil, status.Error(codes.NotFound, "merchant user not found for this merchant")
	}

	beforeStatus := int32(current.Status)
	// 若目标状态与当前状态一致且无需清零失败计数/冻结原因，幂等返回，避免 MySQL 0 行受影响误报冲突。
	if beforeStatus == in.TargetStatus &&
		(in.TargetStatus != 1 || (current.PwdFailed == 0 && current.FundsPwdFailed == 0 && current.GaFailed == 0 && current.FrozenReason == "")) {
		return &pb.UpdateMerchantUserStatusResp{
			BeforeStatus: beforeStatus,
			AfterStatus:  in.TargetStatus,
		}, nil
	}

	reason := strings.TrimSpace(in.Reason)
	err = l.svcCtx.DB.TransactCtx(l.ctx, func(ctx context.Context, session sqlx.Session) error {
		var res sql.Result
		switch in.TargetStatus {
		case 1:
			// 解冻/启用时自动清零全部认证连续失败次数与冻结原因。
			res, err = session.ExecCtx(ctx,
				`UPDATE t_merchant_user
				 SET status = 1, pwd_failed = 0, funds_pwd_failed = 0, ga_failed = 0, frozen_reason = ''
				 WHERE id = ? AND merchant_id = ? AND status = ?`,
				current.Id, current.MerchantId, beforeStatus,
			)
		case 3:
			frozenReason := truncateAuditValue(reason, 128)
			res, err = session.ExecCtx(ctx,
				`UPDATE t_merchant_user
				 SET status = 3, frozen_reason = ?
				 WHERE id = ? AND merchant_id = ? AND status = ?`,
				frozenReason, current.Id, current.MerchantId, beforeStatus,
			)
		default: // 2: 禁用
			res, err = session.ExecCtx(ctx,
				`UPDATE t_merchant_user
				 SET status = 2
				 WHERE id = ? AND merchant_id = ? AND status = ?`,
				current.Id, current.MerchantId, beforeStatus,
			)
		}
		if err != nil {
			return err
		}
		if err := dbx.RequireRowsAffected(res, 1, status.Error(codes.Aborted, "concurrent merchant user status update")); err != nil {
			return err
		}

		// target_type=2 表示商户子账号，trigger_type=2 表示运营后台操作。
		if _, err := session.ExecCtx(ctx,
			`INSERT INTO t_merchant_status_log
				(target_type, target_id, merchant_id, field_name, before_value, after_value, trigger_type, operator_id, reason)
			 VALUES (2, ?, ?, 'status', ?, ?, 2, ?, ?)`,
			current.Id, current.MerchantId,
			strconv.Itoa(int(beforeStatus)), strconv.Itoa(int(in.TargetStatus)),
			in.OperatorId, truncateAuditValue(reason, 255),
		); err != nil {
			return err
		}

		eventID := l.svcCtx.IDGen.Next("EV")
		return outbox.InsertSessionTx(ctx, session, eventID, "trade.merchant.user_status_changed", current.UserName, map[string]any{
			"merchant_id":   current.MerchantId,
			"user_id":       current.Id,
			"user_name":     current.UserName,
			"before_status": beforeStatus,
			"after_status":  in.TargetStatus,
			"reason":        reason,
			"operator_id":   in.OperatorId,
			"client_ip":     strings.TrimSpace(in.ClientIp),
		})
	})
	if err != nil {
		if _, ok := status.FromError(err); ok {
			return nil, err
		}
		return nil, status.Errorf(codes.Internal, "update merchant user status failed: %v", err)
	}

	if evictErr := l.svcCtx.UserModel.EvictCache(l.ctx, current.Id, current.MerchantId, current.UserName); evictErr != nil {
		l.Errorf("evict merchant user cache failed: user_id=%d err=%v", current.Id, evictErr)
	}

	return &pb.UpdateMerchantUserStatusResp{
		BeforeStatus: beforeStatus,
		AfterStatus:  in.TargetStatus,
	}, nil
}
