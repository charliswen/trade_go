package logic

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/merchant/model"
	"trade_go/app/merchant/rpc/internal/svc"
	"trade_go/app/merchant/rpc/pb"
	"trade_go/pkg/outbox"
)

// ReviewMerchantKYBLogic 负责商户 KYB 合规资质审核（通过/驳回/待复审）及审计 Outbox 落库。
type ReviewMerchantKYBLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewReviewMerchantKYBLogic 创建商户 KYB 审核处理器。
func NewReviewMerchantKYBLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ReviewMerchantKYBLogic {
	return &ReviewMerchantKYBLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ReviewMerchantKYB 在事务内原子更新 KYB 状态、记录状态审计日志并写入 Outbox 事件。
func (l *ReviewMerchantKYBLogic) ReviewMerchantKYB(in *pb.ReviewMerchantKYBReq) (*pb.ReviewMerchantKYBResp, error) {
	if in.MerchantId == 0 {
		return nil, status.Error(codes.InvalidArgument, "merchant_id is required")
	}
	if in.TargetStatus != 2 && in.TargetStatus != 3 && in.TargetStatus != 4 {
		return nil, status.Error(codes.InvalidArgument, "target_status must be 2 (approved), 3 (rejected) or 4 (re-review)")
	}
	rejectReason := strings.TrimSpace(in.RejectReason)
	if in.TargetStatus == 3 && rejectReason == "" {
		return nil, status.Error(codes.InvalidArgument, "reject_reason is required when rejecting KYB")
	}
	if in.TargetStatus == 2 {
		rejectReason = ""
	}

	merchant, err := l.svcCtx.MerchantModel.FindOne(l.ctx, int64(in.MerchantId))
	if err != nil {
		if errors.Is(err, model.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "merchant not found")
		}
		return nil, status.Errorf(codes.Internal, "query merchant: %v", err)
	}
	kyb, err := l.svcCtx.KybModel.FindOneByMerchantId(l.ctx, merchant.Id)
	if err != nil {
		if errors.Is(err, model.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "merchant kyb profile not found")
		}
		return nil, status.Errorf(codes.Internal, "query merchant kyb: %v", err)
	}

	beforeStatus := kyb.KybStatus
	now := time.Now().UTC()
	err = l.svcCtx.DB.TransactCtx(l.ctx, func(ctx context.Context, session sqlx.Session) error {
		if _, err := session.ExecCtx(ctx,
			"UPDATE `t_merchant_kyb` SET `kyb_status` = ?, `reject_reason` = ?, `reviewed_by` = ?, `reviewed_at` = ? WHERE `id` = ?",
			in.TargetStatus, rejectReason, in.OperatorId, now, kyb.Id,
		); err != nil {
			return err
		}

		if _, err := session.ExecCtx(ctx,
			`INSERT INTO t_merchant_status_log
				(target_type, target_id, merchant_id, field_name, before_value, after_value, trigger_type, operator_id, reason)
			 VALUES (1, ?, ?, 'kyb_status', ?, ?, 2, ?, ?)`,
			merchant.Id, merchant.Id, strconv.FormatInt(beforeStatus, 10), strconv.Itoa(int(in.TargetStatus)),
			in.OperatorId, rejectReason,
		); err != nil {
			return err
		}

		eventID := l.svcCtx.IDGen.Next("EV")
		return outbox.InsertSessionTx(ctx, session, eventID, "trade.merchant.kyb_reviewed", merchant.MerchantNo, map[string]any{
			"merchant_id":   merchant.Id,
			"merchant_no":   merchant.MerchantNo,
			"before_status": beforeStatus,
			"after_status":  in.TargetStatus,
			"reject_reason": rejectReason,
			"operator_id":   in.OperatorId,
		})
	})
	if err != nil {
		return nil, status.Errorf(codes.Internal, "review merchant kyb tx: %v", err)
	}

	if evictErr := l.svcCtx.KybModel.EvictCache(l.ctx, kyb.Id, merchant.Id); evictErr != nil {
		l.Errorf("evict kyb cache failed: kyb_id=%d err=%v", kyb.Id, evictErr)
	}

	kyb.KybStatus = int64(in.TargetStatus)
	kyb.RejectReason = rejectReason
	kyb.ReviewedBy = int64(in.OperatorId)
	kyb.ReviewedAt = sql.NullTime{Time: now, Valid: true}
	return &pb.ReviewMerchantKYBResp{Kyb: kybModelToPB(kyb, merchant.MerchantNo, merchant.MerchantName)}, nil
}
