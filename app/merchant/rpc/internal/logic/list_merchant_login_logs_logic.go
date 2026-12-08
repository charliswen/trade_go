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

type merchantLoginLogRow struct {
	Id             int64          `db:"id"`
	MerchantId     int64          `db:"merchant_id"`
	MerchantNo     string         `db:"merchant_no"`
	MerchantName   string         `db:"merchant_name"`
	MerchantUserId int64          `db:"merchant_user_id"`
	UserName       string         `db:"user_name"`
	AuthType       string         `db:"auth_type"`
	Domain         string         `db:"domain"`
	Ip             string         `db:"ip"`
	Location       string         `db:"location"`
	Headers        sql.NullString `db:"headers"`
	Code           string         `db:"code"`
	Response       sql.NullString `db:"response"`
	CreatedAt      time.Time      `db:"created_at"`
}

// ListMerchantLoginLogsLogic 分页查询商户门户登录审计日志（t_log_merchant_login）。
type ListMerchantLoginLogsLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewListMerchantLoginLogsLogic 创建商户登录日志查询逻辑处理器。
func NewListMerchantLoginLogsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListMerchantLoginLogsLogic {
	return &ListMerchantLoginLogsLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ListMerchantLoginLogs 支持按商户、用户名、IP、结果码与时间区间分页查询登录记录。
func (l *ListMerchantLoginLogsLogic) ListMerchantLoginLogs(in *pb.ListMerchantLoginLogsReq) (*pb.ListMerchantLoginLogsResp, error) {
	_, size, offset := (dbx.PageReq{Page: in.Page, PageSize: in.PageSize}).Normalize()

	cond := sq.And{}
	if in.MerchantId > 0 {
		cond = append(cond, sq.Eq{"l.`merchant_id`": in.MerchantId})
	}
	if un := strings.TrimSpace(in.UserName); un != "" {
		cond = append(cond, sq.Like{"l.`user_name`": "%" + dbx.EscapeLike(un) + "%"})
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
		From("`t_log_merchant_login` l").
		Where(cond).
		ToSql()
	if err != nil {
		return nil, status.Errorf(codes.Internal, "build login log count sql: %v", err)
	}
	var total int64
	if err := l.svcCtx.DB.QueryRowCtx(l.ctx, &total, countSQL, countArgs...); err != nil {
		return nil, status.Errorf(codes.Internal, "count merchant login logs: %v", err)
	}
	if total == 0 {
		return &pb.ListMerchantLoginLogsResp{Total: 0}, nil
	}

	querySQL, queryArgs, err := dbx.Builder().
		Select(
			"l.`id`", "l.`merchant_id`",
			"COALESCE(m.`merchant_no`, '') AS `merchant_no`",
			"COALESCE(m.`merchant_name`, '') AS `merchant_name`",
			"l.`merchant_user_id`", "l.`user_name`", "l.`auth_type`",
			"l.`domain`", "l.`ip`", "l.`location`", "l.`headers`", "l.`code`", "l.`response`", "l.`created_at`",
		).
		From("`t_log_merchant_login` l").
		LeftJoin("`t_merchant` m ON m.`id` = l.`merchant_id`").
		Where(cond).
		OrderBy("l.`id` DESC").
		Limit(uint64(size)).
		Offset(uint64(offset)).
		ToSql()
	if err != nil {
		return nil, status.Errorf(codes.Internal, "build login log query sql: %v", err)
	}
	var rows []merchantLoginLogRow
	if err := l.svcCtx.DB.QueryRowsCtx(l.ctx, &rows, querySQL, queryArgs...); err != nil {
		return nil, status.Errorf(codes.Internal, "query merchant login logs: %v", err)
	}

	items := make([]*pb.MerchantLoginLogInfo, 0, len(rows))
	for _, r := range rows {
		items = append(items, &pb.MerchantLoginLogInfo{
			Id:             uint64(r.Id),
			MerchantId:     uint64(r.MerchantId),
			MerchantNo:     r.MerchantNo,
			MerchantName:   r.MerchantName,
			MerchantUserId: uint64(r.MerchantUserId),
			UserName:       r.UserName,
			AuthType:       r.AuthType,
			Domain:         r.Domain,
			Ip:             r.Ip,
			Location:       r.Location,
			Headers:        r.Headers.String,
			Code:           r.Code,
			Response:       r.Response.String,
			CreatedAt:      r.CreatedAt.UTC().Format(time.RFC3339),
		})
	}
	return &pb.ListMerchantLoginLogsResp{Total: total, Items: items}, nil
}
