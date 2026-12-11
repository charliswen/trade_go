package logic

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/channel/model"
	"trade_go/app/channel/rpc/internal/svc"
	"trade_go/app/channel/rpc/pb"
)

// ListCostChangeLogsLogic 查询通道成本/返佣规则结构化变更记录（支持按币种、业务方向、费用场景、调价方向与时间范围检索）。
type ListCostChangeLogsLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewListCostChangeLogsLogic 创建通道成本变更 Diff 查询处理器。
func NewListCostChangeLogsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListCostChangeLogsLogic {
	return &ListCostChangeLogsLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ListCostChangeLogs 从 t_channel_audit_log（target_type=4）解析前后成本快照并计算结构化变动方向。
func (l *ListCostChangeLogsLogic) ListCostChangeLogs(in *pb.ListCostChangeLogsReq) (*pb.ListCostChangeLogsResp, error) {
	page := in.Page
	if page <= 0 {
		page = 1
	}
	pageSize := in.PageSize
	if pageSize <= 0 {
		pageSize = 20
	}
	if pageSize > 100 {
		pageSize = 100
	}

	where := []string{"`target_type` = 4"}
	args := make([]any, 0, 8)
	if ch := strings.TrimSpace(in.ChannelCode); ch != "" {
		where = append(where, "`channel_code` = ?")
		args = append(args, ch)
	}
	if in.OperatorId > 0 {
		where = append(where, "`operator_id` = ?")
		args = append(args, in.OperatorId)
	}
	if st := strings.TrimSpace(in.StartTime); st != "" {
		t, err := parseFlexibleTime(st)
		if err != nil {
			return nil, status.Errorf(codes.InvalidArgument, "invalid start_time %q: %v", st, err)
		}
		where = append(where, "`created_at` >= ?")
		args = append(args, t)
	}
	if et := strings.TrimSpace(in.EndTime); et != "" {
		t, err := parseFlexibleTime(et)
		if err != nil {
			return nil, status.Errorf(codes.InvalidArgument, "invalid end_time %q: %v", et, err)
		}
		where = append(where, "`created_at` <= ?")
		args = append(args, t)
	}

	whereSQL := " WHERE " + strings.Join(where, " AND ")
	// 拉取匹配范围的最新成本审计记录（上限 2000 条）并在内存中做精确结构化字段筛选与分页
	q := "SELECT `id`,`target_type`,`target_id`,`channel_code`,`action`,`before_data`,`after_data`,`trigger_source`,`operator_id`,`reason`,`created_at` " +
		"FROM `t_channel_audit_log`" + whereSQL + " ORDER BY `id` DESC LIMIT 2000"

	var rows []model.TChannelAuditLog
	if err := l.svcCtx.DB.QueryRowsCtx(l.ctx, &rows, q, args...); err != nil {
		return nil, status.Errorf(codes.Internal, "query cost change logs failed: %v", err)
	}

	filterCcy := strings.ToUpper(strings.TrimSpace(in.Currency))
	filterDir := strings.ToUpper(strings.TrimSpace(in.ChangeDirection))
	matched := make([]*pb.CostChangeLogInfo, 0, len(rows))
	for _, r := range rows {
		item := parseCostAuditRow(r)
		if filterCcy != "" && !strings.EqualFold(item.Currency, filterCcy) {
			continue
		}
		if in.BizType > 0 && item.BizType != in.BizType {
			continue
		}
		if in.FeeScene > 0 && item.FeeScene != in.FeeScene {
			continue
		}
		if filterDir != "" && item.ChangeDirection != filterDir {
			continue
		}
		matched = append(matched, item)
	}

	total := int64(len(matched))
	start := int((page - 1) * pageSize)
	if start >= len(matched) {
		return &pb.ListCostChangeLogsResp{Total: total}, nil
	}
	end := start + int(pageSize)
	if end > len(matched) {
		end = len(matched)
	}
	return &pb.ListCostChangeLogsResp{
		Total: total,
		Items: matched[start:end],
	}, nil
}

type costRuleSnap struct {
	RuleCode    string          `json:"RuleCode"`
	BizType     int64           `json:"BizType"`
	FeeScene    int64           `json:"FeeScene"`
	FeeCurrency string          `json:"FeeCurrency"`
	Rate        decimal.Decimal `json:"Rate"`
	FixedFee    decimal.Decimal `json:"FixedFee"`
}

func parseCostAuditRow(r model.TChannelAuditLog) *pb.CostChangeLogInfo {
	var before, after costRuleSnap
	hasBefore := strings.TrimSpace(r.BeforeData.String) != "" && json.Unmarshal([]byte(r.BeforeData.String), &before) == nil
	hasAfter := strings.TrimSpace(r.AfterData.String) != "" && json.Unmarshal([]byte(r.AfterData.String), &after) == nil

	ref := after
	if !hasAfter && hasBefore {
		ref = before
	}

	dir := ComputeCostChangeDirection(r.Action, hasBefore, before.Rate, before.FixedFee, hasAfter, after.Rate, after.FixedFee)

	item := &pb.CostChangeLogInfo{
		Id:              uint64(r.Id),
		RuleId:          uint64(r.TargetId),
		RuleCode:        ref.RuleCode,
		ChannelCode:     r.ChannelCode,
		BizType:         int32(ref.BizType),
		FeeScene:        int32(ref.FeeScene),
		Currency:        strings.ToUpper(strings.TrimSpace(ref.FeeCurrency)),
		Action:          r.Action,
		ChangeDirection: dir,
		BeforeData:      r.BeforeData.String,
		AfterData:       r.AfterData.String,
		OperatorId:      uint64(r.OperatorId),
		Reason:          r.Reason,
		CreatedAt:       r.CreatedAt.UTC().Format(time.RFC3339),
	}
	if hasBefore {
		item.BeforeRate = before.Rate.String()
		item.BeforeFixedFee = before.FixedFee.String()
	}
	if hasAfter {
		item.AfterRate = after.Rate.String()
		item.AfterFixedFee = after.FixedFee.String()
	}
	return item
}

// ComputeCostChangeDirection 根据操作动作及变更前后的比例费率与固定费判定调价方向（UP / DOWN / CREATE / DELETE / MODIFIED）。
func ComputeCostChangeDirection(
	action string,
	hasBefore bool, beforeRate, beforeFixed decimal.Decimal,
	hasAfter bool, afterRate, afterFixed decimal.Decimal,
) string {
	switch strings.ToUpper(strings.TrimSpace(action)) {
	case "CREATE":
		return "CREATE"
	case "DELETE":
		return "DELETE"
	}
	if !hasBefore || !hasAfter {
		return "MODIFIED"
	}
	rateCmp := afterRate.Cmp(beforeRate)
	fixedCmp := afterFixed.Cmp(beforeFixed)
	switch {
	case (rateCmp > 0 && fixedCmp >= 0) || (rateCmp >= 0 && fixedCmp > 0):
		return "UP"
	case (rateCmp < 0 && fixedCmp <= 0) || (rateCmp <= 0 && fixedCmp < 0):
		return "DOWN"
	default:
		return "MODIFIED"
	}
}
