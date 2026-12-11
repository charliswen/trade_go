package logic

import (
	"context"
	"errors"
	"sort"
	"strings"

	sq "github.com/Masterminds/squirrel"
	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/channel/governor"
	"trade_go/app/channel/model"
	"trade_go/app/channel/rpc/internal/svc"
	"trade_go/app/channel/rpc/pb"
	"trade_go/pkg/httpx"
)

// GetChannelAccountSetupLogic 为管理后台「一页式上游商户配置」聚合拉取：
// 所属通道信息 + 适配器分组表单/交易方式元数据 + 商户账户（编辑态）+ 已配置的敏感键名（脱敏）+ 已开通产品及其默认成功交易成本。
type GetChannelAccountSetupLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewGetChannelAccountSetupLogic 创建一页式商户配置详情查询处理器。
func NewGetChannelAccountSetupLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetChannelAccountSetupLogic {
	return &GetChannelAccountSetupLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// GetChannelAccountSetup 按 account_code（编辑）或 channel_code（新建模板）返回一页式商户配置全量视图。
func (l *GetChannelAccountSetupLogic) GetChannelAccountSetup(in *pb.GetChannelAccountSetupReq) (*pb.GetChannelAccountSetupResp, error) {
	acctCode := strings.TrimSpace(in.AccountCode)
	chCode := strings.TrimSpace(in.ChannelCode)
	if acctCode == "" && chCode == "" {
		return nil, status.Error(codes.InvalidArgument, "account_code or channel_code is required")
	}

	var (
		acc *model.TChannelAccount
		ch  *model.TChannel
		err error
	)
	if acctCode != "" {
		acc, err = l.svcCtx.AccountModel.FindOneByAccountCode(l.ctx, acctCode)
		if err != nil {
			if errors.Is(err, model.ErrNotFound) {
				return nil, status.Errorf(codes.NotFound, "channel account %q not found", acctCode)
			}
			return nil, status.Errorf(codes.Internal, "query channel account %q failed: %v", acctCode, err)
		}
		ch, err = l.svcCtx.ChannelModel.FindOne(l.ctx, acc.ChannelId)
		if err != nil {
			if errors.Is(err, model.ErrNotFound) {
				return nil, status.Errorf(codes.NotFound, "channel id %d not found", acc.ChannelId)
			}
			return nil, status.Errorf(codes.Internal, "query channel %d failed: %v", acc.ChannelId, err)
		}
	} else {
		ch, err = l.svcCtx.ChannelModel.FindOneByChannelCode(l.ctx, chCode)
		if err != nil {
			if errors.Is(err, model.ErrNotFound) {
				return nil, status.Errorf(codes.NotFound, "channel %q not found", chCode)
			}
			return nil, status.Errorf(codes.Internal, "query channel %q failed: %v", chCode, err)
		}
	}

	var adpMeta *pb.AdapterMetadataInfo
	if l.svcCtx.Adapters != nil {
		if adp, ok := l.svcCtx.Adapters.Get(ch.AdapterCode); ok {
			adpMeta = buildAdapterMetadataInfo(adp.Metadata())
		}
	}

	resp := &pb.GetChannelAccountSetupResp{
		Channel: buildChannelInfo(l.svcCtx, ch),
		Adapter: adpMeta,
	}
	if acc == nil {
		return resp, nil
	}

	resp.Account = buildChannelAccountInfo(acc)
	secretMap, _ := decryptAccountSecrets(l.svcCtx, ch, acc)
	resp.ConfiguredSecretKeys = sortedMapKeys(secretMap)

	items, err := loadAccountSetupProducts(l.ctx, l.svcCtx, acc.Id)
	if err != nil {
		return nil, err
	}
	resp.Products = items
	return resp, nil
}

// decryptAccountSecrets 解密账户历史 credentials_ciphertext 为键值 map（用于获取已配置敏感键名或更新时保留未重填密钥）。
func decryptAccountSecrets(svcCtx *svc.ServiceContext, ch *model.TChannel, acc *model.TChannelAccount) (map[string]any, error) {
	if acc == nil || !acc.CredentialsCiphertext.Valid {
		return nil, nil
	}
	raw := strings.TrimSpace(acc.CredentialsCiphertext.String)
	if raw == "" {
		return nil, nil
	}
	var plain []byte
	if svcCtx != nil && svcCtx.AEAD != nil {
		dec, err := svcCtx.AEAD.Decrypt(raw)
		if err != nil {
			// 兼容沙盒环境本地明文 JSON 历史数据
			if ch != nil && ch.Env == 1 && strings.HasPrefix(raw, "{") {
				plain = []byte(raw)
			} else {
				return nil, err
			}
		} else {
			plain = dec
		}
	} else if strings.HasPrefix(raw, "{") {
		plain = []byte(raw)
	}
	if len(plain) == 0 {
		return nil, nil
	}
	return httpx.DecodeJSONMap(plain)
}

func sortedMapKeys(m map[string]any) []string {
	if len(m) == 0 {
		return nil
	}
	keys := make([]string, 0, len(m))
	for k, v := range m {
		if v == nil {
			continue
		}
		if s, ok := v.(string); ok && strings.TrimSpace(s) == "" {
			continue
		}
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// loadAccountSetupProducts 加载指定商户账户下的全部产品及其默认成功交易成本规则（fee_scene=1）。
func loadAccountSetupProducts(ctx context.Context, svcCtx *svc.ServiceContext, accountID int64) ([]*pb.AccountSetupProductItem, error) {
	prodSQL, prodArgs, err := sq.Select(
		"`id`", "`product_code`", "`product_name`", "`channel_id`", "`channel_code`",
		"`channel_account_id`", "`account_code`", "`biz_type`", "`method_code`",
		"`country_code`", "`currency`", "`channel_method_code`", "`integration_mode`",
		"`defer_pay`", "`min_amount`", "`max_amount`", "`daily_limit`", "`fixed_amounts`",
		"`support_3ds`", "`support_preauth`", "`support_refund`", "`settle_days`",
		"`priority`", "`weight`", "`status`", "`remark`", "`created_at`", "`updated_at`",
	).From("`t_channel_product`").
		Where(sq.Eq{"channel_account_id": accountID}).
		OrderBy("`biz_type` ASC", "`priority` ASC", "`id` ASC").
		ToSql()
	if err != nil {
		return nil, status.Errorf(codes.Internal, "build account products query failed: %v", err)
	}

	var prods []model.TChannelProduct
	if err := svcCtx.DB.QueryRowsCtx(ctx, &prods, prodSQL, prodArgs...); err != nil {
		return nil, status.Errorf(codes.Internal, "query account products failed: %v", err)
	}
	if len(prods) == 0 {
		return nil, nil
	}

	// 批量查询该账号下启用中的全 1~8 类通道成本/返佣规则
	costScenes := []int64{
		governor.FeeSceneSuccessTx,
		governor.FeeSceneFailedTx,
		governor.FeeSceneRefund,
		governor.FeeScenePreDispute,
		governor.FeeSceneDispute,
		governor.FeeScene3DS,
		governor.FeeScenePreauth,
		governor.FeeSceneRebate,
	}
	costSQL, costArgs, err := sq.Select(
		"`id`", "`rule_code`", "`channel_product_id`", "`channel_id`", "`channel_code`",
		"`channel_account_id`", "`biz_type`", "`fee_scene`", "`card_scope`", "`is_commercial`",
		"`tier_type`", "`tier_min_amount`", "`tier_max_amount`", "`calc_mode`", "`rate`",
		"`fixed_fee`", "`min_fee`", "`max_fee`", "`fee_currency`", "`priority`",
		"`effective_at`", "`expired_at`", "`version`", "`status`", "`remark`",
		"`created_at`", "`updated_at`",
	).From("`t_channel_cost_rule`").
		Where(sq.And{
			sq.Eq{"channel_account_id": accountID},
			sq.Eq{"fee_scene": costScenes},
			sq.Eq{"status": 1},
		}).
		OrderBy("`priority` ASC", "`id` ASC").
		ToSql()
	if err != nil {
		return nil, status.Errorf(codes.Internal, "build account cost rules query failed: %v", err)
	}

	var costRows []model.TChannelCostRule
	if err := svcCtx.DB.QueryRowsCtx(ctx, &costRows, costSQL, costArgs...); err != nil {
		return nil, status.Errorf(codes.Internal, "query account cost rules failed: %v", err)
	}

	rulesBySceneAndProd := make(map[int64]map[int64]*model.TChannelCostRule, len(costScenes))
	for _, sc := range costScenes {
		rulesBySceneAndProd[sc] = make(map[int64]*model.TChannelCostRule)
	}
	for i := range costRows {
		r := &costRows[i]
		dst, ok := rulesBySceneAndProd[r.FeeScene]
		if !ok {
			continue
		}
		prefix := setupCostRulePrefixByScene[r.FeeScene]
		prev, exists := dst[r.ChannelProductId]
		if !exists || (prefix != "" && strings.HasPrefix(r.RuleCode, prefix) && !strings.HasPrefix(prev.RuleCode, prefix)) {
			dst[r.ChannelProductId] = r
		}
	}

	// 批量查询产品每日启用时间窗（t_channel_schedule: scope_type=3, action_type=3, schedule_type=1）
	prodIDs := make([]int64, 0, len(prods))
	for i := range prods {
		prodIDs = append(prodIDs, prods[i].Id)
	}
	schedByProd := make(map[int64]*model.TChannelSchedule, len(prods))
	if schedSQL, schedArgs, sErr := sq.Select(
		"`id`", "`schedule_code`", "`schedule_name`", "`scope_type`", "`scope_id`",
		"`action_type`", "`target_weight`", "`schedule_type`", "`timezone`",
		"`weekdays`", "`start_time`", "`end_time`", "`status`", "`remark`",
	).From("`t_channel_schedule`").
		Where(sq.And{
			sq.Eq{"scope_type": governor.ScheduleScopeProduct},
			sq.Eq{"scope_id": prodIDs},
			sq.Eq{"action_type": governor.ScheduleActionOnlyInWindow},
			sq.Eq{"schedule_type": governor.ScheduleTypeDaily},
			sq.Eq{"status": 1},
		}).
		OrderBy("`id` ASC").
		ToSql(); sErr == nil {
		var schedRows []model.TChannelSchedule
		if err := svcCtx.DB.QueryRowsCtx(ctx, &schedRows, schedSQL, schedArgs...); err == nil {
			for i := range schedRows {
				sr := &schedRows[i]
				prev, exists := schedByProd[sr.ScopeId]
				if !exists || (strings.HasPrefix(sr.ScheduleCode, "SCHED_") && !strings.HasPrefix(prev.ScheduleCode, "SCHED_")) {
					schedByProd[sr.ScopeId] = sr
				}
			}
		}
	}

	items := make([]*pb.AccountSetupProductItem, 0, len(prods))
	for i := range prods {
		p := &prods[i]
		item := &pb.AccountSetupProductItem{
			ProductId:         uint64(p.Id),
			ProductCode:       p.ProductCode,
			ProductName:       p.ProductName,
			BizType:           int32(p.BizType),
			MethodCode:        p.MethodCode,
			CountryCode:       p.CountryCode,
			Currency:          p.Currency,
			ChannelMethodCode: p.ChannelMethodCode,
			IntegrationMode:   int32(p.IntegrationMode),
			MinAmount:         p.MinAmount.StringFixed(6),
			MaxAmount:         p.MaxAmount.StringFixed(6),
			DailyLimit:        p.DailyLimit.StringFixed(6),
			FixedAmounts:      p.FixedAmounts,
			Support_3Ds:       p.Support3Ds == 1,
			SupportPreauth:    p.SupportPreauth == 1,
			SupportRefund:     p.SupportRefund == 1,
			SettleDays:        int32(p.SettleDays),
			Priority:          int32(p.Priority),
			Weight:            p.Weight,
			Status:            int32(p.Status),
			Remark:            p.Remark,
		}
		if cr := rulesBySceneAndProd[governor.FeeSceneSuccessTx][p.Id]; cr != nil {
			item.CostRuleCode = cr.RuleCode
			item.CostCalcMode = int32(cr.CalcMode)
			item.CostRate = cr.Rate.String()
			item.CostFixedFee = cr.FixedFee.String()
			item.CostMinFee = cr.MinFee.String()
			item.CostMaxFee = cr.MaxFee.String()
			item.CostFeeCurrency = cr.FeeCurrency
		}
		if fc := rulesBySceneAndProd[governor.FeeSceneFailedTx][p.Id]; fc != nil {
			item.FailFixedFee = fc.FixedFee.String()
		}
		if rb := rulesBySceneAndProd[governor.FeeSceneRebate][p.Id]; rb != nil {
			item.RebateRate = rb.Rate.String()
			item.RebateFixedFee = rb.FixedFee.String()
		}
		for _, sc := range costScenes {
			if r := rulesBySceneAndProd[sc][p.Id]; r != nil {
				item.CostRules = append(item.CostRules, &pb.AccountSetupCostRuleItem{
					FeeScene:    int32(r.FeeScene),
					CalcMode:    int32(r.CalcMode),
					Rate:        r.Rate.String(),
					FixedFee:    r.FixedFee.String(),
					MinFee:      r.MinFee.String(),
					MaxFee:      r.MaxFee.String(),
					FeeCurrency: r.FeeCurrency,
					RuleCode:    r.RuleCode,
				})
			}
		}
		if sc := schedByProd[p.Id]; sc != nil {
			item.ScheduleStartTime = sc.StartTime
			item.ScheduleEndTime = sc.EndTime
			item.ScheduleTimezone = sc.Timezone
		}
		items = append(items, item)
	}
	return items, nil
}
