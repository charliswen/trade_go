package logic

import (
	"context"
	"strings"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/payout/model"
	"trade_go/app/payout/rpc/internal/svc"
	"trade_go/app/payout/rpc/pb"
)

// GetMerchantPayoutAuthLogic 供 gateway 代付鉴权中间件（ScopePayout）独立加载代付专属公钥/密钥与 IP 白名单，
// 与代收域物理隔离，严禁复用代收密钥或白名单。
type GetMerchantPayoutAuthLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewGetMerchantPayoutAuthLogic 创建商户代付鉴权查询处理器。
func NewGetMerchantPayoutAuthLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetMerchantPayoutAuthLogic {
	return &GetMerchantPayoutAuthLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// GetMerchantPayoutAuth 优先匹配指定 app_id 的生效代付密钥与 IP 白名单，未配置时回退至 app_id=0。
func (l *GetMerchantPayoutAuthLogic) GetMerchantPayoutAuth(in *pb.GetMerchantPayoutAuthReq) (*pb.GetMerchantPayoutAuthResp, error) {
	if in.MerchantId == 0 {
		return nil, status.Error(codes.InvalidArgument, "merchant_id is required")
	}

	var keys []model.TPayoutMerchantKey
	keyArgs := []any{in.MerchantId}
	keySQL := "SELECT `id`,`key_no`,`merchant_id`,`app_id`,`env`,`key_name`,`sign_alg`,`key_bits`,`public_key`,`secret_ciphertext`,`platform_key_ver`,`status`,`expired_at`,`created_by`,`updated_by`,`created_at`,`updated_at` FROM `t_payout_merchant_key` WHERE `merchant_id` = ? AND `status` IN (1, 2) AND (`expired_at` IS NULL OR `expired_at` > UTC_TIMESTAMP())"
	if in.Env > 0 {
		keySQL += " AND `env` = ?"
		keyArgs = append(keyArgs, in.Env)
	}
	keySQL += " ORDER BY `app_id` DESC, `status` ASC, `id` DESC"
	if err := l.svcCtx.DB.QueryRowsCtx(l.ctx, &keys, keySQL, keyArgs...); err != nil {
		return nil, status.Errorf(codes.Internal, "query payout merchant keys: %v", err)
	}

	var chosen *model.TPayoutMerchantKey
	for i := range keys {
		k := &keys[i]
		if k.AppId != 0 && k.AppId != int64(in.AppId) {
			continue
		}
		if chosen == nil || (in.AppId > 0 && k.AppId == int64(in.AppId) && chosen.AppId == 0) {
			chosen = k
		}
	}

	var ips []model.TPayoutMerchantIp
	if err := l.svcCtx.DB.QueryRowsCtx(l.ctx, &ips,
		"SELECT `id`,`merchant_id`,`app_id`,`ip_addr`,`status`,`remark`,`created_by`,`updated_by`,`created_at`,`updated_at` FROM `t_payout_merchant_ip` WHERE `merchant_id` = ? AND `status` = 1 AND (`app_id` = 0 OR `app_id` = ?) ORDER BY `id` ASC",
		in.MerchantId, in.AppId,
	); err != nil {
		return nil, status.Errorf(codes.Internal, "query payout merchant ips: %v", err)
	}
	ipList := make([]string, 0, len(ips))
	for _, item := range ips {
		if trimmed := strings.TrimSpace(item.IpAddr); trimmed != "" {
			ipList = append(ipList, trimmed)
		}
	}

	resp := &pb.GetMerchantPayoutAuthResp{IpWhitelist: strings.Join(ipList, ",")}
	if chosen != nil {
		resp.HasKey = true
		resp.KeyNo = chosen.KeyNo
		resp.SignAlg = strings.ToUpper(strings.TrimSpace(chosen.SignAlg))
		resp.PublicKeyPem = chosen.PublicKey.String
		if chosen.SecretCiphertext.Valid && strings.TrimSpace(chosen.SecretCiphertext.String) != "" {
			plain, err := l.svcCtx.AEAD.Decrypt(chosen.SecretCiphertext.String)
			if err != nil {
				return nil, status.Errorf(codes.Internal, "decrypt payout hmac secret failed: %v", err)
			}
			resp.HmacSecret = string(plain)
		}
	}
	return resp, nil
}
