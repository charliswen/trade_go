package logic

import (
	"context"
	"fmt"
	"strings"

	sq "github.com/Masterminds/squirrel"
	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/charliswen/trade_go/app/merchant/model"
	"github.com/charliswen/trade_go/app/merchant/rpc/internal/svc"
	"github.com/charliswen/trade_go/app/merchant/rpc/pb"
	"github.com/charliswen/trade_go/pkg/dbx"
)

// ListMerchantsLogic 处理商户多条件组合筛选、白名单安全排序及防 N+1 聚合分页查询。
type ListMerchantsLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewListMerchantsLogic 创建商户分页列表逻辑处理器。
func NewListMerchantsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListMerchantsLogic {
	return &ListMerchantsLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// 允许外部传入排序的字段白名单，防止动态 ORDER BY 注入。
var merchantSortAllowlist = map[string]string{
	"id":          "id",
	"created_at":  "created_at",
	"updated_at":  "updated_at",
	"risk_level":  "risk_level",
	"merchant_no": "merchant_no",
}

// ListMerchants 按类型、行业、国家、状态、上级代理、代理线子树、商户组、开通币种与模糊关键词分页返回商户列表，
// 并批量回填直属代理信息、开通币种和启用分组。
func (l *ListMerchantsLogic) ListMerchants(in *pb.ListMerchantsReq) (*pb.ListMerchantsResp, error) {
	_, size, offset := (dbx.PageReq{Page: in.Page, PageSize: in.PageSize}).Normalize()

	cond := sq.And{}
	if in.MerchantType > 0 {
		cond = append(cond, sq.Eq{"merchant_type": in.MerchantType})
	}
	if bt := strings.TrimSpace(in.BusinessType); bt != "" {
		cond = append(cond, sq.Eq{"business_type": bt})
	}
	if cc := strings.ToUpper(strings.TrimSpace(in.CountryCode)); cc != "" {
		cond = append(cond, sq.Eq{"country_code": cc})
	}
	if in.Status > 0 {
		cond = append(cond, sq.Eq{"status": in.Status})
	}
	if in.AgentId > 0 {
		cond = append(cond, sq.Eq{"agent_id": in.AgentId})
	}
	if in.AgentPathId > 0 {
		cond = append(cond, sq.Or{
			sq.Eq{"agent_id": in.AgentPathId},
			sq.Like{"agent_ids": fmt.Sprintf("%%,%d,%%", in.AgentPathId)},
		})
	}
	if in.GroupId > 0 {
		cond = append(cond, sq.Expr(
			"EXISTS (SELECT 1 FROM `t_merchant_group_rel` gr WHERE gr.`merchant_id` = `t_merchant`.`id` AND gr.`group_id` = ?)",
			in.GroupId,
		))
	}
	if ccy := strings.ToUpper(strings.TrimSpace(in.Currency)); ccy != "" {
		cond = append(cond, sq.Expr(
			"EXISTS (SELECT 1 FROM `t_merchant_currency` mc WHERE mc.`merchant_id` = `t_merchant`.`id` AND mc.`currency` = ? AND mc.`status` = 1)",
			ccy,
		))
	}
	if kw := strings.TrimSpace(in.Keyword); kw != "" {
		like := "%" + kw + "%"
		cond = append(cond, sq.Or{
			sq.Like{"merchant_no": like},
			sq.Like{"merchant_name": like},
			sq.Like{"email": like},
		})
	}

	countSQL, countArgs, err := dbx.Builder().Select("COUNT(*)").From("t_merchant").Where(cond).ToSql()
	if err != nil {
		return nil, status.Errorf(codes.Internal, "build count sql failed: %v", err)
	}
	var total int64
	if err := l.svcCtx.DB.QueryRowCtx(l.ctx, &total, countSQL, countArgs...); err != nil {
		return nil, status.Errorf(codes.Internal, "count merchants failed: %v", err)
	}
	if total == 0 {
		return &pb.ListMerchantsResp{Total: 0}, nil
	}

	listBuilder := dbx.Builder().
		Select("id", "merchant_no", "merchant_name", "merchant_type", "business_type", "country_code",
			"timezone", "locale", "email", "phone_code", "phone", "agent_id", "agent_ids",
			"status", "payin_enabled", "payout_enabled", "withdraw", "risk_level",
			"enable_ip_whitelist", "ip_whitelist", "remark", "create_ip", "created_at", "updated_at").
		From("t_merchant").
		Where(cond).
		Limit(size).
		Offset(offset)
	listBuilder = dbx.ApplyOrderBy(listBuilder, in.SortField, in.SortOrder, merchantSortAllowlist, "id DESC")

	listSQL, listArgs, err := listBuilder.ToSql()
	if err != nil {
		return nil, status.Errorf(codes.Internal, "build list sql failed: %v", err)
	}

	var rows []*model.TMerchant
	if err := l.svcCtx.DB.QueryRowsCtx(l.ctx, &rows, listSQL, listArgs...); err != nil {
		return nil, status.Errorf(codes.Internal, "list merchants failed: %v", err)
	}

	items := make([]*pb.MerchantInfo, 0, len(rows))
	for _, r := range rows {
		items = append(items, toMerchantInfo(r))
	}
	if err := enrichMerchantInfos(l.ctx, l.svcCtx.DB, items); err != nil {
		return nil, err
	}
	return &pb.ListMerchantsResp{
		Total: total,
		Items: items,
	}, nil
}
