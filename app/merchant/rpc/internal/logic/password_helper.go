package logic

import (
	"time"

	"trade_go/app/merchant/model"
	"trade_go/app/merchant/rpc/pb"
	"trade_go/pkg/crypto"
)

const (
	// maxLoginFailures 为触发账号自动冻结的连续失败阈值。
	maxLoginFailures int64 = 5
)

// hashPassword 复用 pkg/crypto 的 PBKDF2-HMAC-SHA256 方案，保证开户初始密码、运营重置密码与门户登录完全兼容。
func hashPassword(plain string) (string, error) {
	return crypto.HashPassword(plain)
}

// verifyPassword 以常量时间校验明文口令与数据库存储的加盐哈希是否匹配。
func verifyPassword(plain, encoded string) bool {
	ok, err := crypto.VerifyPassword(plain, encoded)
	return err == nil && ok
}

// toMerchantUserInfo 将子账号数据库行转换为脱敏 RPC 视图（严格剥离密码哈希与 TOTP 密钥）。
func toMerchantUserInfo(u *model.TMerchantUser, merchantNo string) *pb.MerchantUserInfo {
	if u == nil {
		return nil
	}
	info := &pb.MerchantUserInfo{
		Id:             uint64(u.Id),
		MerchantId:     uint64(u.MerchantId),
		MerchantNo:     merchantNo,
		UserName:       u.UserName,
		Email:          u.Email,
		RoleId:         uint64(u.RoleId),
		IsMaster:       u.IsMaster == 1,
		MustChangePwd:  u.MustChangePwd == 1,
		GaEnabled:      u.GaEnabled == 1,
		PwdFailed:      uint32(u.PwdFailed),
		FundsPwdFailed: uint32(u.FundsPwdFailed),
		GaFailed:       uint32(u.GaFailed),
		Status:         int32(u.Status),
		FrozenReason:   u.FrozenReason,
		Remark:         u.Remark,
		Locale:         u.Locale,
		Timezone:       u.Timezone,
		LoginIp:        u.LoginIp,
		CreateIp:       u.CreateIp,
	}
	if u.LoginAt.Valid {
		info.LoginAt = u.LoginAt.Time.UTC().Format(time.RFC3339)
	}
	if !u.CreatedAt.IsZero() {
		info.CreatedAt = u.CreatedAt.UTC().Format(time.RFC3339)
	}
	if !u.UpdatedAt.IsZero() {
		info.UpdatedAt = u.UpdatedAt.UTC().Format(time.RFC3339)
	}
	return info
}
