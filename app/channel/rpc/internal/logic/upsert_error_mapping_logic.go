package logic

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/charliswen/trade_go/app/channel/model"
	"github.com/charliswen/trade_go/app/channel/rpc/internal/svc"
	"github.com/charliswen/trade_go/app/channel/rpc/pb"
)

// UpsertErrorMappingLogic 负责新增或更新上游错误码标准化映射规则，并触发多副本热更新。
type UpsertErrorMappingLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewUpsertErrorMappingLogic 创建错误码映射写入处理器。
func NewUpsertErrorMappingLogic(ctx context.Context, svcCtx *svc.ServiceContext) *UpsertErrorMappingLogic {
	return &UpsertErrorMappingLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// UpsertErrorMapping 按 (channel_code, biz_type, raw_code) 幂等写入 t_channel_error_mapping 并广播缓存失效。
func (l *UpsertErrorMappingLogic) UpsertErrorMapping(in *pb.UpsertErrorMappingReq) (*pb.UpsertErrorMappingResp, error) {
	chCode := strings.TrimSpace(in.ChannelCode)
	rawCode := strings.TrimSpace(in.RawCode)
	stdCode := strings.ToUpper(strings.TrimSpace(in.StdCode))
	if chCode == "" || rawCode == "" || stdCode == "" {
		return nil, status.Error(codes.InvalidArgument, "channel_code, raw_code and std_code are required")
	}
	bizType := int64(in.BizType)
	if bizType <= 0 {
		bizType = 3 // 默认通用
	}
	if bizType < 1 || bizType > 3 {
		return nil, status.Error(codes.InvalidArgument, "biz_type must be 1 (payin), 2 (payout), or 3 (common)")
	}
	errCat := int64(in.ErrorCategory)
	if errCat < 1 || errCat > 4 {
		errCat = 3 // 默认通道系统异常
	}

	existing, findErr := l.svcCtx.ErrorMappingModel.FindOneByChannelCodeBizTypeRawCode(l.ctx, chCode, bizType, rawCode)
	if findErr != nil && !errors.Is(findErr, model.ErrNotFound) {
		return nil, status.Errorf(codes.Internal, "query error mapping failed: %v", findErr)
	}

	row := &model.TChannelErrorMapping{
		ChannelCode:   chCode,
		BizType:       bizType,
		RawCode:       rawCode,
		StdCode:       stdCode,
		ErrorCategory: errCat,
		IsFinalFail:   boolToInt64(in.IsFinalFail),
		AllowFailover: boolToInt64(in.AllowFailover),
		I18nKey:       strings.TrimSpace(in.I18NKey),
		Remark:        strings.TrimSpace(in.Remark),
	}

	action := "CREATE"
	var beforeSnap string
	if existing == nil {
		res, err := l.svcCtx.ErrorMappingModel.Insert(l.ctx, row)
		if err != nil {
			return nil, status.Errorf(codes.Internal, "insert error mapping failed: %v", err)
		}
		if id, err := res.LastInsertId(); err == nil {
			row.Id = id
		}
	} else {
		action = "UPDATE"
		if b, err := json.Marshal(existing); err == nil {
			beforeSnap = string(b)
		}
		row.Id = existing.Id
		if err := l.svcCtx.ErrorMappingModel.Update(l.ctx, row); err != nil {
			return nil, status.Errorf(codes.Internal, "update error mapping failed: %v", err)
		}
	}

	if l.svcCtx.ConfigCache != nil {
		_ = l.svcCtx.ConfigCache.InvalidateErrorMappings(l.ctx, chCode, "upsert_error_mapping:"+rawCode)
	}
	if l.svcCtx.AuditLogModel != nil {
		afterBytes, _ := json.Marshal(row)
		_, _ = l.svcCtx.AuditLogModel.Insert(l.ctx, &model.TChannelAuditLog{
			TargetType:    5,
			TargetId:      row.Id,
			ChannelCode:   chCode,
			Action:        action,
			BeforeData:    nullString(beforeSnap),
			AfterData:     nullString(string(afterBytes)),
			TriggerSource: 2,
			OperatorId:    int64(in.OperatorId),
			Reason:        row.Remark,
		})
	}

	if reloaded, err := l.svcCtx.ErrorMappingModel.FindOne(l.ctx, row.Id); err == nil && reloaded != nil {
		row = reloaded
	}
	return &pb.UpsertErrorMappingResp{Mapping: buildErrorMappingInfo(row)}, nil
}
