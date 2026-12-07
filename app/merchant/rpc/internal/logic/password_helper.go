package logic

import (
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
	"time"

	"trade_go/app/merchant/model"
	"trade_go/app/merchant/rpc/pb"
)

const (
	// passwordPBKDF2Scheme 为商户门户口令哈希方案标识（标准库零外链依赖 PBKDF2-HMAC-SHA256）。
	passwordPBKDF2Scheme = "pbkdf2-sha256"
	// passwordPBKDF2Iter 为默认迭代次数，兼顾抗离线爆破强度与登录吞吐。
	passwordPBKDF2Iter = 100000
	// passwordSaltBytes 为每个账号独立随机盐长度（128 bit）。
	passwordSaltBytes = 16
	// passwordKeyBytes 为派生口令摘要长度（256 bit）。
	passwordKeyBytes = 32
	// maxLoginFailures 为触发账号自动冻结的连续失败阈值。
	maxLoginFailures int64 = 5
)

// hashPassword 使用随机盐与 PBKDF2-HMAC-SHA256 对明文密码进行不可逆哈希编码。
func hashPassword(plain string) (string, error) {
	salt := make([]byte, passwordSaltBytes)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("generate password salt: %w", err)
	}
	dk, err := pbkdf2.Key(sha256.New, plain, salt, passwordPBKDF2Iter, passwordKeyBytes)
	if err != nil {
		return "", fmt.Errorf("derive password key: %w", err)
	}
	return fmt.Sprintf("%s$%d$%s$%s",
		passwordPBKDF2Scheme,
		passwordPBKDF2Iter,
		hex.EncodeToString(salt),
		hex.EncodeToString(dk),
	), nil
}

// verifyPassword 以常量时间校验明文口令与数据库存储的加盐哈希是否匹配。
func verifyPassword(plain, encoded string) bool {
	parts := strings.Split(strings.TrimSpace(encoded), "$")
	if len(parts) != 4 || parts[0] != passwordPBKDF2Scheme {
		return false
	}
	iter, err := strconv.Atoi(parts[1])
	if err != nil || iter < 10000 {
		return false
	}
	salt, err := hex.DecodeString(parts[2])
	if err != nil || len(salt) == 0 {
		return false
	}
	expected, err := hex.DecodeString(parts[3])
	if err != nil || len(expected) == 0 {
		return false
	}
	actual, err := pbkdf2.Key(sha256.New, plain, salt, iter, len(expected))
	if err != nil {
		return false
	}
	return subtle.ConstantTimeCompare(actual, expected) == 1
}

// toMerchantUserInfo 将子账号数据库行转换为脱敏 RPC 视图（严格剥离密码哈希与 TOTP 密钥）。
func toMerchantUserInfo(u *model.TMerchantUser, merchantNo string) *pb.MerchantUserInfo {
	if u == nil {
		return nil
	}
	lastLogin := ""
	if u.LoginAt.Valid {
		lastLogin = u.LoginAt.Time.UTC().Format(time.RFC3339)
	}
	return &pb.MerchantUserInfo{
		Id:          uint64(u.Id),
		MerchantId:  uint64(u.MerchantId),
		MerchantNo:  merchantNo,
		UserName:    u.UserName,
		Email:       u.Email,
		RoleId:      uint64(u.RoleId),
		IsMaster:    u.IsMaster == 1,
		GaEnabled:   u.GaEnabled == 1,
		Status:      int32(u.Status),
		Locale:      u.Locale,
		Timezone:    u.Timezone,
		LastLoginAt: lastLogin,
	}
}
