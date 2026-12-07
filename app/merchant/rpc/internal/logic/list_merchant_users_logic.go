package logic

import (
	"context"
	"database/sql"
	"time"

	sq "github.com/Masterminds/squirrel"
	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/charliswen/trade_go/app/merchant/rpc/internal/svc"
	"github.com/charliswen/trade_go/app/merchant/rpc/pb"
	"github.com/charliswen/trade_go/pkg/dbx"
)

type merchantUserRow struct {
	Id             int64        `db:"id"`
	MerchantId     int64        `db:"merchant_id"`
	UserName       string       `db:"user_name"`
	Email          string       `db:"email"`
	RoleId         int64        `db:"role_id"`
	RoleName       string       `db:"role_name"`
	IsMaster       int64        `db:"is_master"`
	MustChangePwd  int64        `db:"must_change_pwd"`
	GaEnabled      int64        `db:"ga_enabled"`
	PwdFailed      int64        `db:"pwd_failed"`
	FundsPwdFailed int64        `db:"funds_pwd_failed"`
	GaFailed       int64        `db:"ga_failed"`
	Status         int64        `db:"status"`
	FrozenReason   string       `db:"frozen_reason"`
	Remark         string       `db:"remark"`
	Locale         string       `db:"locale"`
	Timezone       string       `db:"timezone"`
	LoginAt        sql.NullTime `db:"login_at"`
	LoginIp        string       `db:"login_ip"`
	CreateIp       string       `db:"create_ip"`
	CreatedAt      time.Time    `db:"created_at"`
	UpdatedAt      time.Time    `db:"updated_at"`
}

// ListMerchantUsersLogic 负责查询商户后台子账号列表（脱敏返回，不含密码哈希与 GA 密钥原文）。
type ListMerchantUsersLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewListMerchantUsersLogic 创建商户子账号列表查询逻辑处理器。
func NewListMerchantUsersLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListMerchantUsersLogic {
	return &ListMerchantUsersLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ListMerchantUsers 查询指定商户的子账号及角色名称（主账号置顶），严禁查询或返回敏感凭据原文。
func (l *ListMerchantUsersLogic) ListMerchantUsers(in *pb.ListMerchantUsersReq) (*pb.ListMerchantUsersResp, error) {
	if in.MerchantId == 0 {
		return nil, status.Error(codes.InvalidArgument, "merchant_id is required")
	}

	cond := sq.And{sq.Eq{"u.merchant_id": in.MerchantId}}
	if in.Status > 0 {
		cond = append(cond, sq.Eq{"u.status": in.Status})
	}

	sqlStr, args, err := dbx.Builder().
		Select(
			"u.`id`", "u.`merchant_id`", "u.`user_name`", "u.`email`", "u.`role_id`",
			"COALESCE(r.`name`, '') AS `role_name`",
			"u.`is_master`", "u.`must_change_pwd`", "u.`ga_enabled`",
			"u.`pwd_failed`", "u.`funds_pwd_failed`", "u.`ga_failed`",
			"u.`status`", "u.`frozen_reason`", "u.`remark`", "u.`locale`", "u.`timezone`",
			"u.`login_at`", "u.`login_ip`", "u.`create_ip`", "u.`created_at`", "u.`updated_at`",
		).
		From("`t_merchant_user` u").
		LeftJoin("`t_role` r ON r.`id` = u.`role_id` AND r.`deleted_ts` = 0").
		Where(cond).
		OrderBy("u.`is_master` DESC, u.`id` ASC").
		ToSql()
	if err != nil {
		return nil, status.Errorf(codes.Internal, "build merchant users query failed: %v", err)
	}

	var rows []merchantUserRow
	if err := l.svcCtx.DB.QueryRowsCtx(l.ctx, &rows, sqlStr, args...); err != nil {
		return nil, status.Errorf(codes.Internal, "query merchant users failed: %v", err)
	}

	items := make([]*pb.MerchantUserInfo, 0, len(rows))
	for _, r := range rows {
		info := &pb.MerchantUserInfo{
			Id:             uint64(r.Id),
			MerchantId:     uint64(r.MerchantId),
			UserName:       r.UserName,
			Email:          r.Email,
			RoleId:         uint64(r.RoleId),
			RoleName:       r.RoleName,
			IsMaster:       r.IsMaster == 1,
			MustChangePwd:  r.MustChangePwd == 1,
			GaEnabled:      r.GaEnabled == 1,
			PwdFailed:      uint32(r.PwdFailed),
			FundsPwdFailed: uint32(r.FundsPwdFailed),
			GaFailed:       uint32(r.GaFailed),
			Status:         int32(r.Status),
			FrozenReason:   r.FrozenReason,
			Remark:         r.Remark,
			Locale:         r.Locale,
			Timezone:       r.Timezone,
			LoginIp:        r.LoginIp,
			CreateIp:       r.CreateIp,
			CreatedAt:      r.CreatedAt.UTC().Format(time.RFC3339),
			UpdatedAt:      r.UpdatedAt.UTC().Format(time.RFC3339),
		}
		if r.LoginAt.Valid {
			info.LoginAt = r.LoginAt.Time.UTC().Format(time.RFC3339)
		}
		items = append(items, info)
	}
	return &pb.ListMerchantUsersResp{Items: items}, nil
}
