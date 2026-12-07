package logic

import (
	"context"
	"strings"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/im/model"
	"trade_go/app/im/rpc/internal/svc"
	"trade_go/app/im/rpc/pb"
)

// ListBotsLogic 查询已配置的 IM 机器人列表（脱敏返回，不含密文与明文 Token）。
type ListBotsLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewListBotsLogic 创建机器人列表查询处理器。
func NewListBotsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListBotsLogic {
	return &ListBotsLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ListBots 按平台与状态查询 t_im_bot。
func (l *ListBotsLogic) ListBots(in *pb.ListBotsReq) (*pb.ListBotsResp, error) {
	var conds []string
	var args []any
	if in.ImPlatform > 0 {
		conds = append(conds, "`im_platform` = ?")
		args = append(args, in.ImPlatform)
	}
	if in.Status > 0 {
		conds = append(conds, "`status` = ?")
		args = append(args, in.Status)
	}
	where := ""
	if len(conds) > 0 {
		where = "WHERE " + strings.Join(conds, " AND ")
	}
	var rows []model.TImBot
	if err := l.svcCtx.DB.QueryRowsCtx(l.ctx, &rows,
		"SELECT `id`,`bot_code`,`bot_name`,`im_platform`,`bot_username`,`webhook_url`,`secret_ciphertext`,`proxy_url`,`status`,`remark`,`created_by`,`updated_by`,`created_at`,`updated_at` FROM `t_im_bot` "+where+" ORDER BY `id` DESC LIMIT 200",
		args...,
	); err != nil {
		return nil, status.Errorf(codes.Internal, "list im bots: %v", err)
	}
	items := make([]*pb.IMBotInfo, 0, len(rows))
	for i := range rows {
		items = append(items, botToPB(&rows[i]))
	}
	return &pb.ListBotsResp{Items: items}, nil
}
