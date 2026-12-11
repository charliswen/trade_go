package logic

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/channel/model"
	"trade_go/app/channel/rpc/internal/svc"
	"trade_go/app/channel/rpc/pb"
)

// DeleteCircuitRuleLogic 负责删除指定通道自动熔断规则，并广播淘汰熔断规则二级缓存。
type DeleteCircuitRuleLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewDeleteCircuitRuleLogic 创建熔断规则删除处理器。
func NewDeleteCircuitRuleLogic(ctx context.Context, svcCtx *svc.ServiceContext) *DeleteCircuitRuleLogic {
	return &DeleteCircuitRuleLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// DeleteCircuitRule 按 id 或 rule_code 删除 t_channel_circuit_rule 并写入审计日志。
func (l *DeleteCircuitRuleLogic) DeleteCircuitRule(in *pb.DeleteCircuitRuleReq) (*pb.DeleteCircuitRuleResp, error) {
	if in.Id == 0 && strings.TrimSpace(in.RuleCode) == "" {
		return nil, status.Error(codes.InvalidArgument, "id or rule_code is required")
	}

	var (
		existing *model.TChannelCircuitRule
		err      error
	)
	if in.Id > 0 {
		existing, err = l.svcCtx.CircuitRuleModel.FindOne(l.ctx, int64(in.Id))
	} else {
		existing, err = l.svcCtx.CircuitRuleModel.FindOneByRuleCode(l.ctx, strings.TrimSpace(in.RuleCode))
	}
	if err != nil {
		if errors.Is(err, model.ErrNotFound) {
			return &pb.DeleteCircuitRuleResp{Deleted: false}, nil
		}
		return nil, status.Errorf(codes.Internal, "query circuit rule failed: %v", err)
	}

	beforeBytes, _ := json.Marshal(existing)
	if delErr := l.svcCtx.CircuitRuleModel.Delete(l.ctx, existing.Id); delErr != nil {
		return nil, status.Errorf(codes.Internal, "delete circuit rule failed: %v", delErr)
	}
	if l.svcCtx.ConfigCache != nil {
		_ = l.svcCtx.ConfigCache.InvalidateCircuitRules(l.ctx, "delete_circuit_rule:"+existing.RuleCode)
	}
	if l.svcCtx.AuditLogModel != nil {
		_, _ = l.svcCtx.AuditLogModel.Insert(l.ctx, &model.TChannelAuditLog{
			TargetType:    5,
			TargetId:      existing.Id,
			ChannelCode:   existing.ChannelCode,
			Action:        "DELETE",
			BeforeData:    nullString(string(beforeBytes)),
			TriggerSource: 2,
			OperatorId:    int64(in.OperatorId),
			Reason:        strings.TrimSpace(in.Reason),
		})
	}
	return &pb.DeleteCircuitRuleResp{Deleted: true}, nil
}
