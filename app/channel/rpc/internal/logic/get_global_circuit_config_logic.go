package logic

import (
	"context"

	"trade_go/app/channel/rpc/internal/svc"
	"trade_go/app/channel/rpc/pb"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// GetGlobalCircuitConfigLogic 查询代收、代付共用的全局阈值。
type GetGlobalCircuitConfigLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewGetGlobalCircuitConfigLogic 创建全局熔断配置处理器。
func NewGetGlobalCircuitConfigLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetGlobalCircuitConfigLogic {
	return &GetGlobalCircuitConfigLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// GetGlobalCircuitConfig 查询代收、代付共用的全局阈值。
func (l *GetGlobalCircuitConfigLogic) GetGlobalCircuitConfig(_ *pb.GetGlobalCircuitConfigReq) (*pb.GetGlobalCircuitConfigResp, error) {
	config, _, err := loadGlobalCircuitConfig(l.ctx, l.svcCtx.DB)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "load global circuit config: %v", err)
	}
	return &pb.GetGlobalCircuitConfigResp{Config: config}, nil
}
