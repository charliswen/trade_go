package logic

import (
	"context"
	"database/sql"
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

type merchantOperateLogRow struct {
	Id             int64          `db:"id"`
	PermissionCode string         `db:"permission_code"`
	MerchantId     int64          `db:"merchant_id"`
	MerchantNo     string         `db:"merchant_no"`
	MerchantName   string         `db:"merchant_name"`
	Operator       int64          `db:"operator"`
	OperatorName   string         `db:"operator_name"`
	Method         string         `db:"method"`
	Route          string         `db:"route"`
	Consume        int64          `db:"consume"`
	Code           string         `db:"code"`
	Message        sql.NullString `db:"message"`
	Ip             string         `db:"ip"`
	Headers        sql.NullString `db:"headers"`
	Arguments      sql.NullString `db:"arguments"`
	Response       sql.NullString `db:"response"`
	CreatedAt      time.Time      `db:"created_at"`
}

// ListMerchantOperateLogsLogic 分页查询商户门户操作审计日志（t_log_merchant_operate）。
type ListMerchantOperateLogsLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewListMerchantOperateLogsLogic 创建商户操作日志查询逻辑处理器。
func NewListMerchantOperateLogsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListMerchantOperateLogsLogic {
	return &ListMerchantOperateLogsLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ListMerchantOperateLogs 支持按商户、操作人、权限码、IP、结果码与时间区间分页查询操作日志。
func (l *ListMerchantOperateLogsLogic) ListMerchantOperateLogs(in *pb.ListMerchantOperateLogsReq) (*pb.ListMerchantOperateLogsResp, error) {
	_, size, offset := (dbx.PageReq{Page: in.Page, PageSize: in.PageSize}).Normalize()

	cond := sq.And{}
	if in.MerchantId > 0 {
		cond = append(cond, sq.Eq{"l.`merchant_id`": in.MerchantId})
	}
	if in.Operator > 0 {
		cond = append(cond, sq.Eq{"l.`operator`": in.Operator})
	}
	if pc := strings.TrimSpace(in.PermissionCode); pc != "" {
		cond = append(cond, sq.Like{"l.`permission_code`": "%" + dbx.EscapeLike(pc) + "%"})
	}
	if ip := strings.TrimSpace(in.Ip); ip != "" {
		cond = append(cond, sq.Eq{"l.`ip`": ip})
	}
	if code := strings.TrimSpace(in.Code); code != "" {
		cond = append(cond, sq.Eq{"l.`code`": code})
	}
	var err error
	cond, err = appendAuditTimeConds(cond, "l.`created_at`", in.StartTime, in.EndTime)
	if err != nil {
		return nil, err
	}

	countSQL, countArgs, err := dbx.Builder().
		Select("COUNT(*)").
		From("`t_log_merchant_operate` l").
		Where(cond).
		ToSql()
	if err != nil {
		return nil, status.Errorf(codes.Internal, "build operate log count sql: %v", err)
	}
	var total int64
	if err := l.svcCtx.DB.QueryRowCtx(l.ctx, &total, countSQL, countArgs...); err != nil {
		return nil, status.Errorf(codes.Internal, "count merchant operate logs: %v", err)
	}
	if total == 0 {
		return &pb.ListMerchantOperateLogsResp{Total: 0}, nil
	}

	querySQL, queryArgs, err := dbx.Builder().
		Select(
			"l.`id`", "l.`permission_code`", "l.`merchant_id`",
			"COALESCE(m.`merchant_no`, '') AS `merchant_no`",
			"COALESCE(m.`merchant_name`, '') AS `merchant_name`",
			"l.`operator`",
			"COALESCE(u.`user_name`, '') AS `operator_name`",
			"l.`method`", "l.`route`", "l.`consume`", "l.`code`", "l.`message`",
			"l.`ip`", "l.`headers`", "l.`arguments`", "l.`response`", "l.`created_at`",
		).
		From("`t_log_merchant_operate` l").
		LeftJoin("`t_merchant` m ON m.`id` = l.`merchant_id`").
		LeftJoin("`t_merchant_user` u ON u.`id` = l.`operator`").
		Where(cond).
		OrderBy("l.`id` DESC").
		Limit(uint64(size)).
		Offset(uint64(offset)).
		ToSql()
	if err != nil {
		return nil, status.Errorf(codes.Internal, "build operate log query sql: %v", err)
	}
	var rows []merchantOperateLogRow
	if err := l.svcCtx.DB.QueryRowsCtx(l.ctx, &rows, querySQL, queryArgs...); err != nil {
		return nil, status.Errorf(codes.Internal, "query merchant operate logs: %v", err)
	}

	items := make([]*pb.MerchantOperateLogInfo, 0, len(rows))
	for _, r := range rows {
		items = append(items, &pb.MerchantOperateLogInfo{
			Id:             uint64(r.Id),
			PermissionCode: r.PermissionCode,
			MerchantId:     uint64(r.MerchantId),
			MerchantNo:     r.MerchantNo,
			MerchantName:   r.MerchantName,
			Operator:       uint64(r.Operator),
			OperatorName:   r.OperatorName,
			Method:         r.Method,
			Route:          r.Route,
			Consume:        uint64(r.Consume),
			Code:           r.Code,
			Message:        r.Message.String,
			Ip:             r.Ip,
			Headers:        r.Headers.String,
			Arguments:      r.Arguments.String,
			Response:       r.Response.String,
			CreatedAt:      r.CreatedAt.UTC().Format(time.RFC3339),
		})
	}
	return &pb.ListMerchantOperateLogsResp{Total: total, Items: items}, nil
}
