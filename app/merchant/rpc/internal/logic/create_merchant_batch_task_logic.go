package logic

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/merchant/model"
	"trade_go/app/merchant/rpc/internal/svc"
	"trade_go/app/merchant/rpc/pb"
)

const maxBatchMerchantCount = 500

// CreateMerchantBatchTaskLogic 创建代收或代付批量修改任务（严格业务域隔离、幂等防重与商户预筛）。
type CreateMerchantBatchTaskLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewCreateMerchantBatchTaskLogic 创建商户批量修改任务处理器。
func NewCreateMerchantBatchTaskLogic(ctx context.Context, svcCtx *svc.ServiceContext) *CreateMerchantBatchTaskLogic {
	return &CreateMerchantBatchTaskLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// CreateMerchantBatchTask 校验业务域隔离规则与配置 JSON，预筛各商户开通状态并原子落库待审批批次。
func (l *CreateMerchantBatchTaskLogic) CreateMerchantBatchTask(in *pb.CreateMerchantBatchTaskReq) (*pb.CreateMerchantBatchTaskResp, error) {
	if in.BizType != 1 && in.BizType != 2 {
		return nil, status.Error(codes.InvalidArgument, "biz_type must be 1 (payin) or 2 (payout)")
	}
	if in.OperatorId == 0 {
		return nil, status.Error(codes.InvalidArgument, "operator_id is required")
	}
	reason := strings.TrimSpace(in.Reason)
	if reason == "" {
		return nil, status.Error(codes.InvalidArgument, "reason is required")
	}

	normalizedFields, hasPaymentMethod, err := normalizeAndValidateBatchFields(in.BizType, in.ChangeFields)
	if err != nil {
		return nil, err
	}
	if in.MethodOpType < 0 || in.MethodOpType > 3 {
		return nil, status.Error(codes.InvalidArgument, "method_op_type must be between 0 and 3")
	}
	if hasPaymentMethod && in.MethodOpType == 0 {
		return nil, status.Error(codes.InvalidArgument, "method_op_type must be 1, 2 or 3 when payment_method is selected")
	}

	payload := strings.TrimSpace(in.NewConfigPayload)
	if !isValidJSONObject(payload) {
		return nil, status.Error(codes.InvalidArgument, "new_config_payload must be valid JSON object")
	}

	uniqueIDs := dedupBatchMerchantIDs(in.MerchantIds)
	if len(uniqueIDs) == 0 {
		return nil, status.Error(codes.InvalidArgument, "merchant_ids is required")
	}
	if len(uniqueIDs) > maxBatchMerchantCount {
		return nil, status.Errorf(codes.InvalidArgument, "at most %d merchants per batch task", maxBatchMerchantCount)
	}

	batchNo := strings.TrimSpace(in.BatchNo)
	if batchNo != "" {
		existing, findErr := l.svcCtx.BatchTaskModel.FindOneByBatchNo(l.ctx, batchNo)
		if findErr == nil && existing != nil {
			items, listErr := listBatchTaskItems(l.ctx, l.svcCtx, existing.BatchNo)
			if listErr != nil {
				return nil, status.Errorf(codes.Internal, "query existing batch task items: %v", listErr)
			}
			return &pb.CreateMerchantBatchTaskResp{
				Task:  batchTaskModelToPB(existing),
				Items: items,
			}, nil
		}
		if findErr != nil && !errors.Is(findErr, model.ErrNotFound) {
			return nil, status.Errorf(codes.Internal, "check batch_no idempotency: %v", findErr)
		}
	} else {
		batchNo = l.svcCtx.IDGen.Next("BT")
	}

	type pendingItem struct {
		merchantID   int64
		merchantNo   string
		merchantName string
		status       int64
		failReason   string
	}

	itemsToInsert := make([]pendingItem, 0, len(uniqueIDs))
	var skippedCount int64
	for _, mid := range uniqueIDs {
		item := pendingItem{
			merchantID: int64(mid),
			status:     1,
		}
		m, mErr := l.svcCtx.MerchantModel.FindOne(l.ctx, int64(mid))
		if mErr != nil {
			if errors.Is(mErr, model.ErrNotFound) {
				item.status = 4
				item.failReason = "merchant not found"
				skippedCount++
				itemsToInsert = append(itemsToInsert, item)
				continue
			}
			return nil, status.Errorf(codes.Internal, "query merchant %d: %v", mid, mErr)
		}
		item.merchantNo = m.MerchantNo
		item.merchantName = m.MerchantName
		if in.BizType == 1 && m.PayinEnabled == 0 {
			item.status = 4
			item.failReason = "merchant payin is disabled"
			skippedCount++
		} else if in.BizType == 2 && m.PayoutEnabled == 0 {
			item.status = 4
			item.failReason = "merchant payout is disabled"
			skippedCount++
		}
		itemsToInsert = append(itemsToInsert, item)
	}

	var taskID int64
	err = l.svcCtx.DB.TransactCtx(l.ctx, func(ctx context.Context, session sqlx.Session) error {
		res, execErr := session.ExecCtx(ctx,
			`INSERT INTO t_merchant_batch_task
				(batch_no, biz_type, change_fields, method_op_type, new_config_payload,
				 total_count, success_count, failed_count, skipped_count, status, reason, operator_id, reviewer_id)
			 VALUES (?, ?, ?, ?, ?, ?, 0, 0, ?, 1, ?, ?, 0)`,
			batchNo, in.BizType, strings.Join(normalizedFields, ","), in.MethodOpType, payload,
			len(itemsToInsert), skippedCount, truncateRunes(reason, 500), in.OperatorId,
		)
		if execErr != nil {
			return execErr
		}
		if id, idErr := res.LastInsertId(); idErr == nil {
			taskID = id
		}

		for _, item := range itemsToInsert {
			var failReason = truncateRunes(item.failReason, 500)
			var execAt any
			if item.status == 4 {
				// 跳过项在创建阶段记录原因，before_config/after_config 保持 SQL NULL
				execAt = nil
			}
			if _, itemErr := session.ExecCtx(ctx,
				`INSERT INTO t_merchant_batch_task_item
					(batch_no, merchant_id, merchant_no, merchant_name, before_config, after_config, status, fail_reason, executed_at)
				 VALUES (?, ?, ?, ?, NULL, NULL, ?, ?, ?)`,
				batchNo, item.merchantID, item.merchantNo, item.merchantName, item.status, failReason, execAt,
			); itemErr != nil {
				return itemErr
			}
		}
		return nil
	})
	if err != nil {
		// 并发相同 batch_no 幂等回查兜底
		if existing, findErr := l.svcCtx.BatchTaskModel.FindOneByBatchNo(l.ctx, batchNo); findErr == nil && existing != nil {
			items, listErr := listBatchTaskItems(l.ctx, l.svcCtx, existing.BatchNo)
			if listErr == nil {
				return &pb.CreateMerchantBatchTaskResp{
					Task:  batchTaskModelToPB(existing),
					Items: items,
				}, nil
			}
		}
		return nil, status.Errorf(codes.Internal, "create merchant batch task tx: %v", err)
	}

	_ = l.svcCtx.BatchTaskModel.EvictCache(l.ctx, taskID, batchNo)
	taskRow, findErr := l.svcCtx.BatchTaskModel.FindOneByBatchNo(l.ctx, batchNo)
	if findErr != nil {
		return nil, status.Errorf(codes.Internal, "reload created batch task: %v", findErr)
	}
	items, listErr := listBatchTaskItems(l.ctx, l.svcCtx, batchNo)
	if listErr != nil {
		return nil, status.Errorf(codes.Internal, "reload created batch items: %v", listErr)
	}
	return &pb.CreateMerchantBatchTaskResp{
		Task:  batchTaskModelToPB(taskRow),
		Items: items,
	}, nil
}

func normalizeAndValidateBatchFields(bizType int32, raw string) ([]string, bool, error) {
	parts := strings.Split(raw, ",")
	seen := make(map[string]struct{}, len(parts))
	fields := make([]string, 0, len(parts))
	hasPaymentMethod := false
	for _, p := range parts {
		f := strings.TrimSpace(strings.ToLower(p))
		if f == "" {
			continue
		}
		switch f {
		case "payment_method", "fee_rule":
		case "settle_policy":
			if bizType != 1 {
				return nil, false, status.Error(codes.InvalidArgument, "settle_policy is only supported for payin batch tasks")
			}
		case "payout_policy":
			if bizType != 2 {
				return nil, false, status.Error(codes.InvalidArgument, "payout_policy is only supported for payout batch tasks")
			}
		default:
			return nil, false, status.Error(codes.InvalidArgument, fmt.Sprintf("unsupported batch change field: %s", f))
		}
		if _, dup := seen[f]; dup {
			continue
		}
		seen[f] = struct{}{}
		fields = append(fields, f)
		if f == "payment_method" {
			hasPaymentMethod = true
		}
	}
	if len(fields) == 0 {
		return nil, false, status.Error(codes.InvalidArgument, "change_fields is required")
	}
	return fields, hasPaymentMethod, nil
}

func dedupBatchMerchantIDs(ids []uint64) []uint64 {
	seen := make(map[uint64]struct{}, len(ids))
	out := make([]uint64, 0, len(ids))
	for _, id := range ids {
		if id == 0 {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out
}

func truncateRunes(s string, max int) string {
	if max <= 0 {
		return ""
	}
	runes := []rune(strings.TrimSpace(s))
	if len(runes) <= max {
		return string(runes)
	}
	return string(runes[:max])
}

func nullableJSON(raw string) sql.NullString {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || !isValidJSONString(trimmed) {
		return sql.NullString{Valid: false}
	}
	return sql.NullString{String: trimmed, Valid: true}
}
