package logic

import (
	"context"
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

// UpdateMerchantStatusLogic 负责以乐观锁（CAS）方式变更商户状态，并同步记录状态变更流水与 Outbox 审计事件。
type UpdateMerchantStatusLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewUpdateMerchantStatusLogic 创建商户状态变更逻辑处理器。
func NewUpdateMerchantStatusLogic(ctx context.Context, svcCtx *svc.ServiceContext) *UpdateMerchantStatusLogic {
	return &UpdateMerchantStatusLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// UpdateMerchantStatus 在单个数据库事务内原子完成：CAS 更新主表状态、写入 t_merchant_status_log 审计流水、
// 写入 t_outbox_event 通知下游服务（网关/风控/审计）。
func (l *UpdateMerchantStatusLogic) UpdateMerchantStatus(in *pb.UpdateMerchantStatusReq) (*pb.UpdateMerchantStatusResp, error) {
	if in.MerchantId == 0 || in.TargetStatus < 1 || in.TargetStatus > 6 {
		return nil, status.Error(codes.InvalidArgument, "invalid merchant_id or target_status")
	}

	current, err := l.svcCtx.MerchantModel.FindOne(l.ctx, int64(in.MerchantId))
	if err != nil {
		if errors.Is(err, model.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "merchant not found")
		}
		return nil, status.Errorf(codes.Internal, "query merchant failed: %v", err)
	}
	beforeStatus := int32(current.Status)

	err = l.svcCtx.DB.TransactCtx(l.ctx, func(ctx context.Context, session sqlx.Session) error {
		// 使用 WHERE id = ? AND status = ? 乐观锁，防止并发覆盖状态
		res, err := session.ExecCtx(ctx,
			"UPDATE t_merchant SET status = ? WHERE id = ? AND status = ?",
			in.TargetStatus, current.Id, beforeStatus)
		if err != nil {
			return err
		}
		if err := dbx.RequireRowsAffected(res, 1, status.Error(codes.Aborted, "concurrent merchant status update")); err != nil {
			return err
		}

		// 记录高敏状态变更流水（target_type=1 表示商户主体，trigger_type=2 表示后台人工触发）
		_, err = session.ExecCtx(ctx,
			`INSERT INTO t_merchant_status_log
				(target_type, target_id, merchant_id, field_name, before_value, after_value, trigger_type, operator_id, reason)
			 VALUES (1, ?, ?, 'status', ?, ?, 2, ?, ?)`,
			current.Id, current.Id, strconv.Itoa(int(beforeStatus)), strconv.Itoa(int(in.TargetStatus)),
			in.OperatorId, strings.TrimSpace(in.Reason),
		)
		if err != nil {
			return err
		}

		// 写入事务性 Outbox，确保审计与下游缓存刷新事件零丢失
		eventID := l.svcCtx.IDGen.Next("EV")
		return outbox.InsertSessionTx(ctx, session, eventID, "trade.merchant.status_changed", current.MerchantNo, map[string]any{
			"merchant_id":   current.Id,
			"merchant_no":   current.MerchantNo,
			"before_status": beforeStatus,
			"after_status":  in.TargetStatus,
			"reason":        strings.TrimSpace(in.Reason),
			"operator_id":   in.OperatorId,
			"client_ip":     strings.TrimSpace(in.ClientIp),
		})
	})
	if err != nil {
		return nil, err
	}

	// 事务提交后主动失效商户行缓存，确保冻结/禁用状态在 VerifyMerchantAccess 与 GetMerchant 中立即生效
	if evictErr := l.svcCtx.MerchantModel.EvictCache(l.ctx, current.Id, current.MerchantNo); evictErr != nil {
		l.Errorf("evict merchant cache after status update failed: merchant_id=%d err=%v", current.Id, evictErr)
	}

	return &pb.UpdateMerchantStatusResp{
		BeforeStatus: beforeStatus,
		AfterStatus:  in.TargetStatus,
	}, nil
}
