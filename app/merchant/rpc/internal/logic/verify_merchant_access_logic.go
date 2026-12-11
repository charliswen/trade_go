package logic

import (
	"context"
	"errors"
	"strconv"
	"strings"

	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/merchant/model"
	"trade_go/app/merchant/rpc/internal/svc"
	"trade_go/app/merchant/rpc/pb"
)

// VerifyMerchantAccessLogic 供 gateway / payin-rpc / payout-rpc 在交易入口统一校验商户准入资格：
// 1. 校验商户是否存在、主体状态是否允许交易（仅 1:正常 与 5:风险观察 放行）；
// 2. 优先校验分币种业务开关，未指定币种时校验商户总开关；
// 3. 若指定 app_id，校验应用归属该商户且处于启用态；
// 4. 顺手聚合返回商户所属启用分组 group_ids 与由近及远的上级代理链 agent_chain，供 channel-rpc.SelectRoute 直接透传。
type VerifyMerchantAccessLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewVerifyMerchantAccessLogic 创建商户交易准入校验处理器。
func NewVerifyMerchantAccessLogic(ctx context.Context, svcCtx *svc.ServiceContext) *VerifyMerchantAccessLogic {
	return &VerifyMerchantAccessLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// VerifyMerchantAccess 校验商户交易准入并返回分组与代理链上下文。
func (l *VerifyMerchantAccessLogic) VerifyMerchantAccess(in *pb.VerifyMerchantAccessReq) (*pb.VerifyMerchantAccessResp, error) {
	var (
		m   *model.TMerchant
		err error
	)
	switch {
	case in.MerchantId > 0:
		m, err = l.svcCtx.MerchantModel.FindOne(l.ctx, int64(in.MerchantId))
	case strings.TrimSpace(in.MerchantNo) != "":
		m, err = l.svcCtx.MerchantModel.FindOneByMerchantNo(l.ctx, strings.TrimSpace(in.MerchantNo))
	default:
		return nil, status.Error(codes.InvalidArgument, "merchant_id or merchant_no is required")
	}
	if err != nil {
		if errors.Is(err, model.ErrNotFound) {
			return &pb.VerifyMerchantAccessResp{
				Allowed:    false,
				DenyReason: "MERCHANT_NOT_FOUND",
			}, nil
		}
		return nil, status.Errorf(codes.Internal, "query merchant failed: %v", err)
	}

	info := toMerchantInfo(m)
	groupIDs := loadActiveGroupIDs(l.ctx, l.svcCtx.DB, m.Id)
	agentChain := parseAgentChain(uint64(m.AgentId), m.AgentIds)

	deny := func(reason string) *pb.VerifyMerchantAccessResp {
		return &pb.VerifyMerchantAccessResp{
			Allowed:    false,
			DenyReason: reason,
			Merchant:   info,
			GroupIds:   groupIDs,
			AgentChain: agentChain,
		}
	}

	// 状态校验：1:正常、5:风险观察允许放行（5 交由风控域进一步决策）；2:禁用、3:冻结、4:注销、6:限制交易直接拒绝
	if m.Status != 1 && m.Status != 5 {
		return deny("MERCHANT_STATUS_RESTRICTED"), nil
	}

	if in.BizType < 0 || in.BizType > 3 {
		return nil, status.Errorf(codes.InvalidArgument, "unsupported biz_type %d", in.BizType)
	}

	// 指定币种时以真实分币种权限为准，旧调用方未传币种才检查商户总开关。
	payin, payout, withdraw := m.PayinEnabled == 1, m.PayoutEnabled == 1, m.Withdraw == 1
	var ccyCfg *pb.MerchantCurrencyConfig
	if ccy := strings.ToUpper(strings.TrimSpace(in.Currency)); ccy != "" {
		if l.svcCtx.CurrencyModel == nil {
			return nil, status.Error(codes.FailedPrecondition, "merchant currency model is unavailable")
		}
		mc, cErr := l.svcCtx.CurrencyModel.FindOneByMerchantIdCurrency(l.ctx, m.Id, ccy)
		if cErr != nil {
			if errors.Is(cErr, model.ErrNotFound) {
				return deny("CURRENCY_NOT_ENABLED"), nil
			}
			return nil, status.Errorf(codes.Internal, "query merchant currency %s failed: %v", ccy, cErr)
		}
		payin, payout, withdraw = mc.PayinEnabled == 1, mc.PayoutEnabled == 1, mc.WithdrawEnabled == 1
		ccyCfg = &pb.MerchantCurrencyConfig{
			Currency: ccy, PayinEnabled: payin, PayoutEnabled: payout, WithdrawEnabled: withdraw, Status: int32(mc.Status),
		}
		if mc.Status != 1 {
			resp := deny("CURRENCY_DISABLED")
			resp.CurrencyConfig = ccyCfg
			return resp, nil
		}
	}
	reason := ""
	switch {
	case in.BizType == 1 && !payin:
		reason = "PAYIN_DISABLED"
	case in.BizType == 2 && !payout:
		reason = "PAYOUT_DISABLED"
	case in.BizType == 3 && !withdraw:
		reason = "WITHDRAW_DISABLED"
	}
	if reason != "" {
		resp := deny(reason)
		resp.CurrencyConfig = ccyCfg
		return resp, nil
	}

	// 若传入 app_id 或 app_no，校验应用归属当前商户、处于启用态并提取 MCC / 账单描述
	var (
		resolvedAppID     uint64
		effectiveMCC      string
		billingDescriptor string
	)
	if in.AppId > 0 || strings.TrimSpace(in.AppNo) != "" {
		var (
			app  *model.TMerchantApp
			aErr error
		)
		if in.AppId > 0 {
			app, aErr = l.svcCtx.AppModel.FindOne(l.ctx, int64(in.AppId))
		} else {
			app, aErr = l.svcCtx.AppModel.FindOneByAppNo(l.ctx, strings.TrimSpace(in.AppNo))
		}
		if aErr != nil {
			if errors.Is(aErr, model.ErrNotFound) {
				return deny("APP_NOT_FOUND"), nil
			}
			return nil, status.Errorf(codes.Internal, "query merchant app failed: %v", aErr)
		}
		if app.MerchantId != m.Id {
			return deny("APP_MERCHANT_MISMATCH"), nil
		}
		if app.Status != 1 {
			return deny("APP_DISABLED"), nil
		}
		resolvedAppID = uint64(app.Id)
		effectiveMCC = strings.TrimSpace(app.Mcc)
		billingDescriptor = strings.TrimSpace(app.BillingDescriptor)
	}

	// 读取商户 KYB 审核状态，并在应用未设置 MCC 时回退使用 KYB MCC
	var kybStatus int32
	if l.svcCtx.KybModel != nil {
		if kyb, kErr := l.svcCtx.KybModel.FindOneByMerchantId(l.ctx, m.Id); kErr == nil && kyb != nil {
			kybStatus = int32(kyb.KybStatus)
			if effectiveMCC == "" {
				effectiveMCC = strings.TrimSpace(kyb.Mcc)
			}
		}
	}

	info.KybStatus = kybStatus
	return &pb.VerifyMerchantAccessResp{
		Allowed:           true,
		Merchant:          info,
		GroupIds:          groupIDs,
		AgentChain:        agentChain,
		Mcc:               effectiveMCC,
		BillingDescriptor: billingDescriptor,
		ResolvedAppId:     resolvedAppID,
		KybStatus:         kybStatus,
		CurrencyConfig:    ccyCfg,
	}, nil
}

// loadActiveGroupIDs 查询商户所属且处于启用态（t_merchant_group.status=1）的分组 ID 列表。
func loadActiveGroupIDs(ctx context.Context, db sqlx.SqlConn, merchantID int64) []uint64 {
	if db == nil || merchantID <= 0 {
		return nil
	}
	var ids []uint64
	const q = "SELECT r.group_id FROM t_merchant_group_rel r " +
		"INNER JOIN t_merchant_group g ON g.id = r.group_id " +
		"WHERE r.merchant_id = ? AND g.status = 1 ORDER BY r.group_id ASC"
	_ = db.QueryRowsCtx(ctx, &ids, q, merchantID)
	return ids
}

// parseAgentChain 将 t_merchant.agent_id 与 agent_ids（如 ",1,5,12,"）解析为由近及远的去重代理链（如 [12, 5, 1]）。
func parseAgentChain(directAgentID uint64, agentIDsCSV string) []uint64 {
	seen := make(map[uint64]struct{}, 4)
	out := make([]uint64, 0, 4)
	appendID := func(id uint64) {
		if id == 0 {
			return
		}
		if _, dup := seen[id]; dup {
			return
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	appendID(directAgentID)
	parts := strings.Split(agentIDsCSV, ",")
	for i := len(parts) - 1; i >= 0; i-- {
		tok := strings.TrimSpace(parts[i])
		if tok == "" {
			continue
		}
		if id, err := strconv.ParseUint(tok, 10, 64); err == nil {
			appendID(id)
		}
	}
	return out
}
