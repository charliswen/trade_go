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

// ListMerchantTemplatesLogic 分页查询商户开户配置模板库（t_merchant_config_template）。
type ListMerchantTemplatesLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewListMerchantTemplatesLogic 创建商户配置模板列表查询处理器。
func NewListMerchantTemplatesLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListMerchantTemplatesLogic {
	return &ListMerchantTemplatesLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ListMerchantTemplates 支持按状态与名称/编号关键词分页查询商户配置模板。
func (l *ListMerchantTemplatesLogic) ListMerchantTemplates(in *pb.ListMerchantTemplatesReq) (*pb.ListMerchantTemplatesResp, error) {
	_, size, offset := (dbx.PageReq{Page: in.Page, PageSize: in.PageSize}).Normalize()

	cond := sq.And{}
	if in.Status > 0 {
		cond = append(cond, sq.Eq{"`status`": in.Status})
	}
	if kw := strings.TrimSpace(in.Keyword); kw != "" {
		like := "%" + dbx.EscapeLike(kw) + "%"
		cond = append(cond, sq.Or{
			sq.Like{"`template_no`": like},
			sq.Like{"`template_name`": like},
			sq.Like{"`description`": like},
		})
	}

	countSQL, countArgs, err := dbx.Builder().
		Select("COUNT(*)").
		From("`t_merchant_config_template`").
		Where(cond).
		ToSql()
	if err != nil {
		return nil, status.Errorf(codes.Internal, "build template count sql: %v", err)
	}
	var total int64
	if err := l.svcCtx.DB.QueryRowCtx(l.ctx, &total, countSQL, countArgs...); err != nil {
		return nil, status.Errorf(codes.Internal, "count merchant templates: %v", err)
	}
	if total == 0 {
		return &pb.ListMerchantTemplatesResp{Total: 0}, nil
	}

	querySQL, queryArgs, err := dbx.Builder().
		Select("`id`", "`template_no`", "`template_name`", "`description`", "`version`", "`config_payload`", "`used_count`", "`status`", "`created_by`", "`updated_by`", "`created_at`", "`updated_at`").
		From("`t_merchant_config_template`").
		Where(cond).
		OrderBy("`updated_at` DESC, `id` DESC").
		Limit(uint64(size)).
		Offset(uint64(offset)).
		ToSql()
	if err != nil {
		return nil, status.Errorf(codes.Internal, "build template list sql: %v", err)
	}
	var rows []model.TMerchantConfigTemplate
	if err := l.svcCtx.DB.QueryRowsCtx(l.ctx, &rows, querySQL, queryArgs...); err != nil {
		return nil, status.Errorf(codes.Internal, "query merchant templates: %v", err)
	}

	items := make([]*pb.MerchantConfigTemplateInfo, 0, len(rows))
	for i := range rows {
		items = append(items, templateModelToPB(&rows[i]))
	}
	return &pb.ListMerchantTemplatesResp{Total: total, Items: items}, nil
}
