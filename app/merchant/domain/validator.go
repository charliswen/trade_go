// Package domain 提供商户领域的纯逻辑校验、格式归一化、随机凭证生成与集合差集计算，
// 不包含数据库或网络 I/O，便于在离线测试环境下完整覆盖边界条件。
package domain

import (
	"crypto/rand"
	"errors"
	"fmt"
	"math/big"
	"regexp"
	"strings"

	"github.com/charliswen/trade_go/pkg/crypto"
	"github.com/charliswen/trade_go/pkg/payutil"
)

var (
	merchantNoPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{3,31}$`)
	groupCodePattern  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{1,63}$`)
	appNoPattern      = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{3,63}$`)
	mccPattern        = regexp.MustCompile(`^[0-9]{4}$`)
	currencyPattern   = regexp.MustCompile(`^[A-Z0-9]{3,16}$`)
)

const (
	// 去除易混淆字符（0/O/1/l/I），避免人工抄录或核对初始密码时出错。
	passwordUpperChars = "ABCDEFGHJKLMNPQRSTUVWXYZ"
	passwordLowerChars = "abcdefghijkmnpqrstuvwxyz"
	passwordDigitChars = "23456789"
	passwordAllChars   = passwordUpperChars + passwordLowerChars + passwordDigitChars
)

// ValidateMerchantNo 校验商户号格式（去除首尾空白后长度 4~32 位，首字符为字母或数字，仅含字母/数字/下划线/短横线）。
func ValidateMerchantNo(no string) error {
	trimmed := strings.TrimSpace(no)
	if trimmed == "" {
		return errors.New("merchant_no is required")
	}
	if !merchantNoPattern.MatchString(trimmed) {
		return errors.New("merchant_no must be 4-32 chars starting with alphanumeric and containing only [A-Za-z0-9_-]")
	}
	return nil
}

// ValidateGroupCode 校验商户分组编码格式（去除首尾空白后长度 2~64 位，首字符为字母或数字，仅含字母/数字/下划线/短横线）。
func ValidateGroupCode(code string) error {
	trimmed := strings.TrimSpace(code)
	if trimmed == "" {
		return errors.New("group_code is required")
	}
	if !groupCodePattern.MatchString(trimmed) {
		return errors.New("group_code must be 2-64 chars starting with alphanumeric and containing only [A-Za-z0-9_-]")
	}
	return nil
}

// ValidateAppNo 校验应用/站点编号格式（去除首尾空白后长度 4~64 位，首字符为字母或数字，仅含字母/数字/下划线/短横线）。
func ValidateAppNo(appNo string) error {
	trimmed := strings.TrimSpace(appNo)
	if trimmed == "" {
		return errors.New("app_no is required")
	}
	if !appNoPattern.MatchString(trimmed) {
		return errors.New("app_no must be 4-64 chars starting with alphanumeric and containing only [A-Za-z0-9_-]")
	}
	return nil
}

// GenerateAppNo 使用密码学安全随机数生成形如 "APP1A2B3C4D5E6F" 的 15 位应用编号。
func GenerateAppNo() (string, error) {
	suffix, err := crypto.RandomHex(6)
	if err != nil {
		return "", fmt.Errorf("domain: generate app_no: %w", err)
	}
	return "APP" + strings.ToUpper(suffix), nil
}

// ValidateMCC 校验 4 位行业分类代码（允许为空串表示回退商户 KYB 的 MCC）。
func ValidateMCC(mcc string) error {
	trimmed := strings.TrimSpace(mcc)
	if trimmed == "" {
		return nil
	}
	if !mccPattern.MatchString(trimmed) {
		return errors.New("mcc must be empty or 4 digits")
	}
	return nil
}

// GenerateMerchantNo 使用密码学安全随机数生成形如 "M12345678" 的 9 位商户号。
func GenerateMerchantNo() (string, error) {
	var buf [9]byte
	buf[0] = 'M'
	// 首位数字取 1..9，保持与历史 M+8位数字编码习惯一致。
	firstDigit, err := randInt(9)
	if err != nil {
		return "", fmt.Errorf("domain: generate merchant_no first digit: %w", err)
	}
	buf[1] = byte('1' + firstDigit)
	for i := 2; i < len(buf); i++ {
		d, err := randInt(10)
		if err != nil {
			return "", fmt.Errorf("domain: generate merchant_no digit: %w", err)
		}
		buf[i] = byte('0' + d)
	}
	return string(buf[:]), nil
}

// NormalizeAndValidateIPWhitelist 校验并归一化 IP/CIDR 白名单（支持逗号、分号、空格与换行分隔）。
func NormalizeAndValidateIPWhitelist(raw string) (string, error) {
	replaced := strings.NewReplacer(" ", ",", "\t", ",").Replace(raw)
	return payutil.NormalizeIPWhitelist(replaced)
}

// NormalizeCurrencies 对币种列表执行去空白、大写归一、保序去重，并校验格式（3~16 位大写字母或数字）。
func NormalizeCurrencies(list []string) ([]string, error) {
	if len(list) == 0 {
		return nil, nil
	}
	seen := make(map[string]struct{}, len(list))
	out := make([]string, 0, len(list))
	for _, raw := range list {
		ccy := strings.ToUpper(strings.TrimSpace(raw))
		if ccy == "" {
			continue
		}
		if !currencyPattern.MatchString(ccy) {
			return nil, fmt.Errorf("invalid currency code %q", raw)
		}
		if _, dup := seen[ccy]; dup {
			continue
		}
		seen[ccy] = struct{}{}
		out = append(out, ccy)
	}
	return out, nil
}

// NormalizeUniqueIDs 过滤 0 值并对 ID 切片保序去重。
func NormalizeUniqueIDs(ids []uint64) []uint64 {
	if len(ids) == 0 {
		return nil
	}
	seen := make(map[uint64]struct{}, len(ids))
	out := make([]uint64, 0, len(ids))
	for _, id := range ids {
		if id == 0 {
			continue
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out
}

// GenerateRandomPassword 使用密码学安全随机数生成指定长度（至少 8 位）的强随机密码，
// 保证至少包含 1 个大写字母、1 个小写字母和 1 个数字，并避免易混淆字符。
func GenerateRandomPassword(length int) (string, error) {
	if length < 8 {
		return "", fmt.Errorf("domain: password length must be at least 8, got %d", length)
	}
	buf := make([]byte, length)

	var err error
	if buf[0], err = pickRandomChar(passwordUpperChars); err != nil {
		return "", err
	}
	if buf[1], err = pickRandomChar(passwordLowerChars); err != nil {
		return "", err
	}
	if buf[2], err = pickRandomChar(passwordDigitChars); err != nil {
		return "", err
	}
	for i := 3; i < length; i++ {
		if buf[i], err = pickRandomChar(passwordAllChars); err != nil {
			return "", err
		}
	}
	// Fisher-Yates 洗牌打乱前 3 位固定字符类别的位置。
	for i := length - 1; i > 0; i-- {
		j, err := randInt(i + 1)
		if err != nil {
			return "", err
		}
		buf[i], buf[j] = buf[j], buf[i]
	}
	return string(buf), nil
}

// DiffStrings 计算字符串集合从 existing 到 desired 的增量新增与移除列表（各自保序去重）。
func DiffStrings(existing, desired []string) (toAdd, toRemove []string) {
	return diffSlice(existing, desired)
}

// DiffUint64s 计算 uint64 集合从 existing 到 desired 的增量新增与移除列表（各自保序去重）。
func DiffUint64s(existing, desired []uint64) (toAdd, toRemove []uint64) {
	return diffSlice(existing, desired)
}

func diffSlice[T comparable](existing, desired []T) (toAdd, toRemove []T) {
	existSet := make(map[T]struct{}, len(existing))
	for _, v := range existing {
		existSet[v] = struct{}{}
	}
	desireSet := make(map[T]struct{}, len(desired))
	for _, v := range desired {
		if _, dup := desireSet[v]; dup {
			continue
		}
		desireSet[v] = struct{}{}
		if _, ok := existSet[v]; !ok {
			toAdd = append(toAdd, v)
		}
	}
	seenRemove := make(map[T]struct{}, len(existing))
	for _, v := range existing {
		if _, dup := seenRemove[v]; dup {
			continue
		}
		if _, ok := desireSet[v]; !ok {
			seenRemove[v] = struct{}{}
			toRemove = append(toRemove, v)
		}
	}
	return toAdd, toRemove
}

func pickRandomChar(charset string) (byte, error) {
	idx, err := randInt(len(charset))
	if err != nil {
		return 0, fmt.Errorf("domain: pick random char: %w", err)
	}
	return charset[idx], nil
}

func randInt(max int) (int, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(int64(max)))
	if err != nil {
		return 0, err
	}
	return int(n.Int64()), nil
}
