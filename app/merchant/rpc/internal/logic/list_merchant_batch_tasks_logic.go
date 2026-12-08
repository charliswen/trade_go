package logic

import (
	"context"
	"strings"

	sq "github.com/Masterminds/squirrel"
	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/merchant/model"
	"trade_go/app/merchant/rpc/internal/svc"
	"trade_go/app/merchant/rpc/pb"
	"trade_go/pkg/dbx"
)

// ListMerchantBatchTasksLogic 分页查询商户批量修改任务列表（支持按业务类型、状态、批次号过滤）。
type ListMerchantBatchTasksLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewListMerchantBatchTasksLogic 创建商户批量修改任务列表查询处理器。
func NewListMerchantBatchTasksLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListMerchantBatchTasksLogic {
	return &ListMerchantBatchTasksLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ListMerchantBatchTasks 查询 t_merchant_batch_task 分页结果。
func (l *ListMerchantBatchTasksLogic) ListMerchantBatchTasks(in *pb.ListMerchantBatchTasksReq) (*pb.ListMerchantBatchTasksResp, error) {
	_, size, offset := (dbx.PageReq{Page: in.Page, PageSize: in.PageSize}).Normalize()

	cond := sq.And{}
	if in.BizType > 0 {
		cond = append(cond, sq.Eq{"`biz_type`": in.BizType})
	}
	if in.Status > 0 {
		cond = append(cond, sq.Eq{"`status`": in.Status})
	}
	if batchNo := strings.TrimSpace(in.BatchNo); batchNo != "" {
		cond = append(cond, sq.Like{"`batch_no`": dbx.EscapeLike(batchNo) + "%"})
	}

	countSQL, countArgs, err := dbx.Builder().
		Select("COUNT(*)").
		From("`t_merchant_batch_task`").
		Where(cond).
		ToSql()
	if err != nil {
		return nil, status.Errorf(codes.Internal, "build batch task count sql: %v", err)
	}
	var total int64
	if err := l.svcCtx.DB.QueryRowCtx(l.ctx, &total, countSQL, countArgs...); err != nil {
		return nil, status.Errorf(codes.Internal, "count merchant batch tasks: %v", err)
	}
	if total == 0 {
		return &pb.ListMerchantBatchTasksResp{Total: 0}, nil
	}

	querySQL, queryArgs, err := dbx.Builder().
		Select(
			"`id`", "`batch_no`", "`biz_type`", "`change_fields`", "`method_op_type`", "`new_config_payload`",
			"`total_count`", "`success_count`", "`failed_count`", "`skipped_count`", "`status`", "`reason`",
			"`operator_id`", "`reviewer_id`", "`reviewed_at`", "`finished_at`", "`created_at`", "`updated_at`",
		).
		From("`t_merchant_batch_task`").
		Where(cond).
		OrderBy("`id` DESC").
		Limit(uint64(size)).
		Offset(uint64(offset)).
		ToSql()
	if err != nil {
		return nil, status.Errorf(codes.Internal, "build batch task list sql: %v", err)
	}

	var rows []model.TMerchantBatchTask
	if err := l.svcCtx.DB.QueryRowsCtx(l.ctx, &rows, querySQL, queryArgs...); err != nil {
		return nil, status.Errorf(codes.Internal, "query merchant batch tasks: %v", err)
	}
	items := make([]*pb.MerchantBatchTaskInfo, 0, len(rows))
	for i := range rows {
		items = append(items, batchTaskModelToPB(&rows[i]))
	}
	return &pb.ListMerchantBatchTasksResp{
		Total: total,
		Items: items,
	}, nil
}
