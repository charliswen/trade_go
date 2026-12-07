package logic

import (
	"context"
	"strings"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/charliswen/trade_go/app/merchant/domain"
	"github.com/charliswen/trade_go/app/merchant/model"
	"github.com/charliswen/trade_go/app/merchant/rpc/internal/svc"
	"github.com/charliswen/trade_go/app/merchant/rpc/pb"
)

// CreateMerchantGroupLogic 负责新增商户分组定义。
type CreateMerchantGroupLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewCreateMerchantGroupLogic 创建商户分组新增逻辑处理器。
func NewCreateMerchantGroupLogic(ctx context.Context, svcCtx *svc.ServiceContext) *CreateMerchantGroupLogic {
	return &CreateMerchantGroupLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// CreateMerchantGroup 校验分组编码与名称后插入新商户分组。
func (l *CreateMerchantGroupLogic) CreateMerchantGroup(in *pb.CreateMerchantGroupReq) (*pb.CreateMerchantGroupResp, error) {
	groupCode := strings.TrimSpace(in.GroupCode)
	if err := domain.ValidateGroupCode(groupCode); err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	groupName := strings.TrimSpace(in.GroupName)
	if groupName == "" {
		return nil, status.Error(codes.InvalidArgument, "group_name is required")
	}
	st := in.Status
	if st != 1 && st != 2 {
		st = 1 // 默认启用
	}

	res, err := l.svcCtx.GroupModel.Insert(l.ctx, &model.TMerchantGroup{
		GroupCode: groupCode,
		GroupName: groupName,
		Status:    int64(st),
		Remark:    strings.TrimSpace(in.Remark),
	})
	if err != nil {
		if isDuplicateEntryErr(err) {
			return nil, status.Error(codes.AlreadyExists, "group_code already exists")
		}
		return nil, status.Errorf(codes.Internal, "create merchant group failed: %v", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return nil, status.Errorf(codes.Internal, "get inserted group id failed: %v", err)
	}
	created, err := l.svcCtx.GroupModel.FindOne(l.ctx, id)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "load created merchant group failed: %v", err)
	}
	return &pb.CreateMerchantGroupResp{
		Group: toMerchantGroupInfo(created, 0),
	}, nil
}
