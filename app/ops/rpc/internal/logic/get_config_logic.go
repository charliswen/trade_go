package logic

import (
	"context"
	"errors"
	"strings"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/ops/model"
	"trade_go/app/ops/rpc/internal/svc"
	"trade_go/app/ops/rpc/pb"
)

// GetConfigLogic 按键查询单条平台全局参数（内部服务可按需请求解密敏感配置）。
type GetConfigLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewGetConfigLogic 创建单条全局参数查询逻辑实例。
func NewGetConfigLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetConfigLogic {
	return &GetConfigLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// GetConfig 按 config_key 查询全局参数；当 is_secret=1 且 decrypt_secret=true 时使用 AEAD 解密。
func (l *GetConfigLogic) GetConfig(in *pb.GetConfigReq) (*pb.GetConfigResp, error) {
	key := strings.TrimSpace(in.GetConfigKey())
	if key == "" {
		return nil, invalidArg("config_key is required")
	}
	row, err := l.svcCtx.ConfigModel.FindOneByConfigKey(l.ctx, key)
	if err != nil {
		if errors.Is(err, model.ErrNotFound) {
			return &pb.GetConfigResp{Found: false}, nil
		}
		return nil, err
	}

	var decrypted string
	reveal := in.GetDecryptSecret() && row.IsSecret == 1
	if reveal && row.ConfigValue.Valid && strings.TrimSpace(row.ConfigValue.String) != "" {
		if l.svcCtx.AEAD == nil {
			return nil, status.Error(codes.FailedPrecondition, "AEAD key ring not configured for secret decryption")
		}
		plain, decErr := l.svcCtx.AEAD.Decrypt(strings.TrimSpace(row.ConfigValue.String))
		if decErr != nil {
			return nil, status.Errorf(codes.Internal, "decrypt config %q failed: %v", key, decErr)
		}
		decrypted = string(plain)
	}

	return &pb.GetConfigResp{
		Found:  true,
		Config: configModelToPB(row, decrypted, reveal),
	}, nil
}
