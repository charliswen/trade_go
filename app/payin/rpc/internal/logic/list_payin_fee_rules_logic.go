package logic

import (
	"context"
	"strings"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/payin/model"
	"trade_go/app/payin/rpc/internal/svc"
	"trade_go/app/payin/rpc/pb"
)

// ListPayinFeeRulesLogic 查询商户代收及争议收费规则列表。
type ListPayinFeeRulesLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewListPayinFeeRulesLogic 创建商户收费规则查询处理器。
func NewListPayinFeeRulesLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListPayinFeeRulesLogic {
	return &ListPayinFeeRulesLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ListPayinFeeRules 按场景、生效维度、目标值与状态查询 t_payin_fee_rule。
func (l *ListPayinFeeRulesLogic) ListPayinFeeRules(in *pb.ListPayinFeeRulesReq) (*pb.ListPayinFeeRulesResp, error) {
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
	var rows []model.TPayinFeeRule
	if err := l.svcCtx.DB.QueryRowsCtx(l.ctx, &rows,
		"SELECT `id`,`rule_code`,`target_type`,`target_value`,`fee_scene`,`method_code`,`country_code`,`currency`,`channel_code`,`calc_mode`,`rate`,`fixed_fee`,`min_fee`,`max_fee`,`fee_currency`,`priority`,`effective_at`,`expired_at`,`version`,`status`,`remark`,`created_at`,`updated_at` FROM `t_payin_fee_rule` "+where+" ORDER BY `priority` ASC, `id` DESC LIMIT 200",
		args...,
	); err != nil {
		return nil, status.Errorf(codes.Internal, "list payin fee rules: %v", err)
	}
	items := make([]*pb.PayinFeeRuleInfo, 0, len(rows))
	for i := range rows {
		items = append(items, feeRuleToPB(&rows[i]))
	}
	return &pb.ListPayinFeeRulesResp{Items: items}, nil
}
