package logic

import (
	"context"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/merchant/rpc/internal/svc"
	"trade_go/app/merchant/rpc/pb"
	"trade_go/pkg/dbx"
)

// IncrementTemplateUsageLogic 原子递增商户配置模板的引用次数（开户导入成功后调用）。
type IncrementTemplateUsageLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewIncrementTemplateUsageLogic 创建模板引用计数递增处理器。
func NewIncrementTemplateUsageLogic(ctx context.Context, svcCtx *svc.ServiceContext) *IncrementTemplateUsageLogic {
	return &IncrementTemplateUsageLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// IncrementTemplateUsage 原子执行 used_count + 1 并清理对应缓存。
func (l *IncrementTemplateUsageLogic) IncrementTemplateUsage(in *pb.IncrementTemplateUsageReq) (*pb.IncrementTemplateUsageResp, error) {
	if in.Id == 0 {
		return nil, status.Error(codes.InvalidArgument, "template id is required")
	}
	res, err := l.svcCtx.DB.ExecCtx(l.ctx, "UPDATE `t_merchant_config_template` SET `used_count` = `used_count` + 1 WHERE `id` = ?", in.Id)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "increment template usage: %v", err)
	}
	if err := dbx.RequireRowsAffected(res, 1, status.Error(codes.NotFound, "merchant template not found")); err != nil {
		return nil, err
	}
	_ = l.svcCtx.TemplateModel.EvictCache(l.ctx, int64(in.Id), "", "")
	tpl, err := l.svcCtx.TemplateModel.FindOne(l.ctx, int64(in.Id))
	if err != nil {
		return nil, status.Errorf(codes.Internal, "reload merchant template: %v", err)
	}
	_ = l.svcCtx.TemplateModel.EvictCache(l.ctx, tpl.Id, tpl.TemplateNo, tpl.TemplateName)
	return &pb.IncrementTemplateUsageResp{UsedCount: uint32(tpl.UsedCount)}, nil
}
