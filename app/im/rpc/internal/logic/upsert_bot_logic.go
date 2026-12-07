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
	"trade_go/pkg/httpx"
)

// UpsertBotLogic 维护 Telegram / Lark / Slack / Webhook 机器人配置（密钥经 AEAD 加密落库，不回显明文）。
type UpsertBotLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewUpsertBotLogic 创建 IM 机器人维护处理器。
func NewUpsertBotLogic(ctx context.Context, svcCtx *svc.ServiceContext) *UpsertBotLogic {
	return &UpsertBotLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// UpsertBot 按 bot_code 新增或更新 t_im_bot。
func (l *UpsertBotLogic) UpsertBot(in *pb.UpsertBotReq) (*pb.UpsertBotResp, error) {
	botCode := strings.TrimSpace(in.BotCode)
	botName := strings.TrimSpace(in.BotName)
	if botCode == "" || botName == "" || in.ImPlatform < 1 || in.ImPlatform > 4 {
		return nil, status.Error(codes.InvalidArgument, "bot_code, bot_name and valid im_platform (1..4) are required")
	}
	webhookURL := strings.TrimSpace(in.WebhookUrl)
	if webhookURL != "" {
		if err := httpx.ValidateOutboundURL(webhookURL, l.svcCtx.OutboundURLOpts); err != nil {
			return nil, status.Errorf(codes.InvalidArgument, "invalid webhook_url: %v", err)
		}
	}
	st := int64(in.Status)
	if st != 1 && st != 2 {
		st = 1
	}

	var cipherStr sql.NullString
	if plain := strings.TrimSpace(in.SecretPlain); plain != "" {
		enc, err := l.svcCtx.AEAD.Encrypt([]byte(plain))
		if err != nil {
			return nil, status.Errorf(codes.Internal, "encrypt bot secret: %v", err)
		}
		cipherStr = sql.NullString{String: enc, Valid: true}
	}

	existing, err := l.svcCtx.BotModel.FindOneByBotCode(l.ctx, botCode)
	if err != nil && !errors.Is(err, model.ErrNotFound) {
		return nil, status.Errorf(codes.Internal, "query im bot: %v", err)
	}
	if existing != nil {
		existing.BotName = botName
		existing.ImPlatform = int64(in.ImPlatform)
		existing.BotUsername = strings.TrimSpace(in.BotUsername)
		existing.WebhookUrl = strings.TrimSpace(in.WebhookUrl)
		if cipherStr.Valid {
			existing.SecretCiphertext = cipherStr
		}
		existing.ProxyUrl = strings.TrimSpace(in.ProxyUrl)
		existing.Status = st
		existing.Remark = truncateStr(strings.TrimSpace(in.Remark), 250)
		existing.UpdatedBy = int64(in.OperatorId)
		if err := l.svcCtx.BotModel.Update(l.ctx, existing); err != nil {
			return nil, status.Errorf(codes.Internal, "update im bot: %v", err)
		}
		return &pb.UpsertBotResp{Bot: botToPB(existing)}, nil
	}

	row := &model.TImBot{
		BotCode:          botCode,
		BotName:          botName,
		ImPlatform:       int64(in.ImPlatform),
		BotUsername:      strings.TrimSpace(in.BotUsername),
		WebhookUrl:       strings.TrimSpace(in.WebhookUrl),
		SecretCiphertext: cipherStr,
		ProxyUrl:         strings.TrimSpace(in.ProxyUrl),
		Status:           st,
		Remark:           truncateStr(strings.TrimSpace(in.Remark), 250),
		CreatedBy:        int64(in.OperatorId),
		UpdatedBy:        int64(in.OperatorId),
	}
	res, err := l.svcCtx.BotModel.Insert(l.ctx, row)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "insert im bot: %v", err)
	}
	if id, idErr := res.LastInsertId(); idErr == nil {
		row.Id = id
	}
	return &pb.UpsertBotResp{Bot: botToPB(row)}, nil
}

func botToPB(r *model.TImBot) *pb.IMBotInfo {
	return &pb.IMBotInfo{
		Id:          uint64(r.Id),
		BotCode:     r.BotCode,
		BotName:     r.BotName,
		ImPlatform:  int32(r.ImPlatform),
		BotUsername: r.BotUsername,
		WebhookUrl:  r.WebhookUrl,
		ProxyUrl:    r.ProxyUrl,
		HasSecret:   r.SecretCiphertext.Valid && strings.TrimSpace(r.SecretCiphertext.String) != "",
		Status:      int32(r.Status),
		Remark:      r.Remark,
	}
}
