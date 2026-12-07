package logic

import (
	"context"
	"errors"
	"strings"

	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/charliswen/trade_go/app/merchant/domain"
	"github.com/charliswen/trade_go/app/merchant/model"
	"github.com/charliswen/trade_go/app/merchant/rpc/internal/svc"
	"github.com/charliswen/trade_go/app/merchant/rpc/pb"
	"github.com/charliswen/trade_go/pkg/crypto"
	"github.com/charliswen/trade_go/pkg/outbox"
)

const (
	credentialTypeLoginPassword int32 = 1 // 重置登录密码
	credentialTypeFundsPassword int32 = 2 // 重置资金密码
	credentialTypeGA            int32 = 3 // 重置谷歌验证器(GA)
)

// ResetMerchantUserCredentialLogic 负责重置商户子账号登录密码、资金密码或谷歌验证器（GA）。
type ResetMerchantUserCredentialLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewResetMerchantUserCredentialLogic 创建商户子账号凭证重置逻辑处理器。
func NewResetMerchantUserCredentialLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ResetMerchantUserCredentialLogic {
	return &ResetMerchantUserCredentialLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ResetMerchantUserCredential 生成并落库新凭证哈希或清空 GA 密钥，写入脱敏审计与 Outbox 事件，
// 仅在重置登录密码或资金密码时一次性返回随机明文。
func (l *ResetMerchantUserCredentialLogic) ResetMerchantUserCredential(in *pb.ResetMerchantUserCredentialReq) (*pb.ResetMerchantUserCredentialResp, error) {
	if in.MerchantId == 0 || in.UserId == 0 ||
		(in.CredentialType != credentialTypeLoginPassword &&
			in.CredentialType != credentialTypeFundsPassword &&
			in.CredentialType != credentialTypeGA) {
		return nil, status.Error(codes.InvalidArgument, "invalid merchant_id, user_id or credential_type")
	}

	current, err := l.svcCtx.UserModel.FindOne(l.ctx, int64(in.UserId))
	if err != nil {
		if errors.Is(err, model.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "merchant user not found")
		}
		return nil, status.Errorf(codes.Internal, "query merchant user failed: %v", err)
	}
	if current.MerchantId != int64(in.MerchantId) {
		return nil, status.Error(codes.NotFound, "merchant user not found for this merchant")
	}

	// 耗时的 PBKDF2 密码哈希放在事务外执行，减少数据库锁占用时间。
	var (
		plainPwd string
		pwdHash  string
	)
	if in.CredentialType == credentialTypeLoginPassword || in.CredentialType == credentialTypeFundsPassword {
		plainPwd, err = domain.GenerateRandomPassword(defaultMasterPasswordLen)
		if err != nil {
			return nil, status.Errorf(codes.Internal, "generate random password failed: %v", err)
		}
		pwdHash, err = crypto.HashPassword(plainPwd)
		if err != nil {
			return nil, status.Errorf(codes.Internal, "hash password failed: %v", err)
		}
	}

	reason := truncateAuditValue(strings.TrimSpace(in.Reason), 255)
	err = l.svcCtx.DB.TransactCtx(l.ctx, func(ctx context.Context, session sqlx.Session) error {
		var fieldName string
		switch in.CredentialType {
		case credentialTypeLoginPassword:
			fieldName = "password"
			if _, err := session.ExecCtx(ctx,
				"UPDATE t_merchant_user SET password = ?, pwd_failed = 0, must_change_pwd = 1 WHERE id = ? AND merchant_id = ?",
				pwdHash, current.Id, current.MerchantId,
			); err != nil {
				return err
			}
		case credentialTypeFundsPassword:
			fieldName = "funds_password"
			if _, err := session.ExecCtx(ctx,
				"UPDATE t_merchant_user SET funds_password = ?, funds_pwd_failed = 0 WHERE id = ? AND merchant_id = ?",
				pwdHash, current.Id, current.MerchantId,
			); err != nil {
				return err
			}
		case credentialTypeGA:
			fieldName = "ga"
			if _, err := session.ExecCtx(ctx,
				"UPDATE t_merchant_user SET ga = '', ga_enabled = 0, ga_failed = 0 WHERE id = ? AND merchant_id = ?",
				current.Id, current.MerchantId,
			); err != nil {
				return err
			}
		}

		// 审计流水与 Outbox 事件严禁包含任何明文或哈希密码。
		if _, err := session.ExecCtx(ctx,
			`INSERT INTO t_merchant_status_log
				(target_type, target_id, merchant_id, field_name, before_value, after_value, trigger_type, operator_id, reason)
			 VALUES (2, ?, ?, ?, 'masked', 'reset', 2, ?, ?)`,
			current.Id, current.MerchantId, fieldName, in.OperatorId, reason,
		); err != nil {
			return err
		}

		eventID := l.svcCtx.IDGen.Next("EV")
		return outbox.InsertSessionTx(ctx, session, eventID, "trade.merchant.user_credential_reset", current.UserName, map[string]any{
			"merchant_id":     current.MerchantId,
			"user_id":         current.Id,
			"user_name":       current.UserName,
			"credential_type": in.CredentialType,
			"operator_id":     in.OperatorId,
			"client_ip":       strings.TrimSpace(in.ClientIp),
		})
	})
	if err != nil {
		return nil, status.Errorf(codes.Internal, "reset merchant user credential failed: %v", err)
	}

	if evictErr := l.svcCtx.UserModel.EvictCache(l.ctx, current.Id, current.MerchantId, current.UserName); evictErr != nil {
		l.Errorf("evict merchant user cache after credential reset failed: user_id=%d err=%v", current.Id, evictErr)
	}

	return &pb.ResetMerchantUserCredentialResp{
		UserId:         uint64(current.Id),
		UserName:       current.UserName,
		CredentialType: in.CredentialType,
		PlainPassword:  plainPwd,
	}, nil
}
