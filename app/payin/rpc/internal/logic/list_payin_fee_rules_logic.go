package logic

import (
	"context"
	"strings"

	sq "github.com/Masterminds/squirrel"
	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/charliswen/trade_go/app/payin/model"
	"github.com/charliswen/trade_go/app/payin/rpc/internal/svc"
	"github.com/charliswen/trade_go/app/payin/rpc/pb"
	"github.com/charliswen/trade_go/pkg/dbx"
)

// ListPayinFeeRulesLogic 负责查询代收、退款、预拒付、正式拒付及 3DS 多场景收费规则。
type ListPayinFeeRulesLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewListPayinFeeRulesLogic 创建代收收费规则列表查询处理器。
func NewListPayinFeeRulesLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListPayinFeeRulesLogic {
	return &ListPayinFeeRulesLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ListPayinFeeRules 按生效维度、目标值、费用场景、方式、国家、币种、渠道与状态筛选，按精细度与优先级排序返回。
func (l *ListPayinFeeRulesLogic) ListPayinFeeRules(in *pb.ListPayinFeeRulesReq) (*pb.ListPayinFeeRulesResp, error) {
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
			"`calc_mode`", "`rate`", "`fixed_fee`", "`min_fee`", "`max_fee`", "`fee_currency`",
			"`priority`", "`effective_at`", "`expired_at`", "`version`", "`status`", "`remark`",
			"`created_at`", "`updated_at`",
		).
		From("`t_payin_fee_rule`").
		Where(where).
		OrderBy("`target_type` DESC", "`priority` ASC", "`id` DESC").
		ToSql()
	if err != nil {
		return nil, status.Errorf(codes.Internal, "build payin fee rules query failed: %v", err)
	}

	var rows []model.TPayinFeeRule
	if err := l.svcCtx.DB.QueryRowsCtx(l.ctx, &rows, sqlStr, args...); err != nil {
		return nil, status.Errorf(codes.Internal, "query payin fee rules failed: %v", err)
	}

	items := make([]*pb.PayinFeeRuleInfo, 0, len(rows))
	for i := range rows {
		items = append(items, toPayinFeeRuleInfo(&rows[i]))
	}
	return &pb.ListPayinFeeRulesResp{Items: items}, nil
}
