package dispatcher

import "strings"

// 商户异步回调业务类型常量（提现目前无需回调通知，仅开放代收/售后与代付）。
const (
	BizTypePayin      int32 = 1 // 代收订单
	BizTypePayout     int32 = 2 // 代付订单
	BizTypeRefund     int32 = 3 // 代收退款
	BizTypePreDispute int32 = 4 // 代收预拒付
	BizTypeDispute    int32 = 5 // 代收正式拒付
)

// 物理分表所属业务域标识（对应 t_notify_payin_* 与 t_notify_payout_*）。
const (
	BizDomainPayin  = "payin"
	BizDomainPayout = "payout"
)

// ResolveDomainByBizType 将业务类型映射到物理分表域；非受支持类型（如提现）返回 false。
func ResolveDomainByBizType(bizType int32) (string, bool) {
	switch bizType {
	case BizTypePayin, BizTypeRefund, BizTypePreDispute, BizTypeDispute:
		return BizDomainPayin, true
	case BizTypePayout:
		return BizDomainPayout, true
	default:
		return "", false
	}
}

// NormalizeBizDomain 标准化前端传入的域标识（仅接受 "payin" / "payout"，其余返回空串）。
func NormalizeBizDomain(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case BizDomainPayin:
		return BizDomainPayin
	case BizDomainPayout:
		return BizDomainPayout
	default:
		return ""
	}
}

// InferDomainFromRef 根据通知单号前缀（NI/NO）或业务单号前缀（PI/RF/PD/CB/PO）快速推断分表域，
// 无法唯一推断（如历史 NT 前缀或空条件）时返回空串，由查询层联合两表检索。
func InferDomainFromRef(notifyNo, orderNo string) string {
	n := strings.ToUpper(strings.TrimSpace(notifyNo))
	if strings.HasPrefix(n, "NI") {
		return BizDomainPayin
	}
	if strings.HasPrefix(n, "NO") {
		return BizDomainPayout
	}
	o := strings.ToUpper(strings.TrimSpace(orderNo))
	switch {
	case strings.HasPrefix(o, "PI"), strings.HasPrefix(o, "RF"), strings.HasPrefix(o, "PD"), strings.HasPrefix(o, "CB"):
		return BizDomainPayin
	case strings.HasPrefix(o, "PO"):
		return BizDomainPayout
	default:
		return ""
	}
}
