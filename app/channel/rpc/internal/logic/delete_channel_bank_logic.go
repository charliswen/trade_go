package logic

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/charliswen/trade_go/app/channel/model"
	"github.com/charliswen/trade_go/app/channel/rpc/internal/svc"
	"github.com/charliswen/trade_go/app/channel/rpc/pb"
)

// DeleteChannelBankLogic 负责按 ID 删除银行编码映射记录并广播缓存失效。
type DeleteChannelBankLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewDeleteChannelBankLogic 创建银行编码映射删除处理器。
func NewDeleteChannelBankLogic(ctx context.Context, svcCtx *svc.ServiceContext) *DeleteChannelBankLogic {
	return &DeleteChannelBankLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// DeleteChannelBank 删除指定 ID 的 t_channel_bank 记录并写入审计日志。
func (l *DeleteChannelBankLogic) DeleteChannelBank(in *pb.DeleteChannelBankReq) (*pb.DeleteChannelBankResp, error) {
	if in.Id == 0 {
		return nil, status.Error(codes.InvalidArgument, "id is required")
	}
	existing, err := l.svcCtx.BankModel.FindOne(l.ctx, int64(in.Id))
	if err != nil {
		if errors.Is(err, model.ErrNotFound) {
			return &pb.DeleteChannelBankResp{Deleted: false}, nil
		}
		return nil, status.Errorf(codes.Internal, "query channel bank failed: %v", err)
	}
	if err := l.svcCtx.BankModel.Delete(l.ctx, existing.Id); err != nil {
		return nil, status.Errorf(codes.Internal, "delete channel bank failed: %v", err)
	}
	if l.svcCtx.ConfigCache != nil {
		_ = l.svcCtx.ConfigCache.InvalidateBanks(l.ctx, existing.ChannelCode, existing.CountryCode, "delete_channel_bank")
	}
	if l.svcCtx.AuditLogModel != nil {
		beforeBytes, _ := json.Marshal(existing)
		_, _ = l.svcCtx.AuditLogModel.Insert(l.ctx, &model.TChannelAuditLog{
			TargetType:    5,
			TargetId:      existing.Id,
			ChannelCode:   existing.ChannelCode,
			Action:        "DELETE",
			BeforeData:    nullString(string(beforeBytes)),
			TriggerSource: 2,
			OperatorId:    int64(in.OperatorId),
		})
	}
	return &pb.DeleteChannelBankResp{Deleted: true}, nil
}
