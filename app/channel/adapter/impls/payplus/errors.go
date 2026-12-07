package payplus

import (
	"strconv"
	"strings"

	"github.com/charliswen/trade_go/app/channel/adapter"
)

// isUncertainPayPlusCode 判断 PayPlus 业务响应码是否属于系统/服务异常（不可判定交易已失败）。
// 注意：PayPlus 明确业务错误码多为 6~7 位整数（如 2004xxx / 4001xxx / 4002xxx / 4003xxx），
// 不能粗暴按 code >= 500 一刀切，否则会把参数/风控/余额不足等明确拒绝误判为 UNKNOWN。
func isUncertainPayPlusCode(code int) bool {
	if code == 0 || (code >= 500 && code < 600) {
		return true
	}
	switch code {
	case 1001500, // 通用服务异常 / 订单取消异常
		5001001, // System Business error
		5001002: // System Framework error
		return true
	default:
		return false
	}
}

// normalizePayinError 依据 PayPlus 官方代收错误码表将业务响应码或失败码归一化为平台标准错误。
func normalizePayinError(code int, rawCode, rawMsg string) *adapter.NormalizedError {
	codeStr := strings.TrimSpace(rawCode)
	if codeStr == "" && code != 0 {
		codeStr = strconv.Itoa(code)
	}
	lookup := codeStr
	if lookup == "" {
		lookup = "UNKNOWN"
	}

	switch lookup {
	case "1001500", "2005106", "2005108":
		return &adapter.NormalizedError{
			StdCode:       "CHANNEL_UNAVAILABLE",
			Category:      adapter.ErrCategoryChannel,
			IsFinalFail:   false,
			AllowFailover: true,
			RawCode:       lookup,
			RawMessage:    firstNonEmpty(rawMsg, "payplus service error or timeout"),
		}
	case "2004006", "2004008":
		return &adapter.NormalizedError{
			StdCode:       "CHANNEL_AUTH_FAILED",
			Category:      adapter.ErrCategoryAuth,
			IsFinalFail:   true,
			AllowFailover: true,
			RawCode:       lookup,
			RawMessage:    firstNonEmpty(rawMsg, "invalid payplus credentials or signature"),
		}
	case "2004001", "2004002", "2004003", "2004004", "2004007", "2004009", "2004010", "2005002", "2005003", "2005004", "2005005":
		return &adapter.NormalizedError{
			StdCode:       "INVALID_PARAM",
			Category:      adapter.ErrCategoryParam,
			IsFinalFail:   true,
			AllowFailover: true,
			RawCode:       lookup,
			RawMessage:    firstNonEmpty(rawMsg, "invalid payplus payment parameter"),
		}
	case "2005006":
		return &adapter.NormalizedError{
			StdCode:       "DUPLICATE_ORDER",
			Category:      adapter.ErrCategoryParam,
			IsFinalFail:   true,
			AllowFailover: false,
			RawCode:       lookup,
			RawMessage:    firstNonEmpty(rawMsg, "duplicate payment submission"),
		}
	case "2005102":
		return &adapter.NormalizedError{
			StdCode:       "INSUFFICIENT_FUNDS",
			Category:      adapter.ErrCategoryUser,
			IsFinalFail:   true,
			AllowFailover: false,
			RawCode:       lookup,
			RawMessage:    firstNonEmpty(rawMsg, "insufficient card balance"),
		}
	case "2005103", "2005105", "2005107":
		return &adapter.NormalizedError{
			StdCode:       "INVALID_CARD",
			Category:      adapter.ErrCategoryUser,
			IsFinalFail:   true,
			AllowFailover: false,
			RawCode:       lookup,
			RawMessage:    firstNonEmpty(rawMsg, "invalid card or card details"),
		}
	case "2005104":
		return &adapter.NormalizedError{
			StdCode:       "THREEDS_FAILED",
			Category:      adapter.ErrCategoryUser,
			IsFinalFail:   true,
			AllowFailover: false,
			RawCode:       lookup,
			RawMessage:    firstNonEmpty(rawMsg, "3DS authentication failed"),
		}
	case "2005109":
		return &adapter.NormalizedError{
			StdCode:       "CARD_LIMIT_EXCEEDED",
			Category:      adapter.ErrCategoryUser,
			IsFinalFail:   true,
			AllowFailover: false,
			RawCode:       lookup,
			RawMessage:    firstNonEmpty(rawMsg, "card payment limit exceeded"),
		}
	case "2005110":
		return &adapter.NormalizedError{
			StdCode:       "CARD_UNAUTHORIZED",
			Category:      adapter.ErrCategoryUser,
			IsFinalFail:   true,
			AllowFailover: false,
			RawCode:       lookup,
			RawMessage:    firstNonEmpty(rawMsg, "card not authorized"),
		}
	case "2005111":
		return &adapter.NormalizedError{
			StdCode:       "RISK_REJECTED",
			Category:      adapter.ErrCategoryRisk,
			IsFinalFail:   true,
			AllowFailover: false,
			RawCode:       lookup,
			RawMessage:    firstNonEmpty(rawMsg, "blocked by channel risk control"),
		}
	case "2005101":
		return &adapter.NormalizedError{
			StdCode:       "PAYMENT_DECLINED",
			Category:      adapter.ErrCategoryUser,
			IsFinalFail:   true,
			AllowFailover: false,
			RawCode:       lookup,
			RawMessage:    firstNonEmpty(rawMsg, "transaction declined"),
		}
	case "200508":
		return &adapter.NormalizedError{
			StdCode:       "ORDER_NOT_FOUND",
			Category:      adapter.ErrCategoryParam,
			IsFinalFail:   true,
			AllowFailover: false,
			RawCode:       lookup,
			RawMessage:    firstNonEmpty(rawMsg, "order not found"),
		}
	case "2004021", "2004023", "2004024", "2004025":
		return &adapter.NormalizedError{
			StdCode:       "REFUND_REJECTED",
			Category:      adapter.ErrCategoryParam,
			IsFinalFail:   true,
			AllowFailover: false,
			RawCode:       lookup,
			RawMessage:    firstNonEmpty(rawMsg, "refund request rejected"),
		}
	default:
		return &adapter.NormalizedError{
			StdCode:       "CHANNEL_REJECTED",
			Category:      adapter.ErrCategoryChannel,
			IsFinalFail:   true,
			AllowFailover: true,
			RawCode:       lookup,
			RawMessage:    firstNonEmpty(rawMsg, "payplus payin rejected"),
		}
	}
}

// normalizePayoutError 依据 PayPlus 官方代付错误码表归一化代付响应错误。
func normalizePayoutError(code int, rawCode, rawMsg string) *adapter.NormalizedError {
	codeStr := strings.TrimSpace(rawCode)
	if codeStr == "" && code != 0 {
		codeStr = strconv.Itoa(code)
	}
	lookup := codeStr
	if lookup == "" {
		lookup = "UNKNOWN"
	}

	switch lookup {
	case "4001001":
		return &adapter.NormalizedError{
			StdCode:     "INVALID_PARAM",
			Category:    adapter.ErrCategoryParam,
			IsFinalFail: true,
			RawCode:     lookup,
			RawMessage:  firstNonEmpty(rawMsg, "invalid parameter"),
		}
	case "4002001", "4002002", "4002003":
		return &adapter.NormalizedError{
			StdCode:     "BENEFICIARY_ERROR",
			Category:    adapter.ErrCategoryParam,
			IsFinalFail: true,
			RawCode:     lookup,
			RawMessage:  firstNonEmpty(rawMsg, "beneficiary operation failed"),
		}
	case "4002007":
		return &adapter.NormalizedError{
			StdCode:     "CHANNEL_RATE_LIMITED",
			Category:    adapter.ErrCategoryChannel,
			IsFinalFail: false,
			RawCode:     lookup,
			RawMessage:  firstNonEmpty(rawMsg, "too many requests"),
		}
	case "4003001":
		return &adapter.NormalizedError{
			StdCode:     "CHANNEL_AUTH_FAILED",
			Category:    adapter.ErrCategoryAuth,
			IsFinalFail: true,
			RawCode:     lookup,
			RawMessage:  firstNonEmpty(rawMsg, "no permission: check signature or ip whitelist"),
		}
	case "1001500", "5001001", "5001002":
		return &adapter.NormalizedError{
			StdCode:     "CHANNEL_UNAVAILABLE",
			Category:    adapter.ErrCategoryChannel,
			IsFinalFail: false,
			RawCode:     lookup,
			RawMessage:  firstNonEmpty(rawMsg, "payplus payout system error"),
		}
	default:
		return &adapter.NormalizedError{
			StdCode:     "PAYOUT_REJECTED",
			Category:    adapter.ErrCategoryChannel,
			IsFinalFail: true,
			RawCode:     lookup,
			RawMessage:  firstNonEmpty(rawMsg, "payplus payout rejected"),
		}
	}
}
