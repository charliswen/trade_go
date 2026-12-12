// Package merchantdto 定义面向商户 OpenAPI（gateway）与商户自助门户（portal）的严格白名单出参结构。
// 遵循 PRD §2.9 商业机密隔离红线：严禁向商户暴露通道成本（channel_cost_fee）、平台净利润（platform_profit）、
// 代理分润（agent_commission）、渠道返利（channel_rebate）、通道编码/MID（channel_code/account_code）、
// 收费规则快照（fee_rule_snapshot）以及内部风控评分/决策（risk_score/risk_decision）。
package merchantdto

import (
	payinpb "trade_go/app/payin/rpc/pb"
	payoutpb "trade_go/app/payout/rpc/pb"
	"trade_go/pkg/mask"
)

// PayinOrder 商户侧可见的代收订单白名单视图。
type PayinOrder struct {
	OrderNo          string `json:"order_no"`
	MerchantOrderNo  string `json:"merchant_order_no"`
	MerchantNo       string `json:"merchant_no,omitempty"`
	AppID            uint64 `json:"app_id,omitempty"`
	MethodCode       string `json:"method_code"`
	TradeMode        int32  `json:"trade_mode,omitempty"`
	CountryCode      string `json:"country_code,omitempty"`
	Currency         string `json:"currency"`
	Amount           string `json:"amount"`
	ActualPaidAmount string `json:"actual_paid_amount,omitempty"`
	MerchantFee      string `json:"merchant_fee,omitempty"`
	SettleAmount     string `json:"settle_amount,omitempty"`
	RefundedAmount   string `json:"refunded_amount,omitempty"`
	DisputedAmount   string `json:"disputed_amount,omitempty"`
	Status           int32  `json:"status"`
	NotifyStatus     int32  `json:"notify_status"`
	PayURL           string `json:"pay_url,omitempty"`
	StdErrorCode     string `json:"std_error_code,omitempty"`
	FailReason       string `json:"fail_reason,omitempty"`
	NotifyURL        string `json:"notify_url,omitempty"`
	MemberID         string `json:"member_id,omitempty"`
	PaidAt           string `json:"paid_at,omitempty"`
	CreatedAt        string `json:"created_at,omitempty"`
}

// CreatePayinResp 商户侧代收下单白名单响应。
type CreatePayinResp struct {
	Order *PayinOrder `json:"order,omitempty"`
}

// GetPayinResp 商户侧代收查单白名单响应。
type GetPayinResp struct {
	Order *PayinOrder `json:"order,omitempty"`
}

// ListPayinResp 商户门户代收订单列表白名单响应。
type ListPayinResp struct {
	Total int64         `json:"total"`
	Items []*PayinOrder `json:"items"`
}

// PayinRefund 商户侧可见的代收退款白名单视图（严禁暴露通道编码与上游退款成本）。
type PayinRefund struct {
	RefundNo             string `json:"refund_no"`
	OrderNo              string `json:"order_no"`
	MerchantOrderNo      string `json:"merchant_order_no,omitempty"`
	MerchantRefundNo     string `json:"merchant_refund_no,omitempty"`
	Currency             string `json:"currency"`
	OrderAmount          string `json:"order_amount"`
	RefundAmount         string `json:"refund_amount"`
	RefundFee            string `json:"refund_fee,omitempty"`
	MerchantDeductAmount string `json:"merchant_deduct_amount,omitempty"`
	ReasonCode           int32  `json:"reason_code,omitempty"`
	ReasonDetail         string `json:"reason_detail,omitempty"`
	Status               int32  `json:"status"`
	DeductStatus         int32  `json:"deduct_status"`
	FailReason           string `json:"fail_reason,omitempty"`
	CompletedAt          string `json:"completed_at,omitempty"`
	CreatedAt            string `json:"created_at,omitempty"`
}

// CreateRefundResp 商户侧发起退款白名单响应。
type CreateRefundResp struct {
	RefundNo     string `json:"refund_no"`
	Status       int32  `json:"status"`
	DeductStatus int32  `json:"deduct_status"`
	RefundFee    string `json:"refund_fee,omitempty"`
}

// ListRefundResp 商户侧查询退款白名单响应。
type ListRefundResp struct {
	Total int64          `json:"total"`
	Items []*PayinRefund `json:"items"`
}

// ClosePayinResp 商户侧主动关单白名单响应。
type ClosePayinResp struct {
	Closed        bool  `json:"closed"`
	CurrentStatus int32 `json:"current_status"`
}

// CapturePayinResp 商户侧国际卡预授权请款白名单响应。
type CapturePayinResp struct {
	Captured       bool        `json:"captured"`
	CapturedAmount string      `json:"captured_amount"`
	Order          *PayinOrder `json:"order,omitempty"`
}

// VoidPayinResp 商户侧国际卡预授权撤销白名单响应。
type VoidPayinResp struct {
	Voided bool        `json:"voided"`
	Order  *PayinOrder `json:"order,omitempty"`
}

// CheckoutSessionResp 托管收银台只读最小白名单会话响应（严禁泄露商户配置/通道成本/风控信息）。
type CheckoutSessionResp struct {
	OrderNo           string `json:"order_no"`
	MerchantOrderNo   string `json:"merchant_order_no,omitempty"`
	MerchantNo        string `json:"merchant_no,omitempty"`
	Subject           string `json:"subject,omitempty"`
	MethodCode        string `json:"method_code"`
	CountryCode       string `json:"country_code,omitempty"`
	Currency          string `json:"currency"`
	Amount            string `json:"amount"`
	TradeMode         int32  `json:"trade_mode,omitempty"`
	Status            int32  `json:"status"`
	StatusName        string `json:"status_name"`
	HostedRedirectURL string `json:"hosted_redirect_url,omitempty"`
	ReturnURL         string `json:"return_url,omitempty"`
	IsSandbox         bool   `json:"is_sandbox,omitempty"`
	ExpiredAt         string `json:"expired_at,omitempty"`
	CreatedAt         string `json:"created_at,omitempty"`
	PaidAt            string `json:"paid_at,omitempty"`
	FailReason        string `json:"fail_reason,omitempty"`
}

// PayoutOrder 商户侧可见的代付订单白名单视图。
type PayoutOrder struct {
	OrderNo             string `json:"order_no"`
	MerchantOrderNo     string `json:"merchant_order_no"`
	MerchantNo          string `json:"merchant_no,omitempty"`
	AppID               uint64 `json:"app_id,omitempty"`
	MethodCode          string `json:"method_code"`
	CountryCode         string `json:"country_code,omitempty"`
	Currency            string `json:"currency"`
	DeductMode          int32  `json:"deduct_mode,omitempty"`
	ApplyAmount         string `json:"apply_amount"`
	SuccessAmount       string `json:"success_amount,omitempty"`
	FailedAmount        string `json:"failed_amount,omitempty"`
	RefundedAmount      string `json:"refunded_amount,omitempty"`
	PendingRefundAmount string `json:"pending_refund_amount,omitempty"`
	MerchantFee         string `json:"merchant_fee,omitempty"`
	ActualDeductAmount  string `json:"actual_deduct_amount,omitempty"`
	PayeeReceiveAmount  string `json:"payee_receive_amount,omitempty"`
	Status              int32  `json:"status"`
	NotifyStatus        int32  `json:"notify_status"`
	BankCode            string `json:"bank_code,omitempty"`
	PayeeAccount        string `json:"payee_account,omitempty"`
	PayeeName           string `json:"payee_name,omitempty"`
	DrawURL             string `json:"draw_url,omitempty"`
	StdErrorCode        string `json:"std_error_code,omitempty"`
	FailReason          string `json:"fail_reason,omitempty"`
	NotifyURL           string `json:"notify_url,omitempty"`
	MemberID            string `json:"member_id,omitempty"`
	CompletedAt         string `json:"completed_at,omitempty"`
	CreatedAt           string `json:"created_at,omitempty"`
}

// CreatePayoutResp 商户侧代付下单白名单响应。
type CreatePayoutResp struct {
	Order          *PayoutOrder `json:"order,omitempty"`
	RequireConfirm bool         `json:"require_confirm,omitempty"`
	ConfirmNo      string       `json:"confirm_no,omitempty"`
}

// GetPayoutResp 商户侧代付查单白名单响应。
type GetPayoutResp struct {
	Order *PayoutOrder `json:"order,omitempty"`
}

// ListPayoutResp 商户门户代付订单列表白名单响应。
type ListPayoutResp struct {
	Total int64          `json:"total"`
	Items []*PayoutOrder `json:"items"`
}

// FromPayinOrder 将内部 payinpb.PayinOrderInfo 按严格白名单裁剪为商户侧 DTO。
func FromPayinOrder(o *payinpb.PayinOrderInfo) *PayinOrder {
	if o == nil {
		return nil
	}
	return &PayinOrder{
		OrderNo:          o.OrderNo,
		MerchantOrderNo:  o.MerchantOrderNo,
		MerchantNo:       o.MerchantNo,
		AppID:            o.AppId,
		MethodCode:       o.MethodCode,
		TradeMode:        o.TradeMode,
		CountryCode:      o.CountryCode,
		Currency:         o.Currency,
		Amount:           o.Amount,
		ActualPaidAmount: o.ActualPaidAmount,
		MerchantFee:      o.MerchantFee,
		SettleAmount:     o.SettleAmount,
		RefundedAmount:   o.RefundedAmount,
		DisputedAmount:   o.DisputedAmount,
		Status:           o.Status,
		NotifyStatus:     o.NotifyStatus,
		PayURL:           o.PayUrl,
		StdErrorCode:     o.StdErrorCode,
		FailReason:       mask.SanitizeTextPAN(o.FailReason),
		NotifyURL:        o.NotifyUrl,
		MemberID:         o.MemberId,
		PaidAt:           o.PaidAt,
		CreatedAt:        o.CreatedAt,
	}
}

// FromPayinOrderList 批量裁剪代收订单列表为商户侧 DTO。
func FromPayinOrderList(total int64, items []*payinpb.PayinOrderInfo) *ListPayinResp {
	out := make([]*PayinOrder, 0, len(items))
	for _, it := range items {
		if dto := FromPayinOrder(it); dto != nil {
			out = append(out, dto)
		}
	}
	return &ListPayinResp{Total: total, Items: out}
}

// FromPayinRefund 将内部 payinpb.PayinRefundInfo 按严格白名单裁剪为商户侧退款 DTO。
func FromPayinRefund(r *payinpb.PayinRefundInfo) *PayinRefund {
	if r == nil {
		return nil
	}
	return &PayinRefund{
		RefundNo:             r.RefundNo,
		OrderNo:              r.OrderNo,
		MerchantOrderNo:      r.MerchantOrderNo,
		MerchantRefundNo:     r.MerchantRefundNo,
		Currency:             r.Currency,
		OrderAmount:          r.OrderAmount,
		RefundAmount:         r.RefundAmount,
		RefundFee:            r.RefundFee,
		MerchantDeductAmount: r.MerchantDeductAmount,
		ReasonCode:           r.ReasonCode,
		ReasonDetail:         r.ReasonDetail,
		Status:               r.Status,
		DeductStatus:         r.DeductStatus,
		FailReason:           mask.SanitizeTextPAN(r.FailReason),
		CompletedAt:          r.CompletedAt,
		CreatedAt:            r.CreatedAt,
	}
}

// FromPayinRefundList 批量裁剪代收退款列表为商户侧 DTO。
func FromPayinRefundList(total int64, items []*payinpb.PayinRefundInfo) *ListRefundResp {
	out := make([]*PayinRefund, 0, len(items))
	for _, it := range items {
		if dto := FromPayinRefund(it); dto != nil {
			out = append(out, dto)
		}
	}
	return &ListRefundResp{Total: total, Items: out}
}

// FromCheckoutSession 将收银台会话 Proto 转为最小白名单 JSON 响应。
func FromCheckoutSession(s *payinpb.GetCheckoutSessionResp) *CheckoutSessionResp {
	if s == nil {
		return nil
	}
	return &CheckoutSessionResp{
		OrderNo:           s.OrderNo,
		MerchantOrderNo:   s.MerchantOrderNo,
		MerchantNo:        s.MerchantNo,
		Subject:           s.Subject,
		MethodCode:        s.MethodCode,
		CountryCode:       s.CountryCode,
		Currency:          s.Currency,
		Amount:            s.Amount,
		TradeMode:         s.TradeMode,
		Status:            s.Status,
		StatusName:        s.StatusName,
		HostedRedirectURL: s.HostedRedirectUrl,
		ReturnURL:         s.ReturnUrl,
		IsSandbox:         s.IsSandbox,
		ExpiredAt:         s.ExpiredAt,
		CreatedAt:         s.CreatedAt,
		PaidAt:            s.PaidAt,
		FailReason:        mask.SanitizeTextPAN(s.FailReason),
	}
}

// FromPayoutOrder 将内部 payoutpb.PayoutOrderInfo 按严格白名单裁剪为商户侧 DTO，并对可能包含卡号的字段做 PCI 兜底脱敏。
func FromPayoutOrder(o *payoutpb.PayoutOrderInfo) *PayoutOrder {
	if o == nil {
		return nil
	}
	return &PayoutOrder{
		OrderNo:             o.OrderNo,
		MerchantOrderNo:     o.MerchantOrderNo,
		MerchantNo:          o.MerchantNo,
		AppID:               o.AppId,
		MethodCode:          o.MethodCode,
		CountryCode:         o.CountryCode,
		Currency:            o.Currency,
		DeductMode:          o.DeductMode,
		ApplyAmount:         o.ApplyAmount,
		SuccessAmount:       o.SuccessAmount,
		FailedAmount:        o.FailedAmount,
		RefundedAmount:      o.RefundedAmount,
		PendingRefundAmount: o.PendingRefundAmount,
		MerchantFee:         o.MerchantFee,
		ActualDeductAmount:  o.ActualDeductAmount,
		PayeeReceiveAmount:  o.PayeeReceiveAmount,
		Status:              o.Status,
		NotifyStatus:        o.NotifyStatus,
		BankCode:            o.BankCode,
		PayeeAccount:        mask.SanitizeTextPAN(o.PayeeAccount),
		PayeeName:           o.PayeeName,
		DrawURL:             o.DrawUrl,
		StdErrorCode:        o.StdErrorCode,
		FailReason:          mask.SanitizeTextPAN(o.FailReason),
		NotifyURL:           o.NotifyUrl,
		MemberID:            o.MemberId,
		CompletedAt:         o.CompletedAt,
		CreatedAt:           o.CreatedAt,
	}
}

// FromPayoutOrderList 批量裁剪代付订单列表为商户侧 DTO。
func FromPayoutOrderList(total int64, items []*payoutpb.PayoutOrderInfo) *ListPayoutResp {
	out := make([]*PayoutOrder, 0, len(items))
	for _, it := range items {
		if dto := FromPayoutOrder(it); dto != nil {
			out = append(out, dto)
		}
	}
	return &ListPayoutResp{Total: total, Items: out}
}
