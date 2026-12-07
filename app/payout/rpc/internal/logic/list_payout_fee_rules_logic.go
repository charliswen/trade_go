package logic

import (
	"context"
	"strings"

	sq "github.com/Masterminds/squirrel"
	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/charliswen/trade_go/app/payout/model"
	"github.com/charliswen/trade_go/app/payout/rpc/internal/svc"
	"github.com/charliswen/trade_go/app/payout/rpc/pb"
	"github.com/charliswen/trade_go/pkg/dbx"
)

// ListPayoutFeeRulesLogic 负责查询代付及部分成功退回多场景阶梯收费规则。
type ListPayoutFeeRulesLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewListPayoutFeeRulesLogic 创建代付收费规则列表查询处理器。
func NewListPayoutFeeRulesLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListPayoutFeeRulesLogic {
	return &ListPayoutFeeRulesLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ListPayoutFeeRules 按生效维度、目标值、费用场景、方式、国家、币种、渠道与状态筛选，按精细度与优先级排序返回。
func (l *ListPayoutFeeRulesLogic) ListPayoutFeeRules(in *pb.ListPayoutFeeRulesReq) (*pb.ListPayoutFeeRulesResp, error) {
	where := sq.And{}
	if in.TargetType > 0 {
		where = append(where, sq.Eq{"`target_type`": in.TargetType})
	}
	if tv := strings.TrimSpace(in.TargetValue); tv != "" {
		where = append(where, sq.Eq{"`target_value`": tv})
	}
	if in.FeeScene > 0 {
		where = append(where, sq.Eq{"`fee_scene`": in.FeeScene})
	}
	if m := strings.ToUpper(strings.TrimSpace(in.MethodCode)); m != "" {
		where = append(where, sq.Eq{"`method_code`": m})
	}
	if cc := strings.ToUpper(strings.TrimSpace(in.CountryCode)); cc != "" {
		where = append(where, sq.Eq{"`country_code`": cc})
	}
	if ccy := strings.ToUpper(strings.TrimSpace(in.Currency)); ccy != "" {
		where = append(where, sq.Eq{"`currency`": ccy})
	}
	if ch := strings.ToUpper(strings.TrimSpace(in.ChannelCode)); ch != "" {
		where = append(where, sq.Eq{"`channel_code`": ch})
	}
	if in.Status > 0 {
		where = append(where, sq.Eq{"`status`": in.Status})
	}

	sqlStr, args, err := dbx.Builder().
		Select(
			"`id`", "`rule_code`", "`target_type`", "`target_value`", "`fee_scene`",
			"`method_code`", "`country_code`", "`currency`", "`channel_code`",
			"`tier_type`", "`tier_min_amount`", "`tier_max_amount`",
			"`calc_mode`", "`rate`", "`fixed_fee`", "`min_fee`", "`max_fee`", "`fee_currency`",
			"`priority`", "`effective_at`", "`expired_at`", "`version`", "`status`", "`remark`",
			"`created_at`", "`updated_at`",
		).
		From("`t_payout_fee_rule`").
		Where(where).
		OrderBy("`target_type` DESC", "`priority` ASC", "`id` DESC").
		ToSql()
	if err != nil {
		return nil, status.Errorf(codes.Internal, "build payout fee rules query failed: %v", err)
	}

	var rows []model.TPayoutFeeRule
	if err := l.svcCtx.DB.QueryRowsCtx(l.ctx, &rows, sqlStr, args...); err != nil {
		return nil, status.Errorf(codes.Internal, "query payout fee rules failed: %v", err)
	}

	items := make([]*pb.PayoutFeeRuleInfo, 0, len(rows))
	for i := range rows {
		items = append(items, toPayoutFeeRuleInfo(&rows[i]))
	}
	return &pb.ListPayoutFeeRulesResp{Items: items}, nil
}
