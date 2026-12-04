package logic

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/charliswen/trade_go/app/channel/model"
	"github.com/charliswen/trade_go/app/channel/rpc/internal/svc"
	"github.com/charliswen/trade_go/app/channel/rpc/pb"
)

// DeleteChannelCostRuleLogic 负责按规则编码删除通道成本规则并广播全集群热更新。
type DeleteChannelCostRuleLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewDeleteChannelCostRuleLogic 创建通道成本规则删除处理器。
func NewDeleteChannelCostRuleLogic(ctx context.Context, svcCtx *svc.ServiceContext) *DeleteChannelCostRuleLogic {
	return &DeleteChannelCostRuleLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// DeleteChannelCostRule 删除指定 rule_code 的成本规则并记录审计日志。
func (l *DeleteChannelCostRuleLogic) DeleteChannelCostRule(in *pb.DeleteChannelCostRuleReq) (*pb.DeleteChannelCostRuleResp, error) {
	code := strings.TrimSpace(in.RuleCode)
	if code == "" {
		return nil, status.Error(codes.InvalidArgument, "rule_code is required")
	}

	existing, err := l.svcCtx.CostRuleModel.FindOneByRuleCode(l.ctx, code)
	if err != nil {
		if errors.Is(err, model.ErrNotFound) {
			return &pb.DeleteChannelCostRuleResp{Deleted: false}, nil
		}
		return nil, status.Errorf(codes.Internal, "query cost rule %q failed: %v", code, err)
	}

	if err := l.svcCtx.CostRuleModel.Delete(l.ctx, existing.Id); err != nil {
		return nil, status.Errorf(codes.Internal, "delete cost rule %q failed: %v", code, err)
	}
	if l.svcCtx.ConfigCache != nil {
		_ = l.svcCtx.ConfigCache.InvalidateCostRules(l.ctx, existing.ChannelCode, "delete_cost_rule:"+code)
	}
	if l.svcCtx.AuditLogModel != nil {
		beforeBytes, _ := json.Marshal(existing)
		_, _ = l.svcCtx.AuditLogModel.Insert(l.ctx, &model.TChannelAuditLog{
			TargetType:    4,
			TargetId:      existing.Id,
			ChannelCode:   existing.ChannelCode,
			Action:        "DELETE",
			BeforeData:    nullString(string(beforeBytes)),
			TriggerSource: 2,
			OperatorId:    int64(in.OperatorId),
			Reason:        strings.TrimSpace(in.Reason),
		})
	}
	return &pb.DeleteChannelCostRuleResp{Deleted: true}, nil
}
