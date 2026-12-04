package logic

import (
	"context"
	"strings"
	"time"

	sq "github.com/Masterminds/squirrel"
	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/charliswen/trade_go/app/channel/model"
	"github.com/charliswen/trade_go/app/channel/rpc/internal/svc"
	"github.com/charliswen/trade_go/app/channel/rpc/pb"
)

// ListChannelPoliciesLogic 查询多主体（指定商户 / 商户分组 / 代理商）绑定的通道产品策略列表。
type ListChannelPoliciesLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewListChannelPoliciesLogic 创建通道策略列表查询处理器。
func NewListChannelPoliciesLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListChannelPoliciesLogic {
	return &ListChannelPoliciesLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ListChannelPolicies 按主体类型、主体 ID、业务类型、支付方式、币种或产品 ID 查询策略明细。
func (l *ListChannelPoliciesLogic) ListChannelPolicies(in *pb.ListChannelPoliciesReq) (*pb.ListChannelPoliciesResp, error) {
	where := sq.And{}
	if in.TargetType > 0 {
		where = append(where, sq.Eq{"target_type": in.TargetType})
	}
	if in.TargetId > 0 {
		where = append(where, sq.Eq{"target_id": in.TargetId})
	}
	if in.BizType > 0 {
		where = append(where, sq.Eq{"biz_type": in.BizType})
	}
	if m := strings.ToUpper(strings.TrimSpace(in.MethodCode)); m != "" {
		where = append(where, sq.Eq{"method_code": m})
	}
	if ccy := strings.ToUpper(strings.TrimSpace(in.Currency)); ccy != "" {
		where = append(where, sq.Eq{"currency": ccy})
	}
	if in.ChannelProductId > 0 {
		where = append(where, sq.Eq{"channel_product_id": in.ChannelProductId})
	}
	if in.Status > 0 {
		where = append(where, sq.Eq{"status": in.Status})
	}

	sqlStr, args, err := sq.Select(
		"`id`", "`biz_type`", "`target_type`", "`target_id`", "`app_id`", "`channel_product_id`",
		"`channel_code`", "`channel_account_id`", "`method_code`", "`currency`", "`policy_type`",
		"`allow_failover`", "`weight_override`", "`daily_limit`", "`monthly_limit`", "`status`",
		"`remark`", "`created_at`", "`updated_at`",
	).From("`t_merchant_channel_policy`").
		Where(where).
		OrderBy("`target_type` ASC", "`target_id` ASC", "`biz_type` ASC", "`id` ASC").
		ToSql()
	if err != nil {
		return nil, status.Errorf(codes.Internal, "build policy query failed: %v", err)
	}

	var rows []model.TMerchantChannelPolicy
	if err := l.svcCtx.DB.QueryRowsCtx(l.ctx, &rows, sqlStr, args...); err != nil {
		return nil, status.Errorf(codes.Internal, "query channel policies failed: %v", err)
	}

	prodCache := make(map[int64]*model.TChannelProduct, len(rows))
	accCache := make(map[int64]*model.TChannelAccount, len(rows))
	items := make([]*pb.ChannelPolicyInfo, 0, len(rows))

	for i := range rows {
		r := &rows[i]
		info := &pb.ChannelPolicyInfo{
			Id:               uint64(r.Id),
			BizType:          int32(r.BizType),
			TargetType:       int32(r.TargetType),
			TargetId:         uint64(r.TargetId),
			AppId:            uint64(r.AppId),
			ChannelProductId: uint64(r.ChannelProductId),
			ChannelCode:      r.ChannelCode,
			ChannelAccountId: uint64(r.ChannelAccountId),
			MethodCode:       r.MethodCode,
			Currency:         r.Currency,
			PolicyType:       int32(r.PolicyType),
			AllowFailover:    r.AllowFailover == 1,
			WeightOverride:   r.WeightOverride,
			DailyLimit:       r.DailyLimit.StringFixed(6),
			MonthlyLimit:     r.MonthlyLimit.StringFixed(6),
			Status:           int32(r.Status),
			Remark:           r.Remark,
			CreatedAt:        r.CreatedAt.UTC().Format(time.RFC3339),
		}
		if r.ChannelProductId > 0 {
			prod, ok := prodCache[r.ChannelProductId]
			if !ok {
				loaded, _ := l.svcCtx.ProductModel.FindOne(l.ctx, r.ChannelProductId)
				prod = loaded
				prodCache[r.ChannelProductId] = prod
			}
			if prod != nil {
				info.ProductCode = prod.ProductCode
				info.ProductName = prod.ProductName
				info.AccountCode = prod.AccountCode
			}
		} else if r.ChannelAccountId > 0 {
			acc, ok := accCache[r.ChannelAccountId]
			if !ok {
				loaded, _ := l.svcCtx.AccountModel.FindOne(l.ctx, r.ChannelAccountId)
				acc = loaded
				accCache[r.ChannelAccountId] = acc
			}
			if acc != nil {
				info.AccountCode = acc.AccountCode
			}
		}
		items = append(items, info)
	}
	return &pb.ListChannelPoliciesResp{Items: items}, nil
}
