package logic

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/charliswen/trade_go/app/channel/model"
	"github.com/charliswen/trade_go/app/channel/router"
	"github.com/charliswen/trade_go/app/channel/rpc/internal/svc"
	"github.com/charliswen/trade_go/app/channel/rpc/pb"
)

// BatchAssignChannelPoliciesLogic 实现面向运营的高效批量通道产品指派：
// 支持一次勾选多个商户 / 商户组 / 代理（target_ids）与多个通道产品（product_ids，含同通道同方式不同限额档位），
// 按 REPLACE（默认，按本次涉及的 biz_type+method_code+currency 维度覆盖）或 APPEND 模式在单事务内原子写入，
// 随后立即广播淘汰全集群策略缓存，实现零重启生效。
type BatchAssignChannelPoliciesLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewBatchAssignChannelPoliciesLogic 创建批量通道策略配置处理器。
func NewBatchAssignChannelPoliciesLogic(ctx context.Context, svcCtx *svc.ServiceContext) *BatchAssignChannelPoliciesLogic {
	return &BatchAssignChannelPoliciesLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// BatchAssignChannelPolicies 批量为指定主体（商户/商户组/代理）绑定一个或多个通道产品策略。
func (l *BatchAssignChannelPoliciesLogic) BatchAssignChannelPolicies(in *pb.BatchAssignChannelPoliciesReq) (*pb.BatchAssignChannelPoliciesResp, error) {
	targetType := int64(in.TargetType)
	if targetType != router.PolicyTargetMerchant && targetType != router.PolicyTargetGroup && targetType != router.PolicyTargetAgent {
		return nil, status.Error(codes.InvalidArgument, "target_type must be 1 (merchant), 2 (group), or 3 (agent)")
	}
	targetIDs := dedupUint64(in.TargetIds)
	productIDs := dedupUint64(in.ProductIds)
	if len(targetIDs) == 0 || len(productIDs) == 0 {
		return nil, status.Error(codes.InvalidArgument, "target_ids and product_ids must be non-empty")
	}

	policyType := int64(in.PolicyType)
	if policyType <= 0 {
		policyType = 1 // 默认 1: 指定通道白名单池
	}
	if policyType < 1 || policyType > 4 {
		return nil, status.Error(codes.InvalidArgument, "policy_type must be between 1 and 4")
	}

	mode := strings.ToUpper(strings.TrimSpace(in.Mode))
	if mode == "" {
		mode = "REPLACE"
	}
	if mode != "REPLACE" && mode != "APPEND" {
		return nil, status.Errorf(codes.InvalidArgument, "invalid mode %q: must be REPLACE or APPEND", in.Mode)
	}

	allowFailover := boolToInt64(in.AllowFailover)
	if policyType == 4 {
		// 锁定模式强制禁止自动切通道
		allowFailover = 0
	}
	weightOverride := in.WeightOverride
	if weightOverride == 0 && policyType != 3 {
		// proto 默认 0 且非权重覆盖策略时，归一化为 -1 表示不覆盖通道默认权重
		weightOverride = -1
	}

	dailyLimit, err := parseOptionalDecimal(in.DailyLimit)
	if err != nil || dailyLimit.IsNegative() {
		return nil, status.Errorf(codes.InvalidArgument, "invalid daily_limit %q", in.DailyLimit)
	}
	monthlyLimit, err := parseOptionalDecimal(in.MonthlyLimit)
	if err != nil || monthlyLimit.IsNegative() {
		return nil, status.Errorf(codes.InvalidArgument, "invalid monthly_limit %q", in.MonthlyLimit)
	}

	// 加载并校验所有待绑定的通道产品均存在
	type dimKey struct {
		bizType int64
		method  string
		ccy     string
	}
	products := make([]*model.TChannelProduct, 0, len(productIDs))
	dims := make(map[dimKey]struct{}, len(productIDs))
	for _, pid := range productIDs {
		prod, pErr := l.svcCtx.ProductModel.FindOne(l.ctx, int64(pid))
		if pErr != nil {
			if errors.Is(pErr, model.ErrNotFound) {
				return nil, status.Errorf(codes.NotFound, "channel product id %d not found", pid)
			}
			return nil, status.Errorf(codes.Internal, "load channel product %d failed: %v", pid, pErr)
		}
		products = append(products, prod)
		dims[dimKey{bizType: prod.BizType, method: prod.MethodCode, ccy: prod.Currency}] = struct{}{}
	}

	remark := strings.TrimSpace(in.Remark)
	var affected int64

	// 单事务原子执行：REPLACE 模式下先清除目标主体在相同 (biz_type, method_code, currency, policy_type) 下的旧绑定
	err = l.svcCtx.DB.TransactCtx(l.ctx, func(ctx context.Context, session sqlx.Session) error {
		const delSQL = "DELETE FROM `t_merchant_channel_policy` " +
			"WHERE `target_type` = ? AND `target_id` = ? AND `app_id` = ? AND `biz_type` = ? AND `method_code` = ? AND `currency` = ? AND `policy_type` = ?"
		const upsertSQL = "INSERT INTO `t_merchant_channel_policy` " +
			"(`biz_type`,`target_type`,`target_id`,`app_id`,`channel_product_id`,`channel_code`,`channel_account_id`," +
			"`method_code`,`currency`,`policy_type`,`allow_failover`,`weight_override`,`daily_limit`,`monthly_limit`,`status`,`remark`) " +
			"VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,1,?) " +
			"ON DUPLICATE KEY UPDATE `policy_type`=VALUES(`policy_type`),`allow_failover`=VALUES(`allow_failover`)," +
			"`weight_override`=VALUES(`weight_override`),`daily_limit`=VALUES(`daily_limit`),`monthly_limit`=VALUES(`monthly_limit`)," +
			"`status`=1,`remark`=VALUES(`remark`)"

		for _, tid := range targetIDs {
			if mode == "REPLACE" {
				for d := range dims {
					if _, dErr := session.ExecCtx(ctx, delSQL, targetType, tid, in.AppId, d.bizType, d.method, d.ccy, policyType); dErr != nil {
						return dErr
					}
				}
			}
			for _, prod := range products {
				if _, uErr := session.ExecCtx(ctx, upsertSQL,
					prod.BizType, targetType, tid, in.AppId, prod.Id, prod.ChannelCode, prod.ChannelAccountId,
					prod.MethodCode, prod.Currency, policyType, allowFailover, weightOverride,
					dailyLimit.StringFixed(6), monthlyLimit.StringFixed(6), remark,
				); uErr != nil {
					return uErr
				}
				affected++
			}
		}
		return nil
	})
	if err != nil {
		return nil, status.Errorf(codes.Internal, "batch assign channel policies failed: %v", err)
	}

	// 立即广播全集群淘汰策略二级缓存（含 L2 Redis 与多副本 L1 内存）
	if l.svcCtx.ConfigCache != nil {
		_ = l.svcCtx.ConfigCache.InvalidatePolicies(l.ctx, targetType, targetIDs, "batch_assign_policy")
	}

	if l.svcCtx.AuditLogModel != nil {
		snap, _ := json.Marshal(map[string]any{
			"target_type": targetType,
			"target_ids":  targetIDs,
			"product_ids": productIDs,
			"policy_type": policyType,
			"mode":        mode,
		})
		_, _ = l.svcCtx.AuditLogModel.Insert(l.ctx, &model.TChannelAuditLog{
			TargetType:    4, // 4: t_merchant_channel_policy
			TargetId:      int64(targetIDs[0]),
			ChannelCode:   products[0].ChannelCode,
			Action:        "BATCH_ASSIGN",
			AfterData:     nullString(string(snap)),
			TriggerSource: 2,
			OperatorId:    int64(in.OperatorId),
			Reason:        remark,
		})
	}

	return &pb.BatchAssignChannelPoliciesResp{AffectedCount: affected}, nil
}

func dedupUint64(in []uint64) []uint64 {
	seen := make(map[uint64]struct{}, len(in))
	out := make([]uint64, 0, len(in))
	for _, v := range in {
		if v == 0 {
			continue
		}
		if _, dup := seen[v]; dup {
			continue
		}
		seen[v] = struct{}{}
		out = append(out, v)
	}
	return out
}
