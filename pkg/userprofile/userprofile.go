// Package userprofile 提供跨境收单与代付场景下的终端用户信息格式校验、按国家合规兜底生成、
// 主档案增量合并以及老商户代付收款账号兜底用户编号生成能力。
// 严守 PCI DSS 合规红线：严禁接收或落库任何明文银行卡号（PAN）或安全码（CVV）。
package userprofile

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"regexp"
	"strings"
	"unicode"
)

// Profile 表示可上传给上游支付通道的标准化终端用户基础资料（不含敏感卡要素）。
type Profile struct {
	FirstName   string `json:"first_name,omitempty"`
	LastName    string `json:"last_name,omitempty"`
	FullName    string `json:"full_name,omitempty"`
	Email       string `json:"email,omitempty"`
	Phone       string `json:"phone,omitempty"`
	CountryCode string `json:"country_code,omitempty"`
	State       string `json:"state,omitempty"`
	City        string `json:"city,omitempty"`
	Street1     string `json:"street1,omitempty"`
	PostalCode  string `json:"postal_code,omitempty"`
	Birthday    string `json:"birthday,omitempty"`
}

// NormalizeResult 返回校验与按国家自动补全后的合规资料及被平台补全的字段清单。
type NormalizeResult struct {
	Profile         Profile
	GeneratedFields []string
	HasGenerated    bool
}

type countryPreset struct {
	DialCode       string
	LocalDigitLen  int
	PhonePrefix    string
	PostalRegex    *regexp.Regexp
	States         []stateCityZip
	RequireTwoChar bool // 是否强制 2 位州/省缩写（如 US/CA/BR）
}

type stateCityZip struct {
	State  string
	City   string
	Zip    string
	Street string
}

var (
	emailRegex    = regexp.MustCompile(`^[A-Za-z0-9._%+\-]+@[A-Za-z0-9.\-]+\.[A-Za-z]{2,24}$`)
	countryRegex  = regexp.MustCompile(`^[A-Z]{2}$`)
	birthdayRegex = regexp.MustCompile(`^(19[4-9]\d|200[0-6])-(0[1-9]|1[0-2])-(0[1-9]|[12]\d|3[01])$`)
	usZipRegex    = regexp.MustCompile(`^\d{5}(-\d{4})?$`)
	brCepRegex    = regexp.MustCompile(`^\d{5}-?\d{3}$`)
	fiveDigitRe   = regexp.MustCompile(`^\d{5}$`)
	sixDigitRe    = regexp.MustCompile(`^\d{6}$`)
	fourDigitRe   = regexp.MustCompile(`^\d{4}$`)
	ukPostRegex   = regexp.MustCompile(`^[A-Z]{1,2}\d[A-Z\d]?\s?\d[A-Z]{2}$`)
	caPostRegex   = regexp.MustCompile(`^[A-Z]\d[A-Z]\s?\d[A-Z]\d$`)

	firstNamePool = []string{
		"James", "Michael", "David", "Daniel", "Lucas", "Mason", "Ethan", "Noah",
		"Emma", "Olivia", "Sophia", "Chloe", "Grace", "Hannah", "Claire", "Amelia",
	}
	lastNamePool = []string{
		"Miller", "Taylor", "Anderson", "Thomas", "Jackson", "White", "Harris", "Martin",
		"Clark", "Lewis", "Walker", "Hall", "Young", "Allen", "Wright", "Scott",
	}

	countryPresets = map[string]countryPreset{
		"US": {
			DialCode: "1", LocalDigitLen: 10, PhonePrefix: "415", PostalRegex: usZipRegex, RequireTwoChar: true,
			States: []stateCityZip{
				{State: "CA", City: "San Francisco", Zip: "94105", Street: "535 Mission St"},
				{State: "NY", City: "New York", Zip: "10018", Street: "350 5th Ave"},
				{State: "TX", City: "Austin", Zip: "78701", Street: "600 Congress Ave"},
				{State: "WA", City: "Seattle", Zip: "98101", Street: "1201 Third Ave"},
			},
		},
		"BR": {
			DialCode: "55", LocalDigitLen: 11, PhonePrefix: "119", PostalRegex: brCepRegex, RequireTwoChar: true,
			States: []stateCityZip{
				{State: "SP", City: "Sao Paulo", Zip: "01310100", Street: "Av Paulista 1000"},
				{State: "RJ", City: "Rio de Janeiro", Zip: "20040002", Street: "Av Rio Branco 156"},
			},
		},
		"GB": {
			DialCode: "44", LocalDigitLen: 10, PhonePrefix: "77", PostalRegex: ukPostRegex,
			States: []stateCityZip{
				{State: "LDN", City: "London", Zip: "EC2N 4AY", Street: "22 Bishopsgate"},
				{State: "MAN", City: "Manchester", Zip: "M1 1AE", Street: "100 Piccadilly"},
			},
		},
		"DE": {
			DialCode: "49", LocalDigitLen: 11, PhonePrefix: "151", PostalRegex: fiveDigitRe,
			States: []stateCityZip{
				{State: "BE", City: "Berlin", Zip: "10117", Street: "Friedrichstrasse 95"},
				{State: "BY", City: "Munich", Zip: "80331", Street: "Marienplatz 8"},
			},
		},
		"MX": {
			DialCode: "52", LocalDigitLen: 10, PhonePrefix: "55", PostalRegex: fiveDigitRe,
			States: []stateCityZip{
				{State: "CMX", City: "Mexico City", Zip: "06600", Street: "Paseo de la Reforma 222"},
			},
		},
		"CA": {
			DialCode: "1", LocalDigitLen: 10, PhonePrefix: "416", PostalRegex: caPostRegex, RequireTwoChar: true,
			States: []stateCityZip{
				{State: "ON", City: "Toronto", Zip: "M5J 2H7", Street: "181 Bay St"},
				{State: "BC", City: "Vancouver", Zip: "V6C 2X8", Street: "1055 Dunsmuir St"},
			},
		},
		"AU": {
			DialCode: "61", LocalDigitLen: 9, PhonePrefix: "4", PostalRegex: fourDigitRe, RequireTwoChar: true,
			States: []stateCityZip{
				{State: "NSW", City: "Sydney", Zip: "2000", Street: "200 George St"},
			},
		},
		"PH": {
			DialCode: "63", LocalDigitLen: 10, PhonePrefix: "917", PostalRegex: fourDigitRe,
			States: []stateCityZip{
				{State: "NCR", City: "Makati", Zip: "1200", Street: "6788 Ayala Ave"},
			},
		},
		"IN": {
			DialCode: "91", LocalDigitLen: 10, PhonePrefix: "98", PostalRegex: sixDigitRe,
			States: []stateCityZip{
				{State: "MH", City: "Mumbai", Zip: "400001", Street: "145 MG Road"},
			},
		},
		"SG": {
			DialCode: "65", LocalDigitLen: 8, PhonePrefix: "81", PostalRegex: sixDigitRe,
			States: []stateCityZip{
				{State: "SG", City: "Singapore", Zip: "018989", Street: "10 Marina Blvd"},
			},
		},
	}
)

// FallbackMerchantUserIDByAccount 为允许代付不传用户编号的老商户按收款账号生成稳定的脱敏兜底编号，
// 确保同一收款账号多次代付仍映射到同一平台用户编号并复用上游建档，且不泄露原始账号。
func FallbackMerchantUserIDByAccount(accountNo string) string {
	norm := strings.ToLower(strings.TrimSpace(accountNo))
	norm = strings.NewReplacer(" ", "", "-", "", "_", "").Replace(norm)
	sum := sha256.Sum256([]byte("tradego:payout-acct-user:" + norm))
	return "AUTO_ACCT_" + strings.ToUpper(hex.EncodeToString(sum[:8]))
}

// FallbackPlatformUserNo 在未连接 merchant_rpc 的离线/单测模式下生成确定性平台统一用户编号。
func FallbackPlatformUserNo(merchantID uint64, merchantUserID string) string {
	sum := sha256.Sum256([]byte(fmt.Sprintf("tradego:end-user:%d:%s", merchantID, strings.TrimSpace(merchantUserID))))
	return "EU" + strings.ToUpper(hex.EncodeToString(sum[:10]))
}

// Normalize 对输入的用户信息执行逐项格式校验，对缺失或格式不合规的字段基于 seed 确定性生成符合目标国家规则的资料。
func Normalize(seed string, in Profile) NormalizeResult {
	h := sha256.Sum256([]byte("tradego:user-profile:" + strings.TrimSpace(seed)))
	n1 := binary.BigEndian.Uint64(h[0:8])
	n2 := binary.BigEndian.Uint64(h[8:16])
	n3 := binary.BigEndian.Uint64(h[16:24])

	var gen []string
	out := Profile{}

	// 1. 国家码归一化（默认 US）
	cc := strings.ToUpper(strings.TrimSpace(in.CountryCode))
	if !countryRegex.MatchString(cc) {
		cc = "US"
		gen = append(gen, "country_code")
	}
	out.CountryCode = cc
	preset, hasPreset := countryPresets[cc]
	if !hasPreset {
		preset = countryPresets["US"]
	}
	loc := preset.States[int(n1%uint64(len(preset.States)))]

	// 2. 姓名校验与拆补
	fn, ln, full, nameGen := normalizeName(in.FirstName, in.LastName, in.FullName, n1, n2)
	out.FirstName = fn
	out.LastName = ln
	out.FullName = full
	if nameGen {
		gen = append(gen, "name")
	}

	// 3. 邮箱校验与兜底生成
	email := strings.TrimSpace(in.Email)
	if IsValidEmail(email) {
		out.Email = strings.ToLower(email)
	} else {
		out.Email = fmt.Sprintf("%s.%s.%s@gmail.com",
			strings.ToLower(fn), strings.ToLower(ln), hex.EncodeToString(h[24:27]))
		gen = append(gen, "email")
	}

	// 4. 手机号按国家格式校验与兜底生成
	if phone, ok := NormalizePhone(in.Phone, cc); ok {
		out.Phone = phone
	} else {
		out.Phone = generateCountryPhone(preset, n2, n3)
		gen = append(gen, "phone")
	}

	// 5. 地址（州/市/街道/邮编）校验与按国一致补全
	state := cleanText(in.State, 64)
	city := cleanText(in.City, 64)
	street1 := cleanText(in.Street1, 180)
	postal := strings.ToUpper(strings.TrimSpace(in.PostalCode))

	if IsValidState(state, cc) {
		out.State = normalizeStateValue(state, cc)
	} else {
		out.State = loc.State
		gen = append(gen, "state")
	}
	if len(city) >= 2 && hasLetter(city) {
		out.City = city
	} else {
		out.City = loc.City
		gen = append(gen, "city")
	}
	if len(street1) >= 4 && hasLetter(street1) {
		out.Street1 = street1
	} else {
		out.Street1 = loc.Street
		gen = append(gen, "street1")
	}
	if IsValidPostalCode(postal, cc) {
		out.PostalCode = postal
	} else {
		out.PostalCode = loc.Zip
		gen = append(gen, "postal_code")
	}

	// 6. 出生日期（若传入合法值则保留，非法或缺失则生成合理成年日期）
	bd := strings.TrimSpace(in.Birthday)
	if IsValidBirthday(bd) {
		out.Birthday = bd
	} else {
		year := 1978 + int(n3%22)
		month := 1 + int((n3>>8)%12)
		day := 1 + int((n3>>16)%28)
		out.Birthday = fmt.Sprintf("%04d-%02d-%02d", year, month, day)
		if bd != "" {
			gen = append(gen, "birthday")
		}
	}

	return NormalizeResult{
		Profile:         out,
		GeneratedFields: gen,
		HasGenerated:    len(gen) > 0,
	}
}

// MergeValidIncoming 将本次商户新传的「合法」字段增量合并到既有主档案中；
// 缺失或不合法字段绝不覆盖已保存的合规值，返回合并后的档案与是否发生变更。
func MergeValidIncoming(existing, incoming Profile) (Profile, bool) {
	merged := existing
	changed := false

	cc := strings.ToUpper(strings.TrimSpace(incoming.CountryCode))
	if countryRegex.MatchString(cc) && cc != merged.CountryCode {
		merged.CountryCode = cc
		changed = true
	}
	targetCC := merged.CountryCode
	if !countryRegex.MatchString(targetCC) {
		targetCC = "US"
	}

	// 姓名：仅当传入了合法姓名时更新
	if fn, ln, full, generated := normalizeName(incoming.FirstName, incoming.LastName, incoming.FullName, 0, 0); !generated {
		if fn != merged.FirstName || ln != merged.LastName || full != merged.FullName {
			merged.FirstName = fn
			merged.LastName = ln
			merged.FullName = full
			changed = true
		}
	}
	if email := strings.ToLower(strings.TrimSpace(incoming.Email)); IsValidEmail(email) && email != merged.Email {
		merged.Email = email
		changed = true
	}
	if phone, ok := NormalizePhone(incoming.Phone, targetCC); ok && phone != merged.Phone {
		merged.Phone = phone
		changed = true
	}
	if st := cleanText(incoming.State, 64); IsValidState(st, targetCC) {
		ns := normalizeStateValue(st, targetCC)
		if ns != merged.State {
			merged.State = ns
			changed = true
		}
	}
	if ct := cleanText(incoming.City, 64); len(ct) >= 2 && hasLetter(ct) && ct != merged.City {
		merged.City = ct
		changed = true
	}
	if s1 := cleanText(incoming.Street1, 180); len(s1) >= 4 && hasLetter(s1) && s1 != merged.Street1 {
		merged.Street1 = s1
		changed = true
	}
	if zip := strings.ToUpper(strings.TrimSpace(incoming.PostalCode)); IsValidPostalCode(zip, targetCC) && zip != merged.PostalCode {
		merged.PostalCode = zip
		changed = true
	}
	if bd := strings.TrimSpace(incoming.Birthday); IsValidBirthday(bd) && bd != merged.Birthday {
		merged.Birthday = bd
		changed = true
	}
	return merged, changed
}

// IsValidEmail 校验邮箱格式是否合规且长度在安全范围内。
func IsValidEmail(raw string) bool {
	s := strings.TrimSpace(raw)
	if len(s) < 6 || len(s) > 100 {
		return false
	}
	return emailRegex.MatchString(s)
}

// IsValidBirthday 校验出生日期格式是否为 YYYY-MM-DD 且为成年人合理区间。
func IsValidBirthday(raw string) bool {
	return birthdayRegex.MatchString(strings.TrimSpace(raw))
}

// NormalizePhone 按目标国家校验并标准化为 E.164 格式手机号（如 +14155551234）。
func NormalizePhone(raw, countryCode string) (string, bool) {
	digits := cleanDigits(raw)
	if len(digits) < 8 || len(digits) > 15 {
		return "", false
	}
	// 拒绝全相同数字（如 0000000000 / 1111111111）
	if isAllSameDigit(digits) {
		return "", false
	}
	cc := strings.ToUpper(strings.TrimSpace(countryCode))
	if preset, ok := countryPresets[cc]; ok {
		if strings.HasPrefix(digits, preset.DialCode) && len(digits)-len(preset.DialCode) == preset.LocalDigitLen {
			return "+" + digits, true
		}
		if len(digits) == preset.LocalDigitLen {
			return "+" + preset.DialCode + digits, true
		}
		// 若商户传了其他合法国际区号 E.164（明确以 + 开头且 10~15 位），同样放行
		if strings.HasPrefix(strings.TrimSpace(raw), "+") && len(digits) >= 10 && len(digits) <= 15 {
			return "+" + digits, true
		}
		return "", false
	}
	if len(digits) >= 9 && len(digits) <= 15 {
		return "+" + digits, true
	}
	return "", false
}

// IsValidState 校验省/州字段是否符合目标国家要求（US/CA/BR/AU 等优先要求 2~3 位大写编码或有效英文名）。
func IsValidState(raw, countryCode string) bool {
	s := strings.TrimSpace(raw)
	if len(s) < 2 || len(s) > 64 || !hasLetter(s) {
		return false
	}
	cc := strings.ToUpper(strings.TrimSpace(countryCode))
	if preset, ok := countryPresets[cc]; ok && preset.RequireTwoChar {
		// 美国/巴西/加拿大/澳洲接受 2~3 位字母州码
		if len(s) <= 3 && isASCIIAlpha(s) {
			return true
		}
		return false
	}
	return true
}

func normalizeStateValue(raw, countryCode string) string {
	s := strings.TrimSpace(raw)
	cc := strings.ToUpper(strings.TrimSpace(countryCode))
	if preset, ok := countryPresets[cc]; ok && preset.RequireTwoChar && len(s) <= 3 {
		return strings.ToUpper(s)
	}
	return s
}

// IsValidPostalCode 按国家校验邮编格式。
func IsValidPostalCode(raw, countryCode string) bool {
	s := strings.ToUpper(strings.TrimSpace(raw))
	if s == "" || len(s) > 16 {
		return false
	}
	cc := strings.ToUpper(strings.TrimSpace(countryCode))
	if preset, ok := countryPresets[cc]; ok && preset.PostalRegex != nil {
		return preset.PostalRegex.MatchString(s)
	}
	return len(s) >= 4
}

func normalizeName(first, last, full string, seed1, seed2 uint64) (string, string, string, bool) {
	fn := cleanNamePart(first)
	ln := cleanNamePart(last)
	fl := cleanNamePart(full)

	if (fn == "" || ln == "") && fl != "" {
		parts := strings.Fields(fl)
		if len(parts) >= 2 {
			if fn == "" {
				fn = cleanNamePart(parts[0])
			}
			if ln == "" {
				ln = cleanNamePart(strings.Join(parts[1:], " "))
			}
		} else if len(parts) == 1 && fn == "" {
			fn = cleanNamePart(parts[0])
		}
	}

	generated := false
	if !isValidNamePart(fn) {
		fn = firstNamePool[int(seed1%uint64(len(firstNamePool)))]
		generated = true
	}
	if !isValidNamePart(ln) {
		ln = lastNamePool[int(seed2%uint64(len(lastNamePool)))]
		generated = true
	}
	return fn, ln, fn + " " + ln, generated
}

func generateCountryPhone(preset countryPreset, n1, n2 uint64) string {
	need := preset.LocalDigitLen - len(preset.PhonePrefix)
	if need < 4 {
		need = 4
	}
	var b strings.Builder
	b.WriteString("+")
	b.WriteString(preset.DialCode)
	b.WriteString(preset.PhonePrefix)
	val := n1 ^ (n2 << 13)
	for i := 0; i < need; i++ {
		d := byte('2' + (val % 8)) // 2~9 避开 0/1 保留号段
		b.WriteByte(d)
		val /= 7
		if val == 0 {
			val = n2 + uint64(i+17)*31
		}
	}
	return b.String()
}

func cleanNamePart(raw string) string {
	var b strings.Builder
	prevSpace := false
	for _, r := range strings.TrimSpace(raw) {
		if unicode.IsLetter(r) || r == '\'' || r == '-' {
			b.WriteRune(r)
			prevSpace = false
		} else if unicode.IsSpace(r) && !prevSpace && b.Len() > 0 {
			b.WriteByte(' ')
			prevSpace = true
		}
	}
	s := strings.TrimSpace(b.String())
	if len(s) > 48 {
		s = strings.TrimSpace(s[:48])
	}
	return s
}

func isValidNamePart(s string) bool {
	letters := 0
	for _, r := range s {
		if unicode.IsLetter(r) {
			letters++
		}
	}
	return letters >= 2
}

func cleanText(raw string, maxLen int) string {
	s := strings.TrimSpace(raw)
	if len(s) > maxLen {
		s = strings.TrimSpace(s[:maxLen])
	}
	return s
}

func cleanDigits(raw string) string {
	var b strings.Builder
	for _, r := range raw {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func hasLetter(s string) bool {
	for _, r := range s {
		if unicode.IsLetter(r) {
			return true
		}
	}
	return false
}

func isASCIIAlpha(s string) bool {
	for _, r := range s {
		if !((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z')) {
			return false
		}
	}
	return len(s) > 0
}

func isAllSameDigit(s string) bool {
	if len(s) == 0 {
		return true
	}
	first := s[0]
	for i := 1; i < len(s); i++ {
		if s[i] != first {
			return false
		}
	}
	return true
}
