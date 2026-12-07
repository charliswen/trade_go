package logic

import (
	"context"
	"strings"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/payin/model"
	"trade_go/app/payin/rpc/internal/svc"
	"trade_go/app/payin/rpc/pb"
)

// GetMerchantPayinAuthLogic 供 gateway 代收鉴权中间件（ScopePayin）加载该商户专属的代收公钥/对称密钥与 IP 白名单，
// 与代付域凭据实现物理隔离，严禁跨业务复用。
type GetMerchantPayinAuthLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewGetMerchantPayinAuthLogic 创建商户代收鉴权配置查询处理器。
func NewGetMerchantPayinAuthLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetMerchantPayinAuthLogic {
	return &GetMerchantPayinAuthLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// GetMerchantPayinAuth 优先匹配指定 app_id 的生效代收密钥与 IP 白名单，未配置时回退至 app_id=0（商户全局级）。
func (l *GetMerchantPayinAuthLogic) GetMerchantPayinAuth(in *pb.GetMerchantPayinAuthReq) (*pb.GetMerchantPayinAuthResp, error) {
	if in.MerchantId == 0 {
		return nil, status.Error(codes.InvalidArgument, "merchant_id is required")
	}

	// 1. 加载生效中的代收密钥（status IN (1, 2) 且未过期），优先指定 app_id，其次 app_id=0
	var keys []model.TPayinMerchantKey
	keyArgs := []any{in.MerchantId}
	keySQL := "SELECT `id`,`key_no`,`merchant_id`,`app_id`,`env`,`key_name`,`sign_alg`,`key_bits`,`public_key`,`secret_ciphertext`,`platform_key_ver`,`status`,`expired_at`,`created_by`,`updated_by`,`created_at`,`updated_at` FROM `t_payin_merchant_key` WHERE `merchant_id` = ? AND `status` IN (1, 2) AND (`expired_at` IS NULL OR `expired_at` > UTC_TIMESTAMP())"
	if in.Env > 0 {
		keySQL += " AND `env` = ?"
		keyArgs = append(keyArgs, in.Env)
	}
	keySQL += " ORDER BY `app_id` DESC, `status` ASC, `id` DESC"
	if err := l.svcCtx.DB.QueryRowsCtx(l.ctx, &keys, keySQL, keyArgs...); err != nil {
		return nil, status.Errorf(codes.Internal, "query payin merchant keys: %v", err)
	}

	var chosen *model.TPayinMerchantKey
	for i := range keys {
		k := &keys[i]
		if k.AppId != 0 && k.AppId != int64(in.AppId) {
			continue
		}
		if chosen == nil || (in.AppId > 0 && k.AppId == int64(in.AppId) && chosen.AppId == 0) {
			chosen = k
		}
	}

	// 2. 加载启用中的代收 API IP 白名单（合并 app_id=0 与指定 app_id）
	var ips []model.TPayinMerchantIp
	if err := l.svcCtx.DB.QueryRowsCtx(l.ctx, &ips,
		"SELECT `id`,`merchant_id`,`app_id`,`ip_addr`,`status`,`remark`,`created_by`,`updated_by`,`created_at`,`updated_at` FROM `t_payin_merchant_ip` WHERE `merchant_id` = ? AND `status` = 1 AND (`app_id` = 0 OR `app_id` = ?) ORDER BY `id` ASC",
		in.MerchantId, in.AppId,
	); err != nil {
		return nil, status.Errorf(codes.Internal, "query payin merchant ips: %v", err)
	}
	ipList := make([]string, 0, len(ips))
	for _, item := range ips {
		if trimmed := strings.TrimSpace(item.IpAddr); trimmed != "" {
			ipList = append(ipList, trimmed)
		}
	}

	resp := &pb.GetMerchantPayinAuthResp{
		IpWhitelist: strings.Join(ipList, ","),
	}
	if chosen != nil {
		resp.HasKey = true
		resp.KeyNo = chosen.KeyNo
		resp.SignAlg = strings.ToUpper(strings.TrimSpace(chosen.SignAlg))
		resp.PublicKeyPem = chosen.PublicKey.String
		if chosen.SecretCiphertext.Valid && strings.TrimSpace(chosen.SecretCiphertext.String) != "" {
			plain, err := l.svcCtx.AEAD.Decrypt(chosen.SecretCiphertext.String)
			if err != nil {
				return nil, status.Errorf(codes.Internal, "decrypt payin hmac secret failed: %v", err)
			}
			resp.HmacSecret = string(plain)
		}
	}
	return resp, nil
}
