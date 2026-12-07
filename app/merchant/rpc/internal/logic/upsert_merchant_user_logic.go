package logic

import (
	"context"
	"errors"
	"strings"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/merchant/model"
	"trade_go/app/merchant/rpc/internal/svc"
	"trade_go/app/merchant/rpc/pb"
)

// UpsertMerchantUserLogic 负责新增或维护商户门户子账号及登录口令哈希。
type UpsertMerchantUserLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewUpsertMerchantUserLogic 创建商户门户子账号维护逻辑处理器。
func NewUpsertMerchantUserLogic(ctx context.Context, svcCtx *svc.ServiceContext) *UpsertMerchantUserLogic {
	return &UpsertMerchantUserLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// UpsertMerchantUser 按 (merchant_id, user_name) 幂等新增或更新子账号配置与加盐密码哈希。
func (l *UpsertMerchantUserLogic) UpsertMerchantUser(in *pb.UpsertMerchantUserReq) (*pb.UpsertMerchantUserResp, error) {
	if in.MerchantId == 0 {
		return nil, status.Error(codes.InvalidArgument, "merchant_id is required")
	}
	userName := strings.TrimSpace(in.UserName)
	if userName == "" {
		return nil, status.Error(codes.InvalidArgument, "user_name is required")
	}

	m, err := l.svcCtx.MerchantModel.FindOne(l.ctx, int64(in.MerchantId))
	if err != nil {
		if errors.Is(err, model.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "merchant not found")
		}
		return nil, status.Errorf(codes.Internal, "query merchant failed: %v", err)
	}

	existing, err := l.svcCtx.UserModel.FindOneByMerchantIdUserName(l.ctx, m.Id, userName)
	if err != nil && !errors.Is(err, model.ErrNotFound) {
		return nil, status.Errorf(codes.Internal, "query merchant user failed: %v", err)
	}

	isMaster := int64(0)
	if in.IsMaster {
		isMaster = 1
	}

	if existing == nil {
		if len(in.PasswordPlain) < 8 {
			return nil, status.Error(codes.InvalidArgument, "password_plain must be at least 8 characters when creating user")
		}
		pwdHash, hashErr := hashPassword(in.PasswordPlain)
		if hashErr != nil {
			return nil, status.Errorf(codes.Internal, "hash password failed: %v", hashErr)
		}
		st := int64(in.Status)
		if st <= 0 {
			st = 1
		}
		locale := strings.TrimSpace(in.Locale)
		if locale == "" {
			locale = m.Locale
		}
		tz := strings.TrimSpace(in.Timezone)
		if tz == "" {
			tz = m.Timezone
		}
		row := &model.TMerchantUser{
			MerchantId: m.Id,
			UserName:   userName,
			Email:      strings.TrimSpace(in.Email),
			RoleId:     int64(in.RoleId),
			IsMaster:   isMaster,
			Password:   pwdHash,
			Status:     st,
			Locale:     locale,
			Timezone:   tz,
			CreateIp:   strings.TrimSpace(in.ClientIp),
		}
		res, insErr := l.svcCtx.UserModel.Insert(l.ctx, row)
		if insErr != nil {
			return nil, status.Errorf(codes.Internal, "insert merchant user failed: %v", insErr)
		}
		if id, idErr := res.LastInsertId(); idErr == nil {
			row.Id = id
		}
		return &pb.UpsertMerchantUserResp{User: toMerchantUserInfo(row, m.MerchantNo)}, nil
	}

	if email := strings.TrimSpace(in.Email); email != "" {
		existing.Email = email
	}
	if in.RoleId > 0 {
		existing.RoleId = int64(in.RoleId)
	}
	existing.IsMaster = isMaster
	if in.Status > 0 {
		existing.Status = int64(in.Status)
		if existing.Status == 1 {
			// 管理侧重新启用账号时清零锁定状态与失败计数
			existing.PwdFailed = 0
			existing.GaFailed = 0
			existing.FrozenReason = ""
		}
	}
	if locale := strings.TrimSpace(in.Locale); locale != "" {
		existing.Locale = locale
	}
	if tz := strings.TrimSpace(in.Timezone); tz != "" {
		existing.Timezone = tz
	}
	if in.PasswordPlain != "" {
		if len(in.PasswordPlain) < 8 {
			return nil, status.Error(codes.InvalidArgument, "password_plain must be at least 8 characters")
		}
		pwdHash, hashErr := hashPassword(in.PasswordPlain)
		if hashErr != nil {
			return nil, status.Errorf(codes.Internal, "hash password failed: %v", hashErr)
		}
		existing.Password = pwdHash
		existing.PwdFailed = 0
		existing.MustChangePwd = 0
	}
	if updErr := l.svcCtx.UserModel.Update(l.ctx, existing); updErr != nil {
		return nil, status.Errorf(codes.Internal, "update merchant user failed: %v", updErr)
	}
	return &pb.UpsertMerchantUserResp{User: toMerchantUserInfo(existing, m.MerchantNo)}, nil
}
