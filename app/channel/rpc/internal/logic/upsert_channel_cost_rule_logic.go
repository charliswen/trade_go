package logic

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/charliswen/trade_go/app/channel/governor"
	"github.com/charliswen/trade_go/app/channel/model"
	"github.com/charliswen/trade_go/app/channel/rpc/internal/svc"
	"github.com/charliswen/trade_go/app/channel/rpc/pb"
	"github.com/charliswen/trade_go/pkg/payutil"
)

// UpsertChannelCostRuleLogic 负责新增或更新通道成本与返佣规则（支持自动递增版本号与全集群热更新）。
type UpsertChannelCostRuleLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewUpsertChannelCostRuleLogic 创建通道成本规则写入处理器。
func NewUpsertChannelCostRuleLogic(ctx context.Context, svcCtx *svc.ServiceContext) *UpsertChannelCostRuleLogic {
	return &UpsertChannelCostRuleLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// UpsertChannelCostRule 校验并写入 t_channel_cost_rule，更新时自动递增 version 并淘汰成本二级缓存。
func (l *UpsertChannelCostRuleLogic) UpsertChannelCostRule(in *pb.UpsertChannelCostRuleReq) (*pb.UpsertChannelCostRuleResp, error) {
	ruleCode := strings.TrimSpace(in.RuleCode)
	if ruleCode == "" {
		return nil, status.Error(codes.InvalidArgument, "rule_code is required")
	}

	chCode := strings.TrimSpace(in.ChannelCode)
	var (
		chID     int64
		accID    = int64(in.ChannelAccountId)
		prodID   = int64(in.ChannelProductId)
		bizType  = int64(in.BizType)
	)
	if prodID > 0 && l.svcCtx.ProductModel != nil {
		prod, err := l.svcCtx.ProductModel.FindOne(l.ctx, prodID)
		if err != nil {
			if errors.Is(err, model.ErrNotFound) {
				return nil, status.Errorf(codes.NotFound, "channel_product_id %d not found", prodID)
			}
			return nil, status.Errorf(codes.Internal, "query channel product failed: %v", err)
		}
		chID = prod.ChannelId
		chCode = prod.ChannelCode
		accID = prod.ChannelAccountId
		if bizType == 0 {
			bizType = prod.BizType
		}
	} else if chCode != "" && l.svcCtx.ChannelModel != nil {
		ch, err := l.svcCtx.ChannelModel.FindOneByChannelCode(l.ctx, chCode)
		if err != nil {
			if errors.Is(err, model.ErrNotFound) {
				return nil, status.Errorf(codes.NotFound, "channel %q not found", chCode)
			}
			return nil, status.Errorf(codes.Internal, "query channel failed: %v", err)
		}
		chID = ch.Id
	}
	if chCode == "" {
		return nil, status.Error(codes.InvalidArgument, "channel_code or channel_product_id is required")
	}

	tierMin, err := parseOptionalDecimal(in.TierMinAmount)
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "invalid tier_min_amount: %v", err)
	}
	tierMax, err := parseOptionalDecimal(in.TierMaxAmount)
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "invalid tier_max_amount: %v", err)
	}
	rate, err := parseOptionalDecimal(in.Rate)
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "invalid rate: %v", err)
	}
	fixedFee, err := parseOptionalDecimal(in.FixedFee)
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "invalid fixed_fee: %v", err)
	}
	minFee, err := parseOptionalDecimal(in.MinFee)
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "invalid min_fee: %v", err)
	}
	maxFee, err := parseOptionalDecimal(in.MaxFee)
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "invalid max_fee: %v", err)
	}

	feeCcy := ""
	if s := strings.TrimSpace(in.FeeCurrency); s != "" {
		feeCcy = payutil.NormalizeCurrencyCode(s)
		if feeCcy == "" {
			return nil, status.Errorf(codes.InvalidArgument, "invalid fee_currency %q", s)
		}
	}

	// 截断至秒级，避免 MySQL DATETIME 对 >=500ms 向上进位导致刚新建的规则在 1 秒内误判为“尚未生效”
	effAt := time.Now().UTC().Truncate(time.Second)
	if s := strings.TrimSpace(in.EffectiveAt); s != "" {
		parsed, pErr := time.Parse(time.RFC3339, s)
		if pErr != nil {
			return nil, status.Errorf(codes.InvalidArgument, "invalid effective_at %q: %v", s, pErr)
		}
		effAt = parsed.UTC().Truncate(time.Second)
	}
	var (
		expNull sql.NullTime
		expPtr  *time.Time
	)
	if s := strings.TrimSpace(in.ExpiredAt); s != "" {
		parsed, pErr := time.Parse(time.RFC3339, s)
		if pErr != nil {
			return nil, status.Errorf(codes.InvalidArgument, "invalid expired_at %q: %v", s, pErr)
		}
		utc := parsed.UTC()
		expNull = sql.NullTime{Time: utc, Valid: true}
		expPtr = &utc
	}

	feeScene := int64(in.FeeScene)
	if feeScene <= 0 {
		feeScene = governor.FeeSceneSuccessTx
	}
	calcMode := int64(in.CalcMode)
	if calcMode <= 0 {
		calcMode = governor.CalcModeMixed
	}
	prio := in.Priority
	if prio <= 0 {
		prio = 100
	}
	st := int64(in.Status)
	if st != 1 && st != 2 {
		st = 1
	}

	spec := governor.CostRuleSpec{
		RuleCode:         ruleCode,
		ChannelProductID: prodID,
		ChannelAccountID: accID,
		ChannelCode:      chCode,
		BizType:          bizType,
		FeeScene:         feeScene,
		CardScope:        int64(in.CardScope),
		IsCommercial:     int64(in.IsCommercial),
		TierType:         int64(in.TierType),
		TierMinAmount:    tierMin,
		TierMaxAmount:    tierMax,
		CalcMode:         calcMode,
		Rate:             rate,
		FixedFee:         fixedFee,
		MinFee:           minFee,
		MaxFee:           maxFee,
		FeeCurrency:      feeCcy,
		Priority:         prio,
		EffectiveAt:      effAt,
		ExpiredAt:        expPtr,
	}
	if err := governor.ValidateCostRuleSpec(spec); err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}

	existing, findErr := l.svcCtx.CostRuleModel.FindOneByRuleCode(l.ctx, ruleCode)
	if findErr != nil && !errors.Is(findErr, model.ErrNotFound) {
		return nil, status.Errorf(codes.Internal, "query cost rule %q failed: %v", ruleCode, findErr)
	}

	ver := int64(1)
	if existing != nil {
		ver = existing.Version + 1
	}

	row := &model.TChannelCostRule{
		RuleCode:         ruleCode,
		ChannelProductId: prodID,
		ChannelId:        chID,
		ChannelCode:      chCode,
		ChannelAccountId: accID,
		BizType:          bizType,
		FeeScene:         feeScene,
		CardScope:        int64(in.CardScope),
		IsCommercial:     int64(in.IsCommercial),
		TierType:         int64(in.TierType),
		TierMinAmount:    tierMin,
		TierMaxAmount:    tierMax,
		CalcMode:         calcMode,
		Rate:             rate,
		FixedFee:         fixedFee,
		MinFee:           minFee,
		MaxFee:           maxFee,
		FeeCurrency:      feeCcy,
		Priority:         prio,
		EffectiveAt:      effAt,
		ExpiredAt:        expNull,
		Version:          ver,
		Status:           st,
		Remark:           strings.TrimSpace(in.Remark),
	}

	action := "CREATE"
	var beforeSnap string
	if existing == nil {
		res, err := l.svcCtx.CostRuleModel.Insert(l.ctx, row)
		if err != nil {
			return nil, status.Errorf(codes.Internal, "insert cost rule %q failed: %v", ruleCode, err)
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
		if err := l.svcCtx.CostRuleModel.Update(l.ctx, row); err != nil {
			return nil, status.Errorf(codes.Internal, "update cost rule %q failed: %v", ruleCode, err)
		}
	}

	if l.svcCtx.ConfigCache != nil {
		_ = l.svcCtx.ConfigCache.InvalidateCostRules(l.ctx, chCode, "upsert_cost_rule:"+ruleCode)
		if existing != nil && existing.ChannelCode != chCode {
			_ = l.svcCtx.ConfigCache.InvalidateCostRules(l.ctx, existing.ChannelCode, "upsert_cost_rule_old:"+ruleCode)
		}
	}
	if l.svcCtx.AuditLogModel != nil {
		afterBytes, _ := json.Marshal(row)
		_, _ = l.svcCtx.AuditLogModel.Insert(l.ctx, &model.TChannelAuditLog{
			TargetType:    4, // 4: t_channel_cost_rule
			TargetId:      row.Id,
			ChannelCode:   chCode,
			Action:        action,
			BeforeData:    nullString(beforeSnap),
			AfterData:     nullString(string(afterBytes)),
			TriggerSource: 2,
			OperatorId:    int64(in.OperatorId),
			Reason:        row.Remark,
		})
	}

	if reloaded, err := l.svcCtx.CostRuleModel.FindOneByRuleCode(l.ctx, ruleCode); err == nil && reloaded != nil {
		row = reloaded
	}
	return &pb.UpsertChannelCostRuleResp{Rule: buildChannelCostRuleInfo(row)}, nil
}
