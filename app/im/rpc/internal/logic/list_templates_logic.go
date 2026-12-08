package logic

import (
	"context"
	"strings"
	"time"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/im/model"
	"trade_go/app/im/rpc/internal/svc"
	"trade_go/app/im/rpc/pb"
)

// ListTemplatesLogic 查询多语言 IM 消息与交互卡片模板配置（t_im_template）。
type ListTemplatesLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewListTemplatesLogic 创建 IM 模板查询处理器。
func NewListTemplatesLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListTemplatesLogic {
	return &ListTemplatesLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ListTemplates 按场景、平台、语言与状态筛选返回 IM 消息模板列表。
func (l *ListTemplatesLogic) ListTemplates(in *pb.ListTemplatesReq) (*pb.ListTemplatesResp, error) {
	var conds []string
	var args []any
	if sc := strings.ToUpper(strings.TrimSpace(in.SceneCode)); sc != "" {
		conds = append(conds, "`scene_code` = ?")
		args = append(args, sc)
	}
	if in.FilterPlatform || in.ImPlatform > 0 {
		conds = append(conds, "`im_platform` = ?")
		args = append(args, in.ImPlatform)
	}
	if loc := strings.TrimSpace(in.Locale); loc != "" {
		conds = append(conds, "`locale` = ?")
		args = append(args, loc)
	}
	if in.Status > 0 {
		conds = append(conds, "`status` = ?")
		args = append(args, in.Status)
	}
	where := ""
	if len(conds) > 0 {
		where = "WHERE " + strings.Join(conds, " AND ")
	}
	var rows []model.TImTemplate
	query := "SELECT `id`,`scene_code`,`im_platform`,`locale`,`title_tpl`,`body_tpl`,`version`,`status`,`updated_by`,`created_at`,`updated_at` FROM `t_im_template` " + where + " ORDER BY `scene_code` ASC, `im_platform` ASC, `locale` ASC LIMIT 200"
	if err := l.svcCtx.DB.QueryRowsCtx(l.ctx, &rows, query, args...); err != nil {
		return nil, status.Errorf(codes.Internal, "list im templates: %v", err)
	}
	items := make([]*pb.IMTemplateInfo, 0, len(rows))
	for i := range rows {
		items = append(items, templateToPB(&rows[i]))
	}
	return &pb.ListTemplatesResp{Items: items}, nil
}

func templateToPB(r *model.TImTemplate) *pb.IMTemplateInfo {
	return &pb.IMTemplateInfo{
		Id:         uint64(r.Id),
		SceneCode:  r.SceneCode,
		ImPlatform: int32(r.ImPlatform),
		Locale:     r.Locale,
		TitleTpl:   r.TitleTpl,
		BodyTpl:    r.BodyTpl.String,
		Version:    uint32(r.Version),
		Status:     int32(r.Status),
		UpdatedBy:  uint64(r.UpdatedBy),
		UpdatedAt:  r.UpdatedAt.UTC().Format(time.RFC3339),
	}
}
