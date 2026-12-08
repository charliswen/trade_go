package logic

import (
	"context"
	"errors"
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

// FinalizeMerchantBatchTaskLogic 完成批量修改任务的双人复核驳回或审批执行结果结单，并原子写入 Outbox 事件。
type FinalizeMerchantBatchTaskLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewFinalizeMerchantBatchTaskLogic 创建批量修改任务结单处理器。
func NewFinalizeMerchantBatchTaskLogic(ctx context.Context, svcCtx *svc.ServiceContext) *FinalizeMerchantBatchTaskLogic {
	return &FinalizeMerchantBatchTaskLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// FinalizeMerchantBatchTask 校验待审批状态与 Maker-Checker 双人复核规则，落库明细快照、汇总统计与 Outbox 事件。
func (l *FinalizeMerchantBatchTaskLogic) FinalizeMerchantBatchTask(in *pb.FinalizeMerchantBatchTaskReq) (*pb.FinalizeMerchantBatchTaskResp, error) {
	batchNo := strings.TrimSpace(in.BatchNo)
	if batchNo == "" {
		return nil, status.Error(codes.InvalidArgument, "batch_no is required")
	}
	if in.Action != 1 && in.Action != 2 {
		return nil, status.Error(codes.InvalidArgument, "action must be 1 (approve) or 2 (reject)")
	}
	if in.ReviewerId == 0 {
		return nil, status.Error(codes.InvalidArgument, "reviewer_id is required")
	}
	rejectReason := strings.TrimSpace(in.RejectReason)
	if in.Action == 2 && rejectReason == "" {
		return nil, status.Error(codes.InvalidArgument, "reject_reason is required when rejecting batch task")
	}

	taskRow, err := l.svcCtx.BatchTaskModel.FindOneByBatchNo(l.ctx, batchNo)
	if err != nil {
		if errors.Is(err, model.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "merchant batch task not found")
		}
		return nil, status.Errorf(codes.Internal, "query merchant batch task: %v", err)
	}
	if taskRow.Status != 1 {
		return nil, status.Error(codes.FailedPrecondition, "batch task is not pending approval")
	}
	if int64(in.ReviewerId) == taskRow.OperatorId {
		return nil, status.Error(codes.PermissionDenied, "maker-checker violation: reviewer cannot be the same as operator")
	}

	now := time.Now().UTC()
	if in.Action == 2 {
		newReason := taskRow.Reason
		if newReason != "" {
			newReason = truncateRunes(newReason+" | 驳回: "+rejectReason, 500)
		} else {
			newReason = truncateRunes("驳回: "+rejectReason, 500)
		}
		err = l.svcCtx.DB.TransactCtx(l.ctx, func(ctx context.Context, session sqlx.Session) error {
			res, execErr := session.ExecCtx(ctx,
				"UPDATE `t_merchant_batch_task` SET `status` = 6, `reviewer_id` = ?, `reviewed_at` = ?, `finished_at` = ?, `reason` = ? WHERE `id` = ? AND `status` = 1",
				in.ReviewerId, now, now, newReason, taskRow.Id,
			)
			if execErr != nil {
				return execErr
			}
			affected, affErr := res.RowsAffected()
			if affErr == nil && affected == 0 {
				return status.Error(codes.FailedPrecondition, "batch task is not pending approval")
			}
			eventID := l.svcCtx.IDGen.Next("EV")
			return outbox.InsertSessionTx(ctx, session, eventID, "trade.merchant.batch_task_reviewed", taskRow.BatchNo, map[string]any{
				"batch_no":      taskRow.BatchNo,
				"biz_type":      taskRow.BizType,
				"action":        "reject",
				"reject_reason": rejectReason,
				"operator_id":   taskRow.OperatorId,
				"reviewer_id":   in.ReviewerId,
			})
		})
		if err != nil {
			if _, ok := status.FromError(err); ok {
				return nil, err
			}
			return nil, status.Errorf(codes.Internal, "reject merchant batch task tx: %v", err)
		}
	} else {
		resultByMerchant := make(map[uint64]*pb.BatchTaskItemResult, len(in.ItemResults))
		for _, itemRes := range in.ItemResults {
			if itemRes != nil && itemRes.MerchantId > 0 {
				resultByMerchant[itemRes.MerchantId] = itemRes
			}
		}

		err = l.svcCtx.DB.TransactCtx(l.ctx, func(ctx context.Context, session sqlx.Session) error {
			var itemRows []model.TMerchantBatchTaskItem
			if qErr := session.QueryRowsCtx(ctx, &itemRows,
				"SELECT `id`, `batch_no`, `merchant_id`, `merchant_no`, `merchant_name`, `before_config`, `after_config`, `status`, `fail_reason`, `executed_at`, `created_at` FROM `t_merchant_batch_task_item` WHERE `batch_no` = ? ORDER BY `id` ASC",
				taskRow.BatchNo,
			); qErr != nil {
				return qErr
			}

			var successCount, failedCount, skippedCount int64
			for _, item := range itemRows {
				if item.Status != 1 {
					switch item.Status {
					case 2:
						successCount++
					case 3:
						failedCount++
					case 4:
						skippedCount++
					}
					continue
				}

				resItem := resultByMerchant[uint64(item.MerchantId)]
				nextStatus := int64(3)
				var beforeVal, afterVal any
				failReason := "missing execution result"
				if resItem != nil {
					switch resItem.Status {
					case 2, 3, 4:
						nextStatus = int64(resItem.Status)
					default:
						nextStatus = 3
					}
					if ns := nullableJSON(resItem.BeforeConfig); ns.Valid {
						beforeVal = ns.String
					}
					if ns := nullableJSON(resItem.AfterConfig); ns.Valid {
						afterVal = ns.String
					}
					failReason = truncateRunes(resItem.FailReason, 500)
					if nextStatus == 2 {
						failReason = ""
					}
				}

				if _, execErr := session.ExecCtx(ctx,
					"UPDATE `t_merchant_batch_task_item` SET `status` = ?, `before_config` = ?, `after_config` = ?, `fail_reason` = ?, `executed_at` = ? WHERE `id` = ?",
					nextStatus, beforeVal, afterVal, failReason, now, item.Id,
				); execErr != nil {
					return execErr
				}

				switch nextStatus {
				case 2:
					successCount++
				case 3:
					failedCount++
				case 4:
					skippedCount++
				}
			}

			finalStatus := int64(3) // 全部成功（无失败项即视为成功，哪怕有预筛跳过项）
			if failedCount > 0 {
				if successCount > 0 {
					finalStatus = 4 // 部分成功
				} else {
					finalStatus = 5 // 全部失败
				}
			}

			res, execErr := session.ExecCtx(ctx,
				"UPDATE `t_merchant_batch_task` SET `success_count` = ?, `failed_count` = ?, `skipped_count` = ?, `status` = ?, `reviewer_id` = ?, `reviewed_at` = ?, `finished_at` = ? WHERE `id` = ? AND `status` = 1",
				successCount, failedCount, skippedCount, finalStatus, in.ReviewerId, now, now, taskRow.Id,
			)
			if execErr != nil {
				return execErr
			}
			affected, affErr := res.RowsAffected()
			if affErr == nil && affected == 0 {
				return status.Error(codes.FailedPrecondition, "batch task is not pending approval")
			}

			eventID := l.svcCtx.IDGen.Next("EV")
			return outbox.InsertSessionTx(ctx, session, eventID, "trade.merchant.batch_task_executed", taskRow.BatchNo, map[string]any{
				"batch_no":      taskRow.BatchNo,
				"biz_type":      taskRow.BizType,
				"final_status":  finalStatus,
				"total_count":   taskRow.TotalCount,
				"success_count": successCount,
				"failed_count":  failedCount,
				"skipped_count": skippedCount,
				"operator_id":   taskRow.OperatorId,
				"reviewer_id":   in.ReviewerId,
			})
		})
		if err != nil {
			if _, ok := status.FromError(err); ok {
				return nil, err
			}
			return nil, status.Errorf(codes.Internal, "execute finalize merchant batch task tx: %v", err)
		}
	}

	_ = l.svcCtx.BatchTaskModel.EvictCache(l.ctx, taskRow.Id, taskRow.BatchNo)
	freshTask, findErr := l.svcCtx.BatchTaskModel.FindOneByBatchNo(l.ctx, taskRow.BatchNo)
	if findErr != nil {
		return nil, status.Errorf(codes.Internal, "reload finalized batch task: %v", findErr)
	}
	items, listErr := listBatchTaskItems(l.ctx, l.svcCtx, taskRow.BatchNo)
	if listErr != nil {
		return nil, status.Errorf(codes.Internal, "reload finalized batch items: %v", listErr)
	}
	return &pb.FinalizeMerchantBatchTaskResp{
		Task:  batchTaskModelToPB(freshTask),
		Items: items,
	}, nil
}
