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

// DeleteRouteRuleLogic 负责按规则编码删除路由规则及关联目标通道池，并广播全集群热更新。
type DeleteRouteRuleLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewDeleteRouteRuleLogic 创建路由规则删除处理器。
func NewDeleteRouteRuleLogic(ctx context.Context, svcCtx *svc.ServiceContext) *DeleteRouteRuleLogic {
	return &DeleteRouteRuleLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// DeleteRouteRule 级联清理 t_route_rule_target 并删除 t_route_rule 记录。
func (l *DeleteRouteRuleLogic) DeleteRouteRule(in *pb.DeleteRouteRuleReq) (*pb.DeleteRouteRuleResp, error) {
	code := strings.TrimSpace(in.RuleCode)
	if code == "" {
		return nil, status.Error(codes.InvalidArgument, "rule_code is required")
	}

	existing, err := l.svcCtx.RouteRuleModel.FindOneByRuleCode(l.ctx, code)
	if err != nil {
		if errors.Is(err, model.ErrNotFound) {
			return &pb.DeleteRouteRuleResp{Deleted: false}, nil
		}
		return nil, status.Errorf(codes.Internal, "query route rule %q failed: %v", code, err)
	}

	if _, err := l.svcCtx.DB.ExecCtx(l.ctx, "DELETE FROM `t_route_rule_target` WHERE `rule_id` = ?", existing.Id); err != nil {
		return nil, status.Errorf(codes.Internal, "delete targets for route rule %q failed: %v", code, err)
	}
	if err := l.svcCtx.RouteRuleModel.Delete(l.ctx, existing.Id); err != nil {
		return nil, status.Errorf(codes.Internal, "delete route rule %q failed: %v", code, err)
	}

	if l.svcCtx.ConfigCache != nil {
		_ = l.svcCtx.ConfigCache.InvalidateRoutes(l.ctx, existing.BizType, existing.CountryCode, existing.Currency, "delete_route_rule:"+code)
	}
	if l.svcCtx.AuditLogModel != nil {
		beforeBytes, _ := json.Marshal(existing)
		_, _ = l.svcCtx.AuditLogModel.Insert(l.ctx, &model.TChannelAuditLog{
			TargetType:    5,
			TargetId:      existing.Id,
			Action:        "DELETE",
			BeforeData:    nullString(string(beforeBytes)),
			TriggerSource: 2,
			OperatorId:    int64(in.OperatorId),
			Reason:        strings.TrimSpace(in.Reason),
		})
	}
	return &pb.DeleteRouteRuleResp{Deleted: true}, nil
}
