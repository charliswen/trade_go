package logic

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/logx"

	chpb "trade_go/app/channel/rpc/pb"
	"trade_go/app/payin/model"
	"trade_go/app/payin/rpc/internal/svc"
	"trade_go/app/payin/rpc/pb"
	"trade_go/pkg/mask"
)

// 国际卡预授权请款状态常量（对应 t_payin_card_ext.capture_status）。
const (
	CardCaptureStatusNone    int64 = 0 // 非预授权（SALE）
	CardCaptureStatusPending int64 = 1 // 预授权待请款
	CardCaptureStatusPartial int64 = 2 // 部分请款
	CardCaptureStatusFull    int64 = 3 // 全部请款
	CardCaptureStatusVoided  int64 = 4 // 已撤销 VOID
)

// isCardPayinMethod 判断支付方式是否为国际卡类收单。
func isCardPayinMethod(methodCode string) bool {
	m := strings.ToUpper(strings.TrimSpace(methodCode))
	return m == "CARD" || strings.Contains(m, "CARD") || m == "VISA" || m == "MASTERCARD" || m == "AMEX" || m == "JCB" || m == "UNIONPAY"
}

// cardExtToPB 将 t_payin_card_ext 转换为 PCI DSS 合规的对外 Proto 视图（强制 6 位 BIN 截断，不透传 CAVV 密文）。
func cardExtToPB(ext *model.TPayinCardExt) *pb.PayinCardExtInfo {
	if ext == nil {
		return nil
	}
	capturedAt := ""
	if ext.CapturedAt.Valid {
		capturedAt = ext.CapturedAt.Time.UTC().Format(time.RFC3339)
	}
	voidedAt := ""
	if ext.VoidedAt.Valid {
		voidedAt = ext.VoidedAt.Time.UTC().Format(time.RFC3339)
	}
	return &pb.PayinCardExtInfo{
		OrderNo:           ext.OrderNo,
		CardScheme:        ext.CardScheme,
		CardType:          ext.CardType,
		CardBin:           mask.TruncateCardBIN(ext.CardBin),
		CardLast4:         ext.CardLast4,
		CardFingerprint:   ext.CardFingerprint,
		NetworkToken:      ext.NetworkToken,
		CardExpMonth:      ext.CardExpMonth,
		CardExpYear:       ext.CardExpYear,
		CardHolderName:    ext.CardHolderName,
		IssuerCountry:     ext.IssuerCountry,
		IsCommercial:      ext.IsCommercial == 1,
		BillingDescriptor: ext.BillingDescriptor,
		AuthCode:          ext.AuthCode,
		Arn:               ext.Arn,
		Rrn:               ext.Rrn,
		ThreeDsVersion:    ext.ThreeDsVersion,
		ThreeDsStatus:     int32(ext.ThreeDsStatus),
		Eci:               ext.Eci,
		DsTransId:         ext.DsTransId,
		AcsTransId:        ext.AcsTransId,
		AuthorizedAmount:  ext.AuthorizedAmount.String(),
		CapturedAmount:    ext.CapturedAmount.String(),
		CaptureStatus:     int32(ext.CaptureStatus),
		CapturedAt:        capturedAt,
		VoidedAt:          voidedAt,
	}
}

// cardExtPatch 描述对 t_payin_card_ext 执行幂等增量合并更新的字段集合。
type cardExtPatch struct {
	CardBin           string
	CardFingerprint   string
	BillingDescriptor string
	Meta              *chpb.PayinCardMeta
	AuthorizedAmount  *decimal.Decimal
	CapturedAmount    *decimal.Decimal
	CaptureStatus     *int64
	CapturedAt        *time.Time
	VoidedAt          *time.Time
}

// upsertPayinCardExt 幂等落库或增量合并国际卡扩展记录，严守 6 位 BIN 截断与零明文 PAN/CVV 红线。
func upsertPayinCardExt(ctx context.Context, svcCtx *svc.ServiceContext, order *model.TPayinOrder, patch cardExtPatch) *model.TPayinCardExt {
	if svcCtx == nil || svcCtx.CardExtModel == nil || order == nil {
		return nil
	}
	existing, err := svcCtx.CardExtModel.FindOneByOrderNo(ctx, order.OrderNo)
	isNew := false
	if err != nil {
		if !errors.Is(err, model.ErrNotFound) {
			logx.WithContext(ctx).Errorf("query t_payin_card_ext failed order_no=%s: %v", order.OrderNo, err)
			return nil
		}
		isNew = true
		existing = &model.TPayinCardExt{
			OrderNo:          order.OrderNo,
			MerchantId:       order.MerchantId,
			AuthorizedAmount: decimal.Zero,
			CapturedAmount:   decimal.Zero,
			CaptureStatus:    CardCaptureStatusNone,
		}
	}

	if v := mask.TruncateCardBIN(patch.CardBin); v != "" {
		existing.CardBin = v
	}
	if v := strings.TrimSpace(patch.CardFingerprint); v != "" {
		existing.CardFingerprint = truncateStr(v, 128)
	}
	if v := strings.TrimSpace(patch.BillingDescriptor); v != "" {
		existing.BillingDescriptor = truncateStr(v, 64)
	}
	if m := patch.Meta; m != nil {
		if v := strings.ToUpper(strings.TrimSpace(m.CardScheme)); v != "" {
			existing.CardScheme = truncateStr(v, 32)
		}
		if v := strings.ToUpper(strings.TrimSpace(m.CardType)); v != "" {
			existing.CardType = truncateStr(v, 16)
		}
		if v := mask.TruncateCardBIN(m.CardBin); v != "" {
			existing.CardBin = v
		}
		if v := strings.TrimSpace(m.CardLast4); len(v) >= 4 {
			existing.CardLast4 = v[len(v)-4:]
		}
		if v := strings.TrimSpace(m.CardFingerprint); v != "" {
			existing.CardFingerprint = truncateStr(v, 128)
		}
		if v := strings.TrimSpace(m.NetworkToken); v != "" {
			existing.NetworkToken = truncateStr(v, 128)
		}
		if v := strings.TrimSpace(m.CardExpMonth); v != "" {
			existing.CardExpMonth = truncateStr(v, 2)
		}
		if v := strings.TrimSpace(m.CardExpYear); v != "" {
			existing.CardExpYear = truncateStr(v, 4)
		}
		if v := strings.TrimSpace(m.CardHolderName); v != "" {
			existing.CardHolderName = truncateStr(v, 128)
		}
		if v := strings.ToUpper(strings.TrimSpace(m.IssuerCountry)); v != "" {
			existing.IssuerCountry = truncateStr(v, 2)
		}
		if m.IsCommercial {
			existing.IsCommercial = 1
		}
		if v := strings.TrimSpace(m.BillingDescriptor); v != "" {
			existing.BillingDescriptor = truncateStr(v, 64)
		}
		if v := strings.TrimSpace(m.AuthCode); v != "" {
			existing.AuthCode = truncateStr(v, 64)
		}
		if v := strings.TrimSpace(m.Arn); v != "" {
			existing.Arn = truncateStr(v, 64)
		}
		if v := strings.TrimSpace(m.Rrn); v != "" {
			existing.Rrn = truncateStr(v, 64)
		}
		if v := strings.TrimSpace(m.ThreeDsVersion); v != "" {
			existing.ThreeDsVersion = truncateStr(v, 16)
		}
		if m.ThreeDsStatus > 0 {
			existing.ThreeDsStatus = int64(m.ThreeDsStatus)
		}
		if v := strings.TrimSpace(m.Eci); v != "" {
			existing.Eci = truncateStr(v, 8)
		}
		if v := strings.TrimSpace(m.Cavv); v != "" {
			existing.Cavv = truncateStr(v, 128)
		}
		if v := strings.TrimSpace(m.DsTransId); v != "" {
			existing.DsTransId = truncateStr(v, 64)
		}
		if v := strings.TrimSpace(m.AcsTransId); v != "" {
			existing.AcsTransId = truncateStr(v, 64)
		}
	}
	if patch.AuthorizedAmount != nil {
		existing.AuthorizedAmount = *patch.AuthorizedAmount
	}
	if patch.CapturedAmount != nil {
		existing.CapturedAmount = *patch.CapturedAmount
	}
	if patch.CaptureStatus != nil {
		existing.CaptureStatus = *patch.CaptureStatus
	}
	if patch.CapturedAt != nil {
		existing.CapturedAt = sql.NullTime{Time: patch.CapturedAt.UTC(), Valid: true}
	}
	if patch.VoidedAt != nil {
		existing.VoidedAt = sql.NullTime{Time: patch.VoidedAt.UTC(), Valid: true}
	}

	if isNew {
		res, insErr := svcCtx.CardExtModel.Insert(ctx, existing)
		if insErr != nil {
			// 并发重入兜底：若已插入则回查并尝试更新
			if dup, dupErr := svcCtx.CardExtModel.FindOneByOrderNo(ctx, order.OrderNo); dupErr == nil && dup != nil {
				existing.Id = dup.Id
				_ = svcCtx.CardExtModel.Update(ctx, existing)
				return existing
			}
			logx.WithContext(ctx).Errorf("insert t_payin_card_ext failed order_no=%s: %v", order.OrderNo, insErr)
			return nil
		}
		if id, idErr := res.LastInsertId(); idErr == nil {
			existing.Id = id
		}
		return existing
	}

	if updErr := svcCtx.CardExtModel.Update(ctx, existing); updErr != nil {
		logx.WithContext(ctx).Errorf("update t_payin_card_ext failed order_no=%s: %v", order.OrderNo, updErr)
	}
	return existing
}
