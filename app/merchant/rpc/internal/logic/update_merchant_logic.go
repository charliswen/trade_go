package logic

import (
	"context"
	"errors"
	"strconv"
	"strings"

	sq "github.com/Masterminds/squirrel"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/merchant/domain"
	"trade_go/app/merchant/model"
	"trade_go/app/merchant/rpc/internal/svc"
	"trade_go/app/merchant/rpc/pb"
	"trade_go/pkg/dbx"
	"trade_go/pkg/outbox"
)

// UpdateMerchantLogic 负责编辑商户基础资料、业务开关、风险等级、开通币种及所属分组。
type UpdateMerchantLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewUpdateMerchantLogic 创建商户资料更新逻辑处理器。
func NewUpdateMerchantLogic(ctx context.Context, svcCtx *svc.ServiceContext) *UpdateMerchantLogic {
	return &UpdateMerchantLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// UpdateMerchant 在单事务内更新商户主表、差量同步币种与分组关联，记录敏感字段变更审计与 Outbox 事件，并主动失效缓存。
func (l *UpdateMerchantLogic) UpdateMerchant(in *pb.UpdateMerchantReq) (*pb.UpdateMerchantResp, error) {
	merchantName := strings.TrimSpace(in.MerchantName)
	if in.MerchantId == 0 || merchantName == "" {
		return nil, status.Error(codes.InvalidArgument, "merchant_id and merchant_name are required")
	}
	if in.RiskLevel > 99 {
		return nil, status.Error(codes.InvalidArgument, "risk_level must be between 0 and 99")
	}

	current, err := l.svcCtx.MerchantModel.FindOne(l.ctx, int64(in.MerchantId))
	if err != nil {
		if errors.Is(err, model.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "merchant not found")
		}
		return nil, status.Errorf(codes.Internal, "query merchant failed: %v", err)
	}

	switches := domain.BusinessPermissions{Payin: in.PayinEnabled, Payout: in.PayoutEnabled, Withdraw: in.WithdrawEnabled}
	explicitPermissions := in.UpdateCurrencies && len(in.CurrencyPermissions) > 0
	var desiredCurrencies []domain.CurrencyPermission
	if in.UpdateCurrencies {
		desiredCurrencies, err = resolveCurrencyPermissions(in.CurrencyPermissions, in.Currencies, switches)
		if err != nil {
			return nil, status.Error(codes.InvalidArgument, err.Error())
		}
		if explicitPermissions {
			switches = domain.AggregateCurrencyPermissions(desiredCurrencies)
		}
	}

	var desiredGroups []uint64
	if in.UpdateGroups {
		desiredGroups = domain.NormalizeUniqueIDs(in.GroupIds)
		if err := validateActiveGroups(l.ctx, l.svcCtx.DB, desiredGroups); err != nil {
			return nil, err
		}
	}

	tz := strings.TrimSpace(in.Timezone)
	if tz == "" {
		tz = current.Timezone
	}
	locale := strings.TrimSpace(in.Locale)
	if locale == "" {
		locale = current.Locale
	}
	countryCode := strings.ToUpper(strings.TrimSpace(in.CountryCode))

	newPayin := boolToInt64(switches.Payin)
	newPayout := boolToInt64(switches.Payout)
	newWithdraw := boolToInt64(switches.Withdraw)
	newRisk := int64(in.RiskLevel)

	err = l.svcCtx.DB.TransactCtx(l.ctx, func(ctx context.Context, session sqlx.Session) error {
		beforePayin, beforePayout, beforeWithdraw, beforeRisk := current.PayinEnabled, current.PayoutEnabled, current.Withdraw, current.RiskLevel
		if explicitPermissions {
			// 与币种同步一起锁定主表，避免并发编辑让审计前值来自旧缓存。
			var before struct {
				Payin    int64 `db:"payin_enabled"`
				Payout   int64 `db:"payout_enabled"`
				Withdraw int64 `db:"withdraw"`
				Risk     int64 `db:"risk_level"`
			}
			if err := session.QueryRowCtx(ctx, &before,
				"SELECT payin_enabled, payout_enabled, withdraw, risk_level FROM t_merchant WHERE id = ? FOR UPDATE", current.Id); err != nil {
				return err
			}
			beforePayin, beforePayout, beforeWithdraw, beforeRisk = before.Payin, before.Payout, before.Withdraw, before.Risk
		}
		const updateSQL = `UPDATE t_merchant SET
			merchant_name = ?, business_type = ?, country_code = ?, timezone = ?, locale = ?,
			email = ?, phone_code = ?, phone = ?,
			payin_enabled = ?, payout_enabled = ?, withdraw = ?, risk_level = ?, remark = ?
			WHERE id = ?`
		if _, err := session.ExecCtx(ctx, updateSQL,
			merchantName, strings.TrimSpace(in.BusinessType), countryCode, tz, locale,
			strings.TrimSpace(in.Email), strings.TrimSpace(in.PhoneCode), strings.TrimSpace(in.Phone),
			newPayin, newPayout, newWithdraw, newRisk, strings.TrimSpace(in.Remark),
			current.Id,
		); err != nil {
			return err
		}

		changedFields := make([]string, 0, 8)
		if in.UpdateCurrencies {
			if err := syncMerchantCurrenciesTx(ctx, session, current.Id, desiredCurrencies, explicitPermissions, in.OperatorId); err != nil {
				return err
			}
			changedFields = append(changedFields, "currencies")
			if explicitPermissions {
				changedFields = append(changedFields, "currency_permissions")
			}
		}
		if in.UpdateGroups {
			if err := syncMerchantGroupsTx(ctx, session, current.Id, desiredGroups); err != nil {
				return err
			}
			changedFields = append(changedFields, "groups")
		}

		// 针对交易开关与风险等级变动落盘合规审计流水。
		type auditDelta struct {
			field  string
			before int64
			after  int64
		}
		deltas := []auditDelta{
			{field: "payin_enabled", before: beforePayin, after: newPayin},
			{field: "payout_enabled", before: beforePayout, after: newPayout},
			{field: "withdraw", before: beforeWithdraw, after: newWithdraw},
			{field: "risk_level", before: beforeRisk, after: newRisk},
		}
		for _, d := range deltas {
			if d.before == d.after {
				continue
			}
			changedFields = append(changedFields, d.field)
			if err := insertMerchantConfigAuditTx(ctx, session, current.Id, in.OperatorId, d.field,
				strconv.FormatInt(d.before, 10), strconv.FormatInt(d.after, 10)); err != nil {
				return err
			}
		}

		eventID := l.svcCtx.IDGen.Next("EV")
		return outbox.InsertSessionTx(ctx, session, eventID, "trade.merchant.updated", current.MerchantNo, map[string]any{
			"merchant_id":    current.Id,
			"merchant_no":    current.MerchantNo,
			"changed_fields": changedFields,
			"operator_id":    in.OperatorId,
			"client_ip":      strings.TrimSpace(in.ClientIp),
		})
	})
	if err != nil {
		return nil, status.Errorf(codes.Internal, "update merchant failed: %v", err)
	}

	if evictErr := l.svcCtx.MerchantModel.EvictCache(l.ctx, current.Id, current.MerchantNo); evictErr != nil {
		l.Errorf("evict merchant cache after update failed: merchant_id=%d err=%v", current.Id, evictErr)
	}

	updated, err := l.svcCtx.MerchantModel.FindOne(l.ctx, current.Id)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "reload updated merchant failed: %v", err)
	}
	info := toMerchantInfo(updated)
	if err := enrichMerchantInfos(l.ctx, l.svcCtx.DB, []*pb.MerchantInfo{info}); err != nil {
		return nil, err
	}
	return &pb.UpdateMerchantResp{Merchant: info}, nil
}

// syncMerchantGroupsTx 在事务内差量增删商户-分组关联记录。
func syncMerchantGroupsTx(ctx context.Context, session sqlx.Session, merchantID int64, desired []uint64) error {
	var existingRaw []int64
	if err := session.QueryRowsCtx(ctx, &existingRaw,
		"SELECT `group_id` FROM `t_merchant_group_rel` WHERE `merchant_id` = ?", merchantID); err != nil {
		return err
	}
	existing := make([]uint64, 0, len(existingRaw))
	for _, id := range existingRaw {
		if id > 0 {
			existing = append(existing, uint64(id))
		}
	}
	toAdd, toRemove := domain.DiffUint64s(existing, desired)
	if len(toRemove) > 0 {
		delSQL, delArgs, err := dbx.Builder().
			Delete("`t_merchant_group_rel`").
			Where(sq.And{
				sq.Eq{"merchant_id": merchantID},
				sq.Eq{"group_id": toRemove},
			}).
			ToSql()
		if err != nil {
			return err
		}
		if _, err := session.ExecCtx(ctx, delSQL, delArgs...); err != nil {
			return err
		}
	}
	for _, gid := range toAdd {
		if _, err := session.ExecCtx(ctx,
			"INSERT INTO t_merchant_group_rel (merchant_id, group_id) VALUES (?, ?)",
			merchantID, gid); err != nil {
			return err
		}
	}
	return nil
}
