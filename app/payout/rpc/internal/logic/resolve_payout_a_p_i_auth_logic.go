package logic

import (
	"context"
	"strings"

	sq "github.com/Masterminds/squirrel"
	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/charliswen/trade_go/app/payout/domain"
	"github.com/charliswen/trade_go/app/payout/model"
	"github.com/charliswen/trade_go/app/payout/rpc/internal/svc"
	"github.com/charliswen/trade_go/app/payout/rpc/pb"
	"github.com/charliswen/trade_go/pkg/dbx"
)

// ResolvePayoutAPIAuthLogic 为内网 OpenAPI 网关提供代付域独立 IP 白名单与生效/宽限期密钥解析。
type ResolvePayoutAPIAuthLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewResolvePayoutAPIAuthLogic 创建代付网关鉴权解析处理器。
func NewResolvePayoutAPIAuthLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ResolvePayoutAPIAuthLogic {
	return &ResolvePayoutAPIAuthLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ResolvePayoutAPIAuth 按「应用级优先，未配置时回落商户全局级（app_id=0）」解析代付白名单与密钥材料；
// 支持轮换宽限期（status IN (1, 2)）多把密钥并行返回。
func (l *ResolvePayoutAPIAuthLogic) ResolvePayoutAPIAuth(in *pb.ResolvePayoutAPIAuthReq) (*pb.ResolvePayoutAPIAuthResp, error) {
	if in.MerchantId == 0 {
		return nil, status.Error(codes.InvalidArgument, "merchant_id is required")
	}
	env, err := domain.NormalizeEnv(in.Env)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}

	appIDCond := sq.Eq{"`app_id`": 0}
	if in.AppId > 0 {
		appIDCond = sq.Eq{"`app_id`": []uint64{0, in.AppId}}
	}

	ipWhitelist, err := l.resolveIPWhitelist(in.MerchantId, in.AppId, appIDCond)
	if err != nil {
		return nil, err
	}
	keys, err := l.resolveAuthKeys(in.MerchantId, in.AppId, env, appIDCond)
	if err != nil {
		return nil, err
	}

	return &pb.ResolvePayoutAPIAuthResp{
		IpWhitelist: ipWhitelist,
		Keys:        keys,
	}, nil
}

func (l *ResolvePayoutAPIAuthLogic) resolveIPWhitelist(merchantID, appID uint64, appIDCond sq.Eq) (string, error) {
	sqlStr, args, err := dbx.Builder().
		Select("`id`", "`merchant_id`", "`app_id`", "`ip_addr`", "`status`", "`remark`", "`created_by`", "`updated_by`", "`created_at`", "`updated_at`").
		From("`t_payout_merchant_ip`").
		Where(sq.And{
			sq.Eq{"`merchant_id`": merchantID},
			sq.Eq{"`status`": 1},
			appIDCond,
		}).
		OrderBy("`app_id` DESC", "`id` ASC").
		ToSql()
	if err != nil {
		return "", status.Errorf(codes.Internal, "build payout auth ip query failed: %v", err)
	}

	var rows []model.TPayoutMerchantIp
	if err := l.svcCtx.DB.QueryRowsCtx(l.ctx, &rows, sqlStr, args...); err != nil {
		return "", status.Errorf(codes.Internal, "query payout auth ips failed: %v", err)
	}

	var appIPs, globalIPs []string
	for _, r := range rows {
		addr := strings.TrimSpace(r.IpAddr)
		if addr == "" {
			continue
		}
		if appID > 0 && uint64(r.AppId) == appID {
			appIPs = append(appIPs, addr)
		} else if r.AppId == 0 {
			globalIPs = append(globalIPs, addr)
		}
	}
	if len(appIPs) > 0 {
		return strings.Join(appIPs, ","), nil
	}
	return strings.Join(globalIPs, ","), nil
}

func (l *ResolvePayoutAPIAuthLogic) resolveAuthKeys(merchantID, appID uint64, env int32, appIDCond sq.Eq) ([]*pb.PayoutAuthKeyMaterial, error) {
	sqlStr, args, err := dbx.Builder().
		Select(
			"`id`", "`key_no`", "`merchant_id`", "`app_id`", "`env`", "`key_name`",
			"`sign_alg`", "`key_bits`", "`public_key`", "`secret_ciphertext`",
			"`platform_key_ver`", "`status`", "`expired_at`", "`created_by`", "`updated_by`",
			"`created_at`", "`updated_at`",
		).
		From("`t_payout_merchant_key`").
		Where(sq.And{
			sq.Eq{"`merchant_id`": merchantID},
			sq.Eq{"`env`": env},
			sq.Eq{"`status`": []int32{domain.KeyStatusActive, domain.KeyStatusGrace}},
			appIDCond,
			sq.Expr("(`expired_at` IS NULL OR `expired_at` > UTC_TIMESTAMP())"),
		}).
		OrderBy("`status` ASC", "`id` DESC").
		ToSql()
	if err != nil {
		return nil, status.Errorf(codes.Internal, "build payout auth keys query failed: %v", err)
	}

	var rows []model.TPayoutMerchantKey
	if err := l.svcCtx.DB.QueryRowsCtx(l.ctx, &rows, sqlStr, args...); err != nil {
		return nil, status.Errorf(codes.Internal, "query payout auth keys failed: %v", err)
	}

	var appKeys, globalKeys []*model.TPayoutMerchantKey
	for i := range rows {
		r := &rows[i]
		if appID > 0 && uint64(r.AppId) == appID {
			appKeys = append(appKeys, r)
		} else if r.AppId == 0 {
			globalKeys = append(globalKeys, r)
		}
	}
	selected := globalKeys
	if len(appKeys) > 0 {
		selected = appKeys
	}

	out := make([]*pb.PayoutAuthKeyMaterial, 0, len(selected))
	for _, k := range selected {
		alg := strings.ToUpper(strings.TrimSpace(k.SignAlg))
		mat := &pb.PayoutAuthKeyMaterial{
			KeyNo:   k.KeyNo,
			SignAlg: alg,
			Status:  int32(k.Status),
		}
		switch alg {
		case domain.SignAlgRSA2:
			mat.PublicKey = nullableString(k.PublicKey)
		case domain.SignAlgHMACSHA256:
			if l.svcCtx.AEAD == nil {
				return nil, status.Error(codes.FailedPrecondition, "PAYOUT_CRED_KEY_V1 or CredentialCrypto must be configured to decrypt HMAC-SHA256 keys")
			}
			if !k.SecretCiphertext.Valid || strings.TrimSpace(k.SecretCiphertext.String) == "" {
				continue
			}
			plain, err := l.svcCtx.AEAD.Decrypt(k.SecretCiphertext.String)
			if err != nil {
				return nil, status.Errorf(codes.Internal, "decrypt payout hmac key %s failed: %v", k.KeyNo, err)
			}
			mat.HmacSecret = string(plain)
		default:
			continue
		}
		out = append(out, mat)
	}
	return out, nil
}
