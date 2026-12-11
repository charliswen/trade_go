package logic

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/channel/model"
	"trade_go/app/channel/rpc/internal/svc"
	"trade_go/app/channel/rpc/pb"
)

// DeleteCardBinLogic 负责按 ID 或 BIN 编码删除卡 BIN 字典记录并记录审计日志。
type DeleteCardBinLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewDeleteCardBinLogic 创建卡 BIN 删除处理器。
func NewDeleteCardBinLogic(ctx context.Context, svcCtx *svc.ServiceContext) *DeleteCardBinLogic {
	return &DeleteCardBinLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// DeleteCardBin 删除单条卡 BIN 字典项。
func (l *DeleteCardBinLogic) DeleteCardBin(in *pb.DeleteCardBinReq) (*pb.DeleteCardBinResp, error) {
	if in.Id == 0 && strings.TrimSpace(in.Bin) == "" {
		return nil, status.Error(codes.InvalidArgument, "id or bin is required")
	}
	var (
		existing *model.TCardBin
		err      error
	)
	if in.Id > 0 {
		existing, err = l.svcCtx.CardBinModel.FindOne(l.ctx, int64(in.Id))
	} else {
		existing, err = l.svcCtx.CardBinModel.FindOneByBin(l.ctx, strings.TrimSpace(in.Bin))
	}
	if err != nil {
		if errors.Is(err, model.ErrNotFound) {
			return &pb.DeleteCardBinResp{Deleted: false}, nil
		}
		return nil, status.Errorf(codes.Internal, "query card bin failed: %v", err)
	}
	beforeBytes, _ := json.Marshal(existing)
	if delErr := l.svcCtx.CardBinModel.Delete(l.ctx, existing.Id); delErr != nil {
		return nil, status.Errorf(codes.Internal, "delete card bin failed: %v", delErr)
	}
	if l.svcCtx.AuditLogModel != nil {
		_, _ = l.svcCtx.AuditLogModel.Insert(l.ctx, &model.TChannelAuditLog{
			TargetType:    5,
			TargetId:      existing.Id,
			ChannelCode:   "CARD_BIN_DICT",
			Action:        "DELETE",
			BeforeData:    nullString(string(beforeBytes)),
			TriggerSource: 2,
			OperatorId:    int64(in.OperatorId),
			Reason:        "delete card bin " + existing.Bin,
		})
	}
	return &pb.DeleteCardBinResp{Deleted: true}, nil
}
