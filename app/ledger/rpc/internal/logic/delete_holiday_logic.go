package logic

import (
	"context"
	"errors"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/ledger/model"
	"trade_go/app/ledger/rpc/internal/svc"
	"trade_go/app/ledger/rpc/pb"
)

// DeleteHolidayLogic 删除指定的节假日日历配置项。
type DeleteHolidayLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewDeleteHolidayLogic 创建节假日删除处理器。
func NewDeleteHolidayLogic(ctx context.Context, svcCtx *svc.ServiceContext) *DeleteHolidayLogic {
	return &DeleteHolidayLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// DeleteHoliday 按主键删除节假日记录并清理对应缓存。
func (l *DeleteHolidayLogic) DeleteHoliday(in *pb.DeleteHolidayReq) (*pb.DeleteHolidayResp, error) {
	if in.Id == 0 {
		return nil, status.Error(codes.InvalidArgument, "holiday id is required")
	}
	if err := l.svcCtx.HolidayModel.Delete(l.ctx, int64(in.Id)); err != nil {
		if errors.Is(err, model.ErrNotFound) {
			return nil, status.Errorf(codes.NotFound, "holiday %d not found", in.Id)
		}
		return nil, status.Errorf(codes.Internal, "delete holiday %d failed: %v", in.Id, err)
	}
	return &pb.DeleteHolidayResp{Deleted: true}, nil
}
