package logic

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/channel/governor"
	"trade_go/app/channel/model"
	"trade_go/app/channel/rpc/internal/svc"
	"trade_go/app/channel/rpc/pb"
)

// UpsertCircuitRuleLogic 负责新增或更新通道自动熔断规则，写库后广播全集群热更新并写入审计日志。
type UpsertCircuitRuleLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewUpsertCircuitRuleLogic 创建熔断规则写入处理器。
func NewUpsertCircuitRuleLogic(ctx context.Context, svcCtx *svc.ServiceContext) *UpsertCircuitRuleLogic {
	return &UpsertCircuitRuleLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// UpsertCircuitRule 校验并落库 t_channel_circuit_rule，触发多副本热更新。
func (l *UpsertCircuitRuleLogic) UpsertCircuitRule(in *pb.UpsertCircuitRuleReq) (*pb.UpsertCircuitRuleResp, error) {
	ruleCode := strings.TrimSpace(in.RuleCode)
	ruleName := strings.TrimSpace(in.RuleName)
	if strings.EqualFold(ruleCode, globalCircuitRuleCode) {
		return nil, status.Error(codes.InvalidArgument, "use SaveGlobalCircuitConfig to update the default rule")
	}
	if ruleCode == "" || ruleName == "" {
		return nil, status.Error(codes.InvalidArgument, "rule_code and rule_name are required")
	}

	minRate, err := parseOptionalDecimal(in.MinSuccessRate)
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "invalid min_success_rate %q: %v", in.MinSuccessRate, err)
	}

	recoverRate, err := governor.ParseCircuitRate(strings.TrimSpace(in.RecoverRate))
	if err != nil && strings.TrimSpace(in.RecoverRate) != "" {
		return nil, status.Error(codes.InvalidArgument, "recover_rate must be a decimal with up to 8 fractional digits")
	}
	if in.TimeoutThresholdMs > governor.MaxCircuitSQLInt {
		return nil, status.Error(codes.InvalidArgument, "timeout_threshold_ms exceeds storage range")
	}

	winSec := in.WindowSeconds
	if winSec <= 0 {
		winSec = 300
	}
	minReq := in.MinRequests
	if minReq <= 0 {
		minReq = 20
	}
	trigMode := int64(in.TriggerMode)
	if trigMode <= 0 {
		trigMode = governor.CircuitTriggerAny
	}
	actType := int64(in.ActionType)
	if actType <= 0 {
		actType = governor.CircuitActionOpen
	}
	cooldown := in.CooldownSeconds
	if cooldown <= 0 {
		cooldown = 300
	}
	probes := in.HalfOpenProbes
	if probes <= 0 {
		probes = 3
	}
	st := int64(in.Status)
	if st != 1 && st != 2 {
		st = 1
	}

	spec := governor.CircuitRuleSpec{
		RuleCode:           ruleCode,
		RuleName:           ruleName,
		BizType:            int64(in.BizType),
		ChannelCode:        strings.TrimSpace(in.ChannelCode),
		ChannelAccountID:   int64(in.ChannelAccountId),
		WindowSeconds:      winSec,
		MinRequests:        minReq,
		MinSuccessRate:     minRate,
		MaxConsecFails:     in.MaxConsecFails,
		MaxAvgLatencyMs:    in.MaxAvgLatencyMs,
		TimeoutThresholdMs: in.TimeoutThresholdMs,
		RecoverRate:        recoverRate,
		TriggerMode:        trigMode,
		ActionType:         actType,
		DegradeWeight:      in.DegradeWeight,
		CooldownSeconds:    cooldown,
		HalfOpenProbes:     probes,
		AutoRecover:        in.AutoRecover,
		NotifyEnabled:      in.NotifyEnabled,
	}
	if err := governor.ValidateCircuitRuleSpec(spec); err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}

	existing, findErr := l.svcCtx.CircuitRuleModel.FindOneByRuleCode(l.ctx, ruleCode)
	if findErr != nil && !errors.Is(findErr, model.ErrNotFound) {
		return nil, status.Errorf(codes.Internal, "query circuit rule %q failed: %v", ruleCode, findErr)
	}

	row := &model.TChannelCircuitRule{
		RuleCode:           ruleCode,
		RuleName:           ruleName,
		BizType:            int64(in.BizType),
		ChannelCode:        strings.TrimSpace(in.ChannelCode),
		ChannelAccountId:   int64(in.ChannelAccountId),
		WindowSeconds:      winSec,
		MinRequests:        minReq,
		MinSuccessRate:     minRate,
		MaxConsecFails:     in.MaxConsecFails,
		MaxAvgLatencyMs:    in.MaxAvgLatencyMs,
		TimeoutThresholdMs: in.TimeoutThresholdMs,
		RecoverRate:        recoverRate,
		TriggerMode:        trigMode,
		ActionType:         actType,
		DegradeWeight:      in.DegradeWeight,
		CooldownSeconds:    cooldown,
		HalfOpenProbes:     probes,
		AutoRecover:        boolToInt64(in.AutoRecover),
		NotifyEnabled:      boolToInt64(in.NotifyEnabled),
		Status:             st,
		Remark:             strings.TrimSpace(in.Remark),
	}

	action := "CREATE"
	var beforeSnap string
	if existing == nil {
		res, err := l.svcCtx.CircuitRuleModel.Insert(l.ctx, row)
		if err != nil {
			return nil, status.Errorf(codes.Internal, "insert circuit rule %q failed: %v", ruleCode, err)
		}
		if id, err := res.LastInsertId(); err == nil {
			row.Id = id
		}
	} else {
		action = "UPDATE"
		if b, err := json.Marshal(existing); err == nil {
			beforeSnap = string(b)
		}
		row.Id = existing.Id
		if err := l.svcCtx.CircuitRuleModel.Update(l.ctx, row); err != nil {
			return nil, status.Errorf(codes.Internal, "update circuit rule %q failed: %v", ruleCode, err)
		}
	}

	if l.svcCtx.ConfigCache != nil {
		_ = l.svcCtx.ConfigCache.InvalidateCircuitRules(l.ctx, "upsert_circuit_rule:"+ruleCode)
	}
	if l.svcCtx.AuditLogModel != nil {
		afterBytes, _ := json.Marshal(row)
		_, _ = l.svcCtx.AuditLogModel.Insert(l.ctx, &model.TChannelAuditLog{
			TargetType:    5,
			TargetId:      row.Id,
			ChannelCode:   row.ChannelCode,
			Action:        action,
			BeforeData:    nullString(beforeSnap),
			AfterData:     nullString(string(afterBytes)),
			TriggerSource: 2,
			OperatorId:    int64(in.OperatorId),
			Reason:        row.Remark,
		})
	}

	if reloaded, err := l.svcCtx.CircuitRuleModel.FindOneByRuleCode(l.ctx, ruleCode); err == nil && reloaded != nil {
		row = reloaded
	}
	return &pb.UpsertCircuitRuleResp{Rule: buildCircuitRuleInfo(row)}, nil
}
