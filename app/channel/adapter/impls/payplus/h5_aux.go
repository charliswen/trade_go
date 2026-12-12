package payplus

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"trade_go/app/channel/adapter"
	"trade_go/pkg/mask"
)

// CardValidateRequest 封装 PayPlus 卡有效性预校验接口（POST /rest/v2/cards/validate）请求参数。
type CardValidateRequest struct {
	CardNumber string // 持卡人卡号（纯数字 6-20 位，仅瞬时透传严禁落库）
	CardValid  string // 卡有效期（MM/YYYY）
	Currency   string // 币种（如 USD）
	Country    string // 两位国家码（如 US）
}

// CardValidateResponse 封装 PayPlus 卡有效性预校验响应。
type CardValidateResponse struct {
	ValidStatus string                   // VALID / NOT_ELIGIBLE / INVALID
	Error       *adapter.NormalizedError // 限流（4002007）或接口失败时填充
	Transport   adapter.TransportMeta
}

// H5AuditConfirmRequest 封装 PayPlus H5 商户审核确认接口（POST /rest/v2/h5/order/audit/confirm）请求参数。
type H5AuditConfirmRequest struct {
	ChannelOrderNo string // 平台订单号 transaction_id
	ReferenceID    string // 商户参考号 / H5 Token
	Approved       bool   // true=1（通过），false=0（拒绝）
	AuditComment   string // 审核备注（通过与拒绝均必填）
}

// H5BeneficiaryQueryRequest 封装 PayPlus 查询 H5 受益人接口（POST /rest/v2/h5/beneficiaries/query）请求参数。
type H5BeneficiaryQueryRequest struct {
	BeneficiaryID string // 受益人 ID（与 PayeeID 二选一）
	PayeeID       string // 商户用户 ID（与 BeneficiaryID 二选一）
	PayType       string // 提现方式（CREDIT_CARD / PAYPAL / APPLE_PAY）
}

// H5BeneficiaryInfo 封装 PayPlus H5 受益人脱敏信息查询结果。
type H5BeneficiaryInfo struct {
	Found         bool
	BeneficiaryID string
	PayeeID       string
	PayType       string
	Country       string
	Email         string
	Phone         string
	FirstName     string
	LastName      string
	CardMasked    string
	CardValid     string
	PayPalEmail   string
	Transport     adapter.TransportMeta
}

// ValidateCard 调用 PayPlus 卡有效性预校验接口（POST /rest/v2/cards/validate），在发起借记卡出款前核验卡片出款资格。
func (a *Adapter) ValidateCard(ctx context.Context, cred adapter.AccountCredentials, req CardValidateRequest) (*CardValidateResponse, error) {
	cardNo := cleanDigits(req.CardNumber)
	if len(cardNo) < 6 || len(cardNo) > 20 || strings.TrimSpace(req.CardValid) == "" {
		return nil, fmt.Errorf("%w: valid card_number and card_valid (MM/YYYY) are required", adapter.ErrInvalidRequest)
	}
	cfg, err := ParseConfig(cred)
	if err != nil {
		return nil, err
	}
	args := map[string]any{
		"timestamp":   a.nowUTC().UnixMilli(),
		"card_number": cardNo,
		"card_valid":  strings.TrimSpace(req.CardValid),
		"currency":    firstNonEmpty(strings.ToUpper(strings.TrimSpace(req.Currency)), "USD"),
		"country":     firstNonEmpty(strings.ToUpper(strings.TrimSpace(req.Country)), "US"),
	}
	res, callErr := a.doPayoutRequest(ctx, cred, cfg, "/rest/v2/cards/validate", args, false)
	if callErr != nil {
		return nil, callErr
	}
	if res.Uncertain || res.Code != 200 {
		return &CardValidateResponse{
			ValidStatus: "INVALID",
			Error:       normalizePayoutError(res.Code, "", res.Message),
			Transport:   res.Transport,
		}, nil
	}
	return &CardValidateResponse{
		ValidStatus: strings.ToUpper(strFromAny(res.DataMap["valid_status"])),
		Transport:   res.Transport,
	}, nil
}

// AuditConfirmH5Order 调用 PayPlus H5 商户审核确认接口（POST /rest/v2/h5/order/audit/confirm），
// 当通道产品开启审核确认机制时，由商户主动通知平台放行（audit_result=1）或拒绝（audit_result=0）。
func (a *Adapter) AuditConfirmH5Order(ctx context.Context, cred adapter.AccountCredentials, req H5AuditConfirmRequest) (*adapter.TransportMeta, error) {
	if strings.TrimSpace(req.ChannelOrderNo) == "" || strings.TrimSpace(req.ReferenceID) == "" {
		return nil, fmt.Errorf("%w: transaction_id and reference_id are required", adapter.ErrInvalidRequest)
	}
	cfg, err := ParseConfig(cred)
	if err != nil {
		return nil, err
	}
	auditResult := 0
	defaultComment := "merchant audit rejected"
	if req.Approved {
		auditResult = 1
		defaultComment = "merchant audit passed"
	}
	args := map[string]any{
		"transaction_id": strings.TrimSpace(req.ChannelOrderNo),
		"reference_id":   strings.TrimSpace(req.ReferenceID),
		"audit_result":   auditResult,
		"audit_comment":  firstNonEmpty(req.AuditComment, defaultComment),
		"timestamp":      a.nowUTC().UnixMilli(),
	}
	res, callErr := a.doPayoutRequest(ctx, cred, cfg, "/rest/v2/h5/order/audit/confirm", args, false)
	if callErr != nil {
		return nil, callErr
	}
	if res.Uncertain || res.Code != 200 {
		return &res.Transport, fmt.Errorf("payplus h5 audit confirm failed: code=%d msg=%s", res.Code, res.Message)
	}
	return &res.Transport, nil
}

// QueryH5Beneficiary 调用 PayPlus 查询 H5 受益人接口（POST /rest/v2/h5/beneficiaries/query）获取用户在 H5 保存的脱敏收款资料。
func (a *Adapter) QueryH5Beneficiary(ctx context.Context, cred adapter.AccountCredentials, req H5BeneficiaryQueryRequest) (*H5BeneficiaryInfo, error) {
	if strings.TrimSpace(req.BeneficiaryID) == "" && strings.TrimSpace(req.PayeeID) == "" {
		return nil, fmt.Errorf("%w: beneficiary_id or payee_id is required", adapter.ErrInvalidRequest)
	}
	payType := strings.ToUpper(strings.TrimSpace(req.PayType))
	if payType == "" {
		return nil, fmt.Errorf("%w: pay_type is required", adapter.ErrInvalidRequest)
	}
	cfg, err := ParseConfig(cred)
	if err != nil {
		return nil, err
	}
	args := map[string]any{
		"pay_type":  payType,
		"timestamp": a.nowUTC().UnixMilli(),
	}
	if bid := strings.TrimSpace(req.BeneficiaryID); bid != "" {
		if n, parseErr := strconv.ParseInt(bid, 10, 64); parseErr == nil {
			args["beneficiary_id"] = n
		} else {
			args["beneficiary_id"] = bid
		}
	}
	if pid := strings.TrimSpace(req.PayeeID); pid != "" {
		args["payee_id"] = pid
	}

	res, callErr := a.doPayoutRequest(ctx, cred, cfg, "/rest/v2/h5/beneficiaries/query", args, false)
	if callErr != nil {
		return nil, callErr
	}
	if res.Uncertain || res.Code != 200 {
		return nil, fmt.Errorf("payplus query h5 beneficiary failed: code=%d msg=%s", res.Code, res.Message)
	}
	if len(res.DataMap) == 0 {
		return &H5BeneficiaryInfo{Found: false, Transport: res.Transport}, nil
	}
	return &H5BeneficiaryInfo{
		Found:         true,
		BeneficiaryID: strFromAny(res.DataMap["beneficiary_id"]),
		PayeeID:       strFromAny(res.DataMap["payee_id"]),
		PayType:       strFromAny(res.DataMap["pay_type"]),
		Country:       strFromAny(res.DataMap["country"]),
		Email:         strFromAny(res.DataMap["email"]),
		Phone:         strFromAny(res.DataMap["phone"]),
		FirstName:     strFromAny(res.DataMap["first_name"]),
		LastName:      strFromAny(res.DataMap["last_name"]),
		// PCI DSS 6+4 兜底强制截断，避免受益人查询透传超长卡前缀或明文 PAN
		CardMasked:    mask.SanitizeCardMasked(strFromAny(res.DataMap["card_number"])),
		CardValid:     strFromAny(res.DataMap["card_valid"]),
		PayPalEmail:   strFromAny(res.DataMap["paypal_email"]),
		Transport:     res.Transport,
	}, nil
}

// sanitizeRefundReason 按 PayPlus 官方退款原因字符集规则（仅允许英文字母、数字、空格、- & , . 且长度 1~255）清洗原因文案。
func sanitizeRefundReason(reason string) string {
	var b strings.Builder
	for _, r := range strings.TrimSpace(reason) {
		isAlphaNum := (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9')
		if isAlphaNum || r == ' ' || r == '-' || r == '&' || r == ',' || r == '.' {
			b.WriteRune(r)
			if b.Len() >= 255 {
				break
			}
		}
	}
	cleaned := strings.TrimSpace(b.String())
	if cleaned == "" {
		return "Customer requested refund"
	}
	return cleaned
}

func splitOptionalName(full string) (string, string) {
	parts := strings.Fields(strings.TrimSpace(full))
	if len(parts) == 0 {
		return "", ""
	}
	if len(parts) == 1 {
		return parts[0], ""
	}
	return strings.Join(parts[:len(parts)-1], " "), parts[len(parts)-1]
}

// stripDialCode 在已提供独立区号（area_code）时去除手机号前缀重复的国家区号，避免拼出 "+1-1415..."。
func stripDialCode(digits, areaCode string) string {
	if areaCode != "" && strings.HasPrefix(digits, areaCode) && len(digits)-len(areaCode) >= 7 {
		return strings.TrimPrefix(digits, areaCode)
	}
	return digits
}

// formatH5Phone 将手机号归一化为 PayPlus H5 要求的 "+[area_code]-[phone_number]" 格式。
func formatH5Phone(phone, country string) string {
	raw := strings.TrimSpace(phone)
	if raw == "" {
		return ""
	}
	if strings.HasPrefix(raw, "+") && strings.Contains(raw, "-") {
		return raw
	}
	digits := cleanDigits(raw)
	if len(digits) < 5 {
		return ""
	}
	areaCode := areaCodeByCountry(country)
	return "+" + areaCode + "-" + stripDialCode(digits, areaCode)
}

func parseStringSlice(v any) []string {
	if v == nil {
		return nil
	}
	switch t := v.(type) {
	case []string:
		out := make([]string, 0, len(t))
		for _, s := range t {
			if trimmed := strings.TrimSpace(s); trimmed != "" {
				out = append(out, trimmed)
			}
		}
		return out
	case []any:
		out := make([]string, 0, len(t))
		for _, item := range t {
			if trimmed := strFromAny(item); trimmed != "" {
				out = append(out, trimmed)
			}
		}
		return out
	case string:
		parts := strings.Split(t, ",")
		out := make([]string, 0, len(parts))
		for _, s := range parts {
			if trimmed := strings.TrimSpace(s); trimmed != "" {
				out = append(out, trimmed)
			}
		}
		return out
	default:
		return nil
	}
}

func parseUTCTime(s string) (time.Time, bool) {
	trimmed := strings.TrimSpace(s)
	if trimmed == "" {
		return time.Time{}, false
	}
	for _, layout := range []string{time.RFC3339, "2006-01-02 15:04:05"} {
		if t, err := time.Parse(layout, trimmed); err == nil {
			return t.UTC(), true
		}
	}
	return time.Time{}, false
}
