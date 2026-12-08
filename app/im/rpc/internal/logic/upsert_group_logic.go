package logic

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/im/model"
	"trade_go/app/im/rpc/internal/svc"
	"trade_go/app/im/rpc/pb"
)

// UpsertGroupLogic 维护运营告警群与商户服务群绑定配置、指令开关及审批成员白名单。
type UpsertGroupLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewUpsertGroupLogic 创建 IM 群配置维护处理器。
func NewUpsertGroupLogic(ctx context.Context, svcCtx *svc.ServiceContext) *UpsertGroupLogic {
	return &UpsertGroupLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// UpsertGroup 按 group_code 新增或更新 t_im_group。
func (l *UpsertGroupLogic) UpsertGroup(in *pb.UpsertGroupReq) (*pb.UpsertGroupResp, error) {
	groupCode := strings.TrimSpace(in.GroupCode)
	groupName := strings.TrimSpace(in.GroupName)
	chatID := strings.TrimSpace(in.ExternalChatId)
	if groupCode == "" || groupName == "" || chatID == "" || in.BotId == 0 {
		return nil, status.Error(codes.InvalidArgument, "group_code, group_name, bot_id and external_chat_id are required")
	}
	gType := int64(in.GroupType)
	if gType < 1 || gType > 3 {
		gType = 1
	}
	plat := int64(in.ImPlatform)
	if plat < 1 || plat > 4 {
		plat = 1
	}
	loc := strings.TrimSpace(in.Locale)
	if loc == "" {
		loc = "zh-CN"
	}
	st := int64(in.Status)
	if st != 1 && st != 2 {
		st = 1
	}
	boolToInt := func(b bool) int64 {
		if b {
			return 1
		}
		return 0
	}

	existing, err := l.svcCtx.GroupModel.FindOneByGroupCode(l.ctx, groupCode)
	if err != nil && !errors.Is(err, model.ErrNotFound) {
		return nil, status.Errorf(codes.Internal, "query im group: %v", err)
	}
	if existing != nil {
		existing.GroupName = groupName
		existing.GroupType = gType
		existing.ImPlatform = plat
		existing.BotId = int64(in.BotId)
		existing.ExternalChatId = chatID
		existing.MerchantId = int64(in.MerchantId)
		existing.ChannelCode = strings.TrimSpace(in.ChannelCode)
		existing.Locale = loc
		existing.SubscribedScenes = strings.TrimSpace(in.SubscribedScenes)
		existing.EnableBalanceQuery = boolToInt(in.EnableBalanceQuery)
		existing.EnableOrderQuery = boolToInt(in.EnableOrderQuery)
		existing.EnableSuccessRate = boolToInt(in.EnableSuccessRate)
		existing.EnableFailReason = boolToInt(in.EnableFailReason)
		existing.EnablePayoutConfirm = boolToInt(in.EnablePayoutConfirm)
		existing.EnableDepositCmd = boolToInt(in.EnableDepositCmd)
		existing.AuthorizedUsers = sql.NullString{String: strings.TrimSpace(in.AuthorizedUsers), Valid: strings.TrimSpace(in.AuthorizedUsers) != ""}
		existing.Status = st
		existing.Remark = truncateStr(strings.TrimSpace(in.Remark), 250)
		existing.UpdatedBy = int64(in.OperatorId)
		if err := l.svcCtx.GroupModel.Update(l.ctx, existing); err != nil {
			return nil, status.Errorf(codes.Internal, "update im group: %v", err)
		}
		return &pb.UpsertGroupResp{Group: groupToPB(existing)}, nil
	}

	row := &model.TImGroup{
		GroupCode:           groupCode,
		GroupName:           groupName,
		GroupType:           gType,
		ImPlatform:          plat,
		BotId:               int64(in.BotId),
		ExternalChatId:      chatID,
		MerchantId:          int64(in.MerchantId),
		ChannelCode:         strings.TrimSpace(in.ChannelCode),
		Locale:              loc,
		SubscribedScenes:    strings.TrimSpace(in.SubscribedScenes),
		EnableBalanceQuery:  boolToInt(in.EnableBalanceQuery),
		EnableOrderQuery:    boolToInt(in.EnableOrderQuery),
		EnableSuccessRate:   boolToInt(in.EnableSuccessRate),
		EnableFailReason:    boolToInt(in.EnableFailReason),
		EnablePayoutConfirm: boolToInt(in.EnablePayoutConfirm),
		EnableDepositCmd:    boolToInt(in.EnableDepositCmd),
		AuthorizedUsers:     sql.NullString{String: strings.TrimSpace(in.AuthorizedUsers), Valid: strings.TrimSpace(in.AuthorizedUsers) != ""},
		Status:              st,
		Remark:              truncateStr(strings.TrimSpace(in.Remark), 250),
		UpdatedBy:           int64(in.OperatorId),
	}
	res, err := l.svcCtx.GroupModel.Insert(l.ctx, row)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "insert im group: %v", err)
	}
	if id, idErr := res.LastInsertId(); idErr == nil {
		row.Id = id
	}
	return &pb.UpsertGroupResp{Group: groupToPB(row)}, nil
}

func groupToPB(r *model.TImGroup) *pb.IMGroupInfo {
	return &pb.IMGroupInfo{
		Id:                  uint64(r.Id),
		GroupCode:           r.GroupCode,
		GroupName:           r.GroupName,
		GroupType:           int32(r.GroupType),
		ImPlatform:          int32(r.ImPlatform),
		ExternalChatId:      r.ExternalChatId,
		MerchantId:          uint64(r.MerchantId),
		Locale:              r.Locale,
		Status:              int32(r.Status),
		BotId:               uint64(r.BotId),
		ChannelCode:         r.ChannelCode,
		SubscribedScenes:    r.SubscribedScenes,
		EnableBalanceQuery:  r.EnableBalanceQuery == 1,
		EnableOrderQuery:    r.EnableOrderQuery == 1,
		EnableSuccessRate:   r.EnableSuccessRate == 1,
		EnableFailReason:    r.EnableFailReason == 1,
		EnablePayoutConfirm: r.EnablePayoutConfirm == 1,
		EnableDepositCmd:    r.EnableDepositCmd == 1,
		AuthorizedUsers:     r.AuthorizedUsers.String,
		Remark:              r.Remark,
	}
}
