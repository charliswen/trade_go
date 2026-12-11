package logic

import (
	"context"
	"fmt"

	sq "github.com/Masterminds/squirrel"
	"github.com/zeromicro/go-zero/core/stores/sqlx"

	"trade_go/app/merchant/domain"
	"trade_go/app/merchant/rpc/pb"
	"trade_go/pkg/dbx"
)

type merchantCurrencyRow struct {
	MerchantId      int64  `db:"merchant_id"`
	Currency        string `db:"currency"`
	PayinEnabled    int64  `db:"payin_enabled"`
	PayoutEnabled   int64  `db:"payout_enabled"`
	WithdrawEnabled int64  `db:"withdraw_enabled"`
}

func (r merchantCurrencyRow) businessPermissions() domain.BusinessPermissions {
	return domain.BusinessPermissions{
		Payin: r.PayinEnabled == 1, Payout: r.PayoutEnabled == 1, Withdraw: r.WithdrawEnabled == 1,
	}
}

// resolveCurrencyPermissions 优先使用显式分币种配置。旧客户端的币种列表继承总开关。
func resolveCurrencyPermissions(explicit []*pb.MerchantCurrencyPermission, legacy []string, defaults domain.BusinessPermissions) ([]domain.CurrencyPermission, error) {
	if len(explicit) == 0 {
		currencies, err := domain.NormalizeCurrencies(legacy)
		if err != nil {
			return nil, err
		}
		permissions := make([]domain.CurrencyPermission, 0, len(currencies))
		for _, ccy := range currencies {
			permissions = append(permissions, domain.CurrencyPermission{Currency: ccy, BusinessPermissions: defaults})
		}
		return permissions, nil
	}

	permissions := make([]domain.CurrencyPermission, 0, len(explicit))
	for _, p := range explicit {
		permissions = append(permissions, domain.CurrencyPermission{
			Currency: p.GetCurrency(),
			BusinessPermissions: domain.BusinessPermissions{
				Payin: p.GetPayinEnabled(), Payout: p.GetPayoutEnabled(), Withdraw: p.GetWithdrawEnabled(),
			},
		})
	}
	return domain.NormalizeCurrencyPermissions(permissions)
}

const insertMerchantCurrencySQL = `INSERT INTO t_merchant_currency
	(merchant_id, currency, payin_enabled, payout_enabled, withdraw_enabled, status) VALUES (?, ?, ?, ?, ?, 1)`

// syncMerchantCurrenciesTx 在锁定商户主表后同步币种。旧请求只恢复已有币种的状态，不覆盖其权限。
func syncMerchantCurrenciesTx(ctx context.Context, session sqlx.Session, merchantID int64, desired []domain.CurrencyPermission, explicit bool, operatorID uint64) error {
	var rows []merchantCurrencyRow
	if err := session.QueryRowsCtx(ctx, &rows,
		`SELECT merchant_id, currency, payin_enabled, payout_enabled, withdraw_enabled
		 FROM t_merchant_currency WHERE merchant_id = ? AND status = 1 ORDER BY id ASC`,
		merchantID); err != nil {
		return err
	}
	active := make(map[string]domain.BusinessPermissions, len(rows))
	for _, row := range rows {
		active[row.Currency] = row.businessPermissions()
	}

	upsert := insertMerchantCurrencySQL + " ON DUPLICATE KEY UPDATE status = 1"
	if explicit {
		upsert = insertMerchantCurrencySQL + ` ON DUPLICATE KEY UPDATE
			payin_enabled = VALUES(payin_enabled), payout_enabled = VALUES(payout_enabled),
			withdraw_enabled = VALUES(withdraw_enabled), status = 1`
	}
	for _, p := range desired {
		if _, err := session.ExecCtx(ctx, upsert, merchantID, p.Currency,
			boolToInt64(p.Payin), boolToInt64(p.Payout), boolToInt64(p.Withdraw)); err != nil {
			return err
		}
		before, wasActive := active[p.Currency]
		if explicit && (!wasActive || before != p.BusinessPermissions) {
			if err := insertMerchantConfigAuditTx(ctx, session, merchantID, operatorID, "currency_permissions",
				currencyAuditValue(p.Currency, before, wasActive), currencyAuditValue(p.Currency, p.BusinessPermissions, true)); err != nil {
				return err
			}
		}
		delete(active, p.Currency)
	}

	// 每笔审计只记一个币种，避免超出变更前后字段长度，且按原开通顺序记停用流水。
	var toDisable []string
	for _, row := range rows {
		if before, removed := active[row.Currency]; removed {
			toDisable = append(toDisable, row.Currency)
			if explicit {
				if err := insertMerchantConfigAuditTx(ctx, session, merchantID, operatorID, "currency_permissions",
					currencyAuditValue(row.Currency, before, true), currencyAuditValue(row.Currency, before, false)); err != nil {
					return err
				}
			}
		}
	}
	if len(toDisable) == 0 {
		return nil
	}
	query, args, err := dbx.Builder().Update("`t_merchant_currency`").Set("status", 2).
		Where(sq.Eq{"merchant_id": merchantID, "currency": toDisable}).ToSql()
	if err != nil {
		return err
	}
	_, err = session.ExecCtx(ctx, query, args...)
	return err
}

func currencyAuditValue(currency string, p domain.BusinessPermissions, active bool) string {
	if !active {
		return currency + ": inactive"
	}
	return fmt.Sprintf("%s: payin=%d, payout=%d, withdraw=%d",
		currency, boolToInt64(p.Payin), boolToInt64(p.Payout), boolToInt64(p.Withdraw))
}

func insertMerchantConfigAuditTx(ctx context.Context, session sqlx.Session, merchantID int64, operatorID uint64, field, before, after string) error {
	_, err := session.ExecCtx(ctx,
		`INSERT INTO t_merchant_status_log
			(target_type, target_id, merchant_id, field_name, before_value, after_value, trigger_type, operator_id, reason)
		 VALUES (1, ?, ?, ?, ?, ?, 2, ?, 'update merchant config')`,
		merchantID, merchantID, field, before, after, operatorID)
	return err
}
