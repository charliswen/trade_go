package logic

import (
	"context"
	"strings"

	sq "github.com/Masterminds/squirrel"
	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/payout/model"
	"trade_go/app/payout/rpc/internal/svc"
	"trade_go/app/payout/rpc/pb"
	"trade_go/pkg/dbx"
)

// ListPayoutMerchantPoliciesLogic 负责查询商户代付风控、扣款方式与大额/突发二次确认策略。
type ListPayoutMerchantPoliciesLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewListPayoutMerchantPoliciesLogic 创建代付策略列表查询处理器。
func NewListPayoutMerchantPoliciesLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListPayoutMerchantPoliciesLogic {
	return &ListPayoutMerchantPoliciesLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ListPayoutMerchantPolicies 按商户、应用与可选币种筛选代付安全策略列表。
func (l *ListPayoutMerchantPoliciesLogic) ListPayoutMerchantPolicies(in *pb.ListPayoutMerchantPoliciesReq) (*pb.ListPayoutMerchantPoliciesResp, error) {
	where := sq.And{}
	if in.MerchantId > 0 {
		where = append(where, sq.Eq{"`merchant_id`": in.MerchantId})
	}
	if in.AppId > 0 {
		where = append(where, sq.Eq{"`app_id`": in.AppId})
	}
	if ccy := strings.ToUpper(strings.TrimSpace(in.Currency)); ccy != "" {
		where = append(where, sq.Eq{"`currency`": ccy})
	}

	sqlStr, args, err := dbx.Builder().
		Select(
			"`id`", "`merchant_id`", "`app_id`", "`currency`", "`deduct_mode`",
			"`balance_ratio_limit`", "`dup_check_interval_sec`", "`confirm_amount_threshold`",
			"`burst_window_sec`", "`burst_count_threshold`", "`burst_hold_active`", "`burst_released_at`",
			"`confirm_approvers`", "`confirm_remind_1_min`", "`confirm_remind_2_min`", "`confirm_timeout_min`",
			"`unclaimed_enabled`", "`api_version`", "`remark`", "`created_at`", "`updated_at`",
		).
		From("`t_payout_merchant_policy`").
		Where(where).
		OrderBy("`app_id` ASC", "`currency` ASC", "`id` DESC").
		ToSql()
	if err != nil {
		return nil, status.Errorf(codes.Internal, "build payout merchant policies query failed: %v", err)
	}

	var rows []model.TPayoutMerchantPolicy
	if err := l.svcCtx.DB.QueryRowsCtx(l.ctx, &rows, sqlStr, args...); err != nil {
		return nil, status.Errorf(codes.Internal, "query payout merchant policies failed: %v", err)
	}

	ids := make([]int64, 0, len(rows))
	for i := range rows {
		ids = append(ids, rows[i].Id)
	}
	allowMap, _ := l.svcCtx.MerchantPolicyModel.GetAllowEmptyMemberIDMap(l.ctx, ids)

	items := make([]*pb.PayoutMerchantPolicyInfo, 0, len(rows))
	for i := range rows {
		item := toPayoutMerchantPolicyInfo(&rows[i])
		item.AllowEmptyMemberId = allowMap[rows[i].Id]
		items = append(items, item)
	}
	return &pb.ListPayoutMerchantPoliciesResp{Items: items}, nil
}
