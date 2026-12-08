package logic

import (
	"context"
	"errors"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/merchant/model"
	"trade_go/app/merchant/rpc/internal/svc"
	"trade_go/app/merchant/rpc/pb"
)

// DeleteMerchantTemplateLogic 删除未被任何开户流程引用的配置模板（强制引用保护）。
type DeleteMerchantTemplateLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewDeleteMerchantTemplateLogic 创建商户配置模板删除处理器。
func NewDeleteMerchantTemplateLogic(ctx context.Context, svcCtx *svc.ServiceContext) *DeleteMerchantTemplateLogic {
	return &DeleteMerchantTemplateLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// DeleteMerchantTemplate 当模板 used_count > 0 时禁止物理删除，引导运营改为停用状态。
func (l *DeleteMerchantTemplateLogic) DeleteMerchantTemplate(in *pb.DeleteMerchantTemplateReq) (*pb.DeleteMerchantTemplateResp, error) {
	if in.Id == 0 {
		return nil, status.Error(codes.InvalidArgument, "template id is required")
	}
	existing, err := l.svcCtx.TemplateModel.FindOne(l.ctx, int64(in.Id))
	if err != nil {
		if errors.Is(err, model.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "merchant template not found")
		}
		return nil, status.Errorf(codes.Internal, "query merchant template: %v", err)
	}
	if existing.UsedCount > 0 {
		return nil, status.Errorf(codes.FailedPrecondition, "模板已被引用 %d 次，禁止物理删除，请改为停用状态", existing.UsedCount)
	}
	if err := l.svcCtx.TemplateModel.Delete(l.ctx, existing.Id); err != nil {
		return nil, status.Errorf(codes.Internal, "delete merchant template: %v", err)
	}
	return &pb.DeleteMerchantTemplateResp{Deleted: true}, nil
}
