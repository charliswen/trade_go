package logic

import (
	"context"
	"encoding/json"
	"strings"

	sq "github.com/Masterminds/squirrel"
	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/charliswen/trade_go/app/channel/model"
	"github.com/charliswen/trade_go/app/channel/router"
	"github.com/charliswen/trade_go/app/channel/rpc/internal/svc"
	"github.com/charliswen/trade_go/app/channel/rpc/pb"
)

// ClearChannelPoliciesLogic 清空指定主体（商户 / 商户组 / 代理）在指定维度下的专属通道策略，
// 便于一键撤销下级商户/下级代理的专属覆盖，使其立刻恢复继承上级代理或分组配置。
type ClearChannelPoliciesLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewClearChannelPoliciesLogic 创建通道策略清空处理器。
func NewClearChannelPoliciesLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ClearChannelPoliciesLogic {
	return &ClearChannelPoliciesLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ClearChannelPolicies 批量删除指定主体符合条件的专属策略记录并广播全集群热更新。
func (l *ClearChannelPoliciesLogic) ClearChannelPolicies(in *pb.ClearChannelPoliciesReq) (*pb.ClearChannelPoliciesResp, error) {
	targetType := int64(in.TargetType)
	if targetType != router.PolicyTargetMerchant && targetType != router.PolicyTargetGroup && targetType != router.PolicyTargetAgent {
		return nil, status.Error(codes.InvalidArgument, "target_type must be 1 (merchant), 2 (group), or 3 (agent)")
	}
	targetIDs := dedupUint64(in.TargetIds)
	if len(targetIDs) == 0 {
		return nil, status.Error(codes.InvalidArgument, "target_ids must be non-empty")
	}

	where := sq.And{
		sq.Eq{"target_type": targetType},
		sq.Eq{"target_id": targetIDs},
	}
	if in.BizType > 0 {
		where = append(where, sq.Eq{"biz_type": in.BizType})
	}
	if m := strings.ToUpper(strings.TrimSpace(in.MethodCode)); m != "" {
		where = append(where, sq.Eq{"method_code": m})
	}
	if ccy := strings.ToUpper(strings.TrimSpace(in.Currency)); ccy != "" {
		where = append(where, sq.Eq{"currency": ccy})
	}
	if in.PolicyType > 0 {
		where = append(where, sq.Eq{"policy_type": in.PolicyType})
	}

	sqlStr, args, err := sq.Delete("`t_merchant_channel_policy`").Where(where).ToSql()
	if err != nil {
		return nil, status.Errorf(codes.Internal, "build clear policy query failed: %v", err)
	}
	res, err := l.svcCtx.DB.ExecCtx(l.ctx, sqlStr, args...)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "clear channel policies failed: %v", err)
	}
	deleted, _ := res.RowsAffected()

	if l.svcCtx.ConfigCache != nil {
		_ = l.svcCtx.ConfigCache.InvalidatePolicies(l.ctx, targetType, targetIDs, "clear_policy")
	}

	if l.svcCtx.AuditLogModel != nil {
		snap, _ := json.Marshal(map[string]any{
			"target_type": targetType,
			"target_ids":  targetIDs,
			"biz_type":    in.BizType,
			"method_code": in.MethodCode,
			"currency":    in.Currency,
			"deleted":     deleted,
		})
		_, _ = l.svcCtx.AuditLogModel.Insert(l.ctx, &model.TChannelAuditLog{
			TargetType:    4,
			TargetId:      int64(targetIDs[0]),
			ChannelCode:   "POLICY_CLEAR",
			Action:        "CLEAR",
			AfterData:     nullString(string(snap)),
			TriggerSource: 2,
			OperatorId:    int64(in.OperatorId),
			Reason:        strings.TrimSpace(in.Remark),
		})
	}

	return &pb.ClearChannelPoliciesResp{DeletedCount: deleted}, nil
}
