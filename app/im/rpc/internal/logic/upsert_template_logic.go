package logic

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/im/model"
	"trade_go/app/im/rpc/internal/svc"
	"trade_go/app/im/rpc/pb"
)

// UpsertTemplateLogic 新增或更新多语言 IM 消息模板（更新时自动递增 version）。
type UpsertTemplateLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewUpsertTemplateLogic 创建 IM 模板维护处理器。
func NewUpsertTemplateLogic(ctx context.Context, svcCtx *svc.ServiceContext) *UpsertTemplateLogic {
	return &UpsertTemplateLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// UpsertTemplate 按 (scene_code, im_platform, locale) 新增或更新 t_im_template。
func (l *UpsertTemplateLogic) UpsertTemplate(in *pb.UpsertTemplateReq) (*pb.UpsertTemplateResp, error) {
	sceneCode := strings.ToUpper(strings.TrimSpace(in.SceneCode))
	titleTpl := strings.TrimSpace(in.TitleTpl)
	bodyTpl := strings.TrimSpace(in.BodyTpl)
	if sceneCode == "" || titleTpl == "" || bodyTpl == "" {
		return nil, status.Error(codes.InvalidArgument, "scene_code, title_tpl and body_tpl are required")
	}
	if in.ImPlatform < 0 || in.ImPlatform > 4 {
		return nil, status.Error(codes.InvalidArgument, "im_platform must be between 0 and 4")
	}
	locale := strings.TrimSpace(in.Locale)
	if locale == "" {
		locale = "zh-CN"
	}
	st := int64(in.Status)
	if st == 0 {
		st = 1
	}
	if st != 1 && st != 2 {
		return nil, status.Error(codes.InvalidArgument, "status must be 1 or 2")
	}

	existing, err := l.svcCtx.TemplateModel.FindOneBySceneCodeImPlatformLocale(l.ctx, sceneCode, int64(in.ImPlatform), locale)
	if err != nil && !errors.Is(err, model.ErrNotFound) {
		return nil, status.Errorf(codes.Internal, "query im template: %v", err)
	}
	if existing != nil {
		existing.TitleTpl = truncateStr(titleTpl, 250)
		existing.BodyTpl = sql.NullString{String: bodyTpl, Valid: true}
		existing.Version++
		existing.Status = st
		existing.UpdatedBy = int64(in.OperatorId)
		existing.UpdatedAt = time.Now().UTC()
		if err := l.svcCtx.TemplateModel.Update(l.ctx, existing); err != nil {
			return nil, status.Errorf(codes.Internal, "update im template: %v", err)
		}
		return &pb.UpsertTemplateResp{Template: templateToPB(existing)}, nil
	}

	row := &model.TImTemplate{
		SceneCode:  sceneCode,
		ImPlatform: int64(in.ImPlatform),
		Locale:     locale,
		TitleTpl:   truncateStr(titleTpl, 250),
		BodyTpl:    sql.NullString{String: bodyTpl, Valid: true},
		Version:    1,
		Status:     st,
		UpdatedBy:  int64(in.OperatorId),
		UpdatedAt:  time.Now().UTC(),
	}
	res, err := l.svcCtx.TemplateModel.Insert(l.ctx, row)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "insert im template: %v", err)
	}
	if id, idErr := res.LastInsertId(); idErr == nil {
		row.Id = id
	}
	return &pb.UpsertTemplateResp{Template: templateToPB(row)}, nil
}
