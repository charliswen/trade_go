package logic

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/im/command"
	"trade_go/app/im/model"
	"trade_go/app/im/rpc/internal/svc"
	"trade_go/app/im/rpc/pb"
	"trade_go/pkg/idgen"
)

// SendMessageLogic 负责按群分组编码幂等推送 IM 告警/通知消息，支持模板渲染与 Webhook/Telegram 实时投递。
type SendMessageLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewSendMessageLogic 创建 IM 消息投递处理器。
func NewSendMessageLogic(ctx context.Context, svcCtx *svc.ServiceContext) *SendMessageLogic {
	return &SendMessageLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// SendMessage 按 idempotency_key 防刷屏，渲染模板并向绑定机器人实时投递，结果落库 t_im_message_task。
func (l *SendMessageLogic) SendMessage(in *pb.SendMessageReq) (*pb.SendMessageResp, error) {
	groupCode := strings.TrimSpace(in.GroupCode)
	sceneCode := strings.TrimSpace(in.SceneCode)
	if groupCode == "" {
		return nil, status.Error(codes.InvalidArgument, "group_code is required")
	}

	idemKey := strings.TrimSpace(in.IdempotencyKey)
	if idemKey == "" {
		idemKey = fmt.Sprintf("%s:%s:%d", groupCode, sceneCode, time.Now().UnixNano())
	}
	if existing, err := l.svcCtx.MessageTaskModel.FindOneByIdempotencyKey(l.ctx, idemKey); err == nil && existing != nil {
		return &pb.SendMessageResp{MsgNo: existing.MsgNo, Status: int32(existing.Status)}, nil
	} else if err != nil && !errors.Is(err, model.ErrNotFound) {
		return nil, status.Errorf(codes.Internal, "check existing im message: %v", err)
	}

	grp, err := l.svcCtx.GroupModel.FindOneByGroupCode(l.ctx, groupCode)
	if err != nil {
		if errors.Is(err, model.ErrNotFound) {
			return nil, status.Errorf(codes.NotFound, "im group %q not found", groupCode)
		}
		return nil, status.Errorf(codes.Internal, "query im group: %v", err)
	}
	if grp.Status != 1 {
		return nil, status.Errorf(codes.FailedPrecondition, "im group %q is disabled", groupCode)
	}

	title := strings.TrimSpace(in.Title)
	content := strings.TrimSpace(in.Content)
	if (title == "" || content == "") && sceneCode != "" {
		var vars map[string]any
		if strings.TrimSpace(in.TemplateVarsJson) != "" {
			_ = json.Unmarshal([]byte(in.TemplateVarsJson), &vars)
		}
		tpl := l.findTemplate(sceneCode, grp.ImPlatform, grp.Locale)
		if tpl != nil {
			if title == "" {
				title = command.RenderTemplate(tpl.TitleTpl, vars)
			}
			if content == "" {
				content = command.RenderTemplate(tpl.BodyTpl.String, vars)
			}
		}
	}

	sev := int64(in.Severity)
	if sev <= 0 {
		sev = 1
	}
	msgNo := l.svcCtx.IDGen.Next(idgen.PrefixNotifyIM)
	now := time.Now().UTC()
	task := &model.TImMessageTask{
		MsgNo:          msgNo,
		IdempotencyKey: idemKey,
		SceneCode:      sceneCode,
		Severity:       sev,
		GroupId:        grp.Id,
		ImPlatform:     grp.ImPlatform,
		ExternalChatId: grp.ExternalChatId,
		BizRefNo:       strings.TrimSpace(in.BizRefNo),
		Title:          truncateStr(title, 250),
		Content:        sql.NullString{String: content, Valid: content != ""},
		Status:         1, // 1: 待发送
		NextRetryAt:    now,
	}
	res, err := l.svcCtx.MessageTaskModel.Insert(l.ctx, task)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "insert im message task: %v", err)
	}
	if id, idErr := res.LastInsertId(); idErr == nil {
		task.Id = id
	}

	deliverTaskMessage(l.ctx, l.svcCtx, grp, task, now)

	return &pb.SendMessageResp{MsgNo: msgNo, Status: int32(task.Status)}, nil
}

func (l *SendMessageLogic) findTemplate(sceneCode string, platform int64, locale string) *model.TImTemplate {
	if locale == "" {
		locale = "zh-CN"
	}
	for _, plat := range []int64{platform, 0} {
		for _, loc := range []string{locale, "zh-CN"} {
			if tpl, err := l.svcCtx.TemplateModel.FindOneBySceneCodeImPlatformLocale(l.ctx, sceneCode, plat, loc); err == nil && tpl != nil && tpl.Status == 1 {
				return tpl
			}
		}
	}
	return nil
}

func truncateStr(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen]
}

func normalizePage(page, pageSize int64) (int64, int64) {
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = 20
	}
	if pageSize > 200 {
		pageSize = 200
	}
	return page, pageSize
}
