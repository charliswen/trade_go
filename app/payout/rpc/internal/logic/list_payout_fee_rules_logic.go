package logic

import (
	"context"
	"strings"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/payout/model"
	"trade_go/app/payout/rpc/internal/svc"
	"trade_go/app/payout/rpc/pb"
)

// ListPayoutFeeRulesLogic 查询商户代付收费规则列表。
type ListPayoutFeeRulesLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewListPayoutFeeRulesLogic 创建代付收费规则查询处理器。
func NewListPayoutFeeRulesLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListPayoutFeeRulesLogic {
	return &ListPayoutFeeRulesLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ListPayoutFeeRules 查询 t_payout_fee_rule。
func (l *ListPayoutFeeRulesLogic) ListPayoutFeeRules(in *pb.ListPayoutFeeRulesReq) (*pb.ListPayoutFeeRulesResp, error) {
	var conds []string
	var args []any
	if in.FeeScene > 0 {
		conds = append(conds, "`fee_scene` = ?")
		args = append(args, in.FeeScene)
	}
	if in.TargetType > 0 {
		conds = append(conds, "`target_type` = ?")
		args = append(args, in.TargetType)
	}
	if tv := strings.TrimSpace(in.TargetValue); tv != "" {
		conds = append(conds, "`target_value` = ?")
		args = append(args, tv)
	}
	if in.Status > 0 {
		conds = append(conds, "`status` = ?")
		args = append(args, in.Status)
	}
	where := ""
	if len(conds) > 0 {
		where = "WHERE " + strings.Join(conds, " AND ")
	}
	var rows []model.TPayoutFeeRule
	if err := l.svcCtx.DB.QueryRowsCtx(l.ctx, &rows,
		"SELECT `id`,`rule_code`,`target_type`,`target_value`,`fee_scene`,`method_code`,`country_code`,`currency`,`channel_code`,`tier_type`,`tier_min_amount`,`tier_max_amount`,`calc_mode`,`rate`,`fixed_fee`,`min_fee`,`max_fee`,`fee_currency`,`priority`,`effective_at`,`expired_at`,`version`,`status`,`remark`,`created_at`,`updated_at` FROM `t_payout_fee_rule` "+where+" ORDER BY `priority` ASC, `id` DESC LIMIT 200",
		args...,
	); err != nil {
		return nil, status.Errorf(codes.Internal, "list payout fee rules: %v", err)
	}
	items := make([]*pb.PayoutFeeRuleInfo, 0, len(rows))
	for i := range rows {
		items = append(items, feeRuleToPB(&rows[i]))
	}
	return &pb.ListPayoutFeeRulesResp{Items: items}, nil
}
