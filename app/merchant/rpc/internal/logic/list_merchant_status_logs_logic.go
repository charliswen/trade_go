package logic

import (
	"context"
	"strings"
	"time"

	sq "github.com/Masterminds/squirrel"
	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/merchant/rpc/internal/svc"
	"trade_go/app/merchant/rpc/pb"
	"trade_go/pkg/dbx"
)

type merchantStatusLogRow struct {
	Id           int64     `db:"id"`
	TargetType   int64     `db:"target_type"`
	TargetId     int64     `db:"target_id"`
	MerchantId   int64     `db:"merchant_id"`
	MerchantNo   string    `db:"merchant_no"`
	MerchantName string    `db:"merchant_name"`
	FieldName    string    `db:"field_name"`
	BeforeValue  string    `db:"before_value"`
	AfterValue   string    `db:"after_value"`
	TriggerType  int64     `db:"trigger_type"`
	OperatorId   int64     `db:"operator_id"`
	Reason       string    `db:"reason"`
	CreatedAt    time.Time `db:"created_at"`
}

// ListMerchantStatusLogsLogic 分页查询商户与子账号状态变更审计日志（t_merchant_status_log）。
type ListMerchantStatusLogsLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewListMerchantStatusLogsLogic 创建商户状态变更日志查询逻辑处理器。
func NewListMerchantStatusLogsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListMerchantStatusLogsLogic {
	return &ListMerchantStatusLogsLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ListMerchantStatusLogs 支持按商户、目标类型、变更字段与时间区间分页查询状态变更历史。
func (l *ListMerchantStatusLogsLogic) ListMerchantStatusLogs(in *pb.ListMerchantStatusLogsReq) (*pb.ListMerchantStatusLogsResp, error) {
	_, size, offset := (dbx.PageReq{Page: in.Page, PageSize: in.PageSize}).Normalize()

	cond := sq.And{}
	if in.MerchantId > 0 {
		cond = append(cond, sq.Eq{"l.`merchant_id`": in.MerchantId})
	}
	if in.TargetType > 0 {
		cond = append(cond, sq.Eq{"l.`target_type`": in.TargetType})
	}
	if fn := strings.TrimSpace(in.FieldName); fn != "" {
		cond = append(cond, sq.Eq{"l.`field_name`": fn})
	}
	var err error
	cond, err = appendAuditTimeConds(cond, "l.`created_at`", in.StartTime, in.EndTime)
	if err != nil {
		return nil, err
	}

	countSQL, countArgs, err := dbx.Builder().
		Select("COUNT(*)").
		From("`t_merchant_status_log` l").
		Where(cond).
		ToSql()
	if err != nil {
		return nil, status.Errorf(codes.Internal, "build status log count sql: %v", err)
	}
	var total int64
	if err := l.svcCtx.DB.QueryRowCtx(l.ctx, &total, countSQL, countArgs...); err != nil {
		return nil, status.Errorf(codes.Internal, "count merchant status logs: %v", err)
	}
	if total == 0 {
		return &pb.ListMerchantStatusLogsResp{Total: 0}, nil
	}

	querySQL, queryArgs, err := dbx.Builder().
		Select(
			"l.`id`", "l.`target_type`", "l.`target_id`", "l.`merchant_id`",
			"COALESCE(m.`merchant_no`, '') AS `merchant_no`",
			"COALESCE(m.`merchant_name`, '') AS `merchant_name`",
			"l.`field_name`", "l.`before_value`", "l.`after_value`",
			"l.`trigger_type`", "l.`operator_id`", "l.`reason`", "l.`created_at`",
		).
		From("`t_merchant_status_log` l").
		LeftJoin("`t_merchant` m ON m.`id` = l.`merchant_id`").
		Where(cond).
		OrderBy("l.`id` DESC").
		Limit(uint64(size)).
		Offset(uint64(offset)).
		ToSql()
	if err != nil {
		return nil, status.Errorf(codes.Internal, "build status log query sql: %v", err)
	}
	var rows []merchantStatusLogRow
	if err := l.svcCtx.DB.QueryRowsCtx(l.ctx, &rows, querySQL, queryArgs...); err != nil {
		return nil, status.Errorf(codes.Internal, "query merchant status logs: %v", err)
	}

	items := make([]*pb.MerchantStatusLogInfo, 0, len(rows))
	for _, r := range rows {
		items = append(items, &pb.MerchantStatusLogInfo{
			Id:           uint64(r.Id),
			TargetType:   int32(r.TargetType),
			TargetId:     uint64(r.TargetId),
			MerchantId:   uint64(r.MerchantId),
			MerchantNo:   r.MerchantNo,
			MerchantName: r.MerchantName,
			FieldName:    r.FieldName,
			BeforeValue:  r.BeforeValue,
			AfterValue:   r.AfterValue,
			TriggerType:  int32(r.TriggerType),
			OperatorId:   uint64(r.OperatorId),
			Reason:       r.Reason,
			CreatedAt:    r.CreatedAt.UTC().Format(time.RFC3339),
		})
	}
	return &pb.ListMerchantStatusLogsResp{Total: total, Items: items}, nil
}
