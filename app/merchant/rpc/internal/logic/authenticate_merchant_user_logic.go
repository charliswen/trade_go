package logic

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/merchant/model"
	"trade_go/app/merchant/rpc/internal/svc"
	"trade_go/app/merchant/rpc/pb"
	"trade_go/pkg/payutil"
	"trade_go/pkg/totp"
)

// AuthenticateMerchantUserLogic 负责商户门户子账号登录鉴权、TOTP 二次校验、连续失败自动冻结与登录审计留痕。
type AuthenticateMerchantUserLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewAuthenticateMerchantUserLogic 创建商户门户子账号登录校验逻辑处理器。
func NewAuthenticateMerchantUserLogic(ctx context.Context, svcCtx *svc.ServiceContext) *AuthenticateMerchantUserLogic {
	return &AuthenticateMerchantUserLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// AuthenticateMerchantUser 校验商户状态、子账号状态、密码哈希及可选 TOTP 动态码，并写入登录审计日志。
func (l *AuthenticateMerchantUserLogic) AuthenticateMerchantUser(in *pb.AuthenticateMerchantUserReq) (*pb.AuthenticateMerchantUserResp, error) {
	merchantNo := strings.TrimSpace(in.MerchantNo)
	userName := strings.TrimSpace(in.UserName)
	clientIP := strings.TrimSpace(in.ClientIp)
	if merchantNo == "" || userName == "" || in.PasswordPlain == "" {
		return nil, status.Error(codes.InvalidArgument, "merchant_no, user_name and password_plain are required")
	}

	m, err := l.svcCtx.MerchantModel.FindOneByMerchantNo(l.ctx, merchantNo)
	if err != nil {
		if errors.Is(err, model.ErrNotFound) {
			l.recordLoginLog(0, 0, userName, "password", clientIP, "401", "merchant not found")
			return &pb.AuthenticateMerchantUserResp{Authenticated: false, DenyReason: "invalid credentials"}, nil
		}
		return nil, status.Errorf(codes.Internal, "query merchant failed: %v", err)
	}
	if m.Status != 1 {
		l.recordLoginLog(m.Id, 0, userName, "password", clientIP, "403", "merchant inactive")
		return &pb.AuthenticateMerchantUserResp{Authenticated: false, DenyReason: "merchant is not active"}, nil
	}
	if m.EnableIpWhitelist == 1 {
		wl := ""
		if m.IpWhitelist.Valid {
			wl = strings.TrimSpace(m.IpWhitelist.String)
		}
		// 启用后台登录 IP 白名单后，白名单为空或客户端 IP 未命中均严格拦截（fail-closed）
		if wl == "" || !payutil.VerifyIPWhitelist(clientIP, wl) {
			l.recordLoginLog(m.Id, 0, userName, "password", clientIP, "403", "ip not in portal whitelist")
			return &pb.AuthenticateMerchantUserResp{Authenticated: false, DenyReason: "client ip is not in merchant portal whitelist"}, nil
		}
	}

	u, err := l.svcCtx.UserModel.FindOneByMerchantIdUserName(l.ctx, m.Id, userName)
	if err != nil {
		if errors.Is(err, model.ErrNotFound) {
			l.recordLoginLog(m.Id, 0, userName, "password", clientIP, "401", "user not found")
			return &pb.AuthenticateMerchantUserResp{Authenticated: false, DenyReason: "invalid credentials"}, nil
		}
		return nil, status.Errorf(codes.Internal, "query merchant user failed: %v", err)
	}
	if u.Status != 1 {
		l.recordLoginLog(m.Id, u.Id, userName, "password", clientIP, "403", "user disabled or frozen")
		return &pb.AuthenticateMerchantUserResp{Authenticated: false, DenyReason: "user is disabled or frozen"}, nil
	}

	if !verifyPassword(in.PasswordPlain, u.Password) {
		u.PwdFailed++
		denyReason := "invalid credentials"
		if u.PwdFailed >= maxLoginFailures {
			u.Status = 3
			u.FrozenReason = "password failed attempts exceeded"
			denyReason = "account frozen due to too many failed password attempts"
		}
		_ = l.svcCtx.UserModel.Update(l.ctx, u)
		l.recordLoginLog(m.Id, u.Id, userName, "password", clientIP, "401", denyReason)
		return &pb.AuthenticateMerchantUserResp{Authenticated: false, DenyReason: denyReason}, nil
	}

	authType := "password"
	if u.GaEnabled == 1 && strings.TrimSpace(u.Ga) != "" {
		authType = "password+ga"
		ok, totpErr := totp.VerifyCode(u.Ga, in.TotpCode, time.Now().UTC(), totp.DefaultSkewSteps)
		if totpErr != nil || !ok {
			u.GaFailed++
			denyReason := "invalid totp code"
			if u.GaFailed >= maxLoginFailures {
				u.Status = 3
				u.FrozenReason = "ga failed attempts exceeded"
				denyReason = "account frozen due to too many failed totp attempts"
			}
			_ = l.svcCtx.UserModel.Update(l.ctx, u)
			l.recordLoginLog(m.Id, u.Id, userName, authType, clientIP, "401", denyReason)
			return &pb.AuthenticateMerchantUserResp{Authenticated: false, DenyReason: denyReason}, nil
		}
	}

	nowUTC := time.Now().UTC().Truncate(time.Second)
	u.PwdFailed = 0
	u.GaFailed = 0
	u.LoginAt = sql.NullTime{Time: nowUTC, Valid: true}
	if clientIP != "" {
		u.LoginIp = clientIP
	}
	if updErr := l.svcCtx.UserModel.Update(l.ctx, u); updErr != nil {
		return nil, status.Errorf(codes.Internal, "update user login metadata failed: %v", updErr)
	}

	l.recordLoginLog(m.Id, u.Id, userName, authType, clientIP, "200", "ok")
	return &pb.AuthenticateMerchantUserResp{
		Authenticated: true,
		User:          toMerchantUserInfo(u, m.MerchantNo),
	}, nil
}

// recordLoginLog 异步静默写入商户登录审计表（不因日志写入异常阻断认证主链路）。
func (l *AuthenticateMerchantUserLogic) recordLoginLog(merchantID, userID int64, userName, authType, ip, code, msg string) {
	if l.svcCtx.LoginLogModel == nil {
		return
	}
	_, err := l.svcCtx.LoginLogModel.Insert(l.ctx, &model.TLogMerchantLogin{
		MerchantId:     merchantID,
		MerchantUserId: userID,
		UserName:       userName,
		AuthType:       authType,
		Ip:             ip,
		Code:           code,
		Response:       sql.NullString{String: msg, Valid: msg != ""},
	})
	if err != nil {
		l.Errorf("insert merchant login log failed: %v", err)
	}
}
