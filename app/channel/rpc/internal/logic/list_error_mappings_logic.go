package logic

import (
	"context"
	"strings"
	"time"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/charliswen/trade_go/app/channel/model"
	"github.com/charliswen/trade_go/app/channel/rpc/internal/svc"
	"github.com/charliswen/trade_go/app/channel/rpc/pb"
)

// ListErrorMappingsLogic 负责查询指定通道的上游错误码标准化映射清单。
type ListErrorMappingsLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewListErrorMappingsLogic 创建错误码映射查询处理器。
func NewListErrorMappingsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListErrorMappingsLogic {
	return &ListErrorMappingsLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ListErrorMappings 按通道编码、业务类型与原始错误码筛选 t_channel_error_mapping。
func (l *ListErrorMappingsLogic) ListErrorMappings(in *pb.ListErrorMappingsReq) (*pb.ListErrorMappingsResp, error) {
	where := make([]string, 0, 3)
	args := make([]any, 0, 3)
	if ch := strings.TrimSpace(in.ChannelCode); ch != "" {
		where = append(where, "`channel_code` = ?")
		args = append(args, ch)
	}
	if in.BizType > 0 {
		where = append(where, "`biz_type` = ?")
		args = append(args, in.BizType)
	}
	if rc := strings.TrimSpace(in.RawCode); rc != "" {
		where = append(where, "`raw_code` = ?")
		args = append(args, rc)
	}

	q := "SELECT `id`,`channel_code`,`biz_type`,`raw_code`,`std_code`,`error_category`,`is_final_fail`,`allow_failover`," +
		"`i18n_key`,`remark`,`created_at`,`updated_at` FROM `t_channel_error_mapping`"
	if len(where) > 0 {
		q += " WHERE " + strings.Join(where, " AND ")
	}
	q += " ORDER BY `channel_code` ASC, `biz_type` ASC, `id` ASC"

	var rows []model.TChannelErrorMapping
	if err := l.svcCtx.DB.QueryRowsCtx(l.ctx, &rows, q, args...); err != nil {
		return nil, status.Errorf(codes.Internal, "query error mappings failed: %v", err)
	}

	items := make([]*pb.ChannelErrorMappingInfo, 0, len(rows))
	for i := range rows {
		items = append(items, buildErrorMappingInfo(&rows[i]))
	}
	return &pb.ListErrorMappingsResp{Items: items}, nil
}

func buildErrorMappingInfo(r *model.TChannelErrorMapping) *pb.ChannelErrorMappingInfo {
	if r == nil {
		return nil
	}
	return &pb.ChannelErrorMappingInfo{
		Id:            uint64(r.Id),
		ChannelCode:   r.ChannelCode,
		BizType:       int32(r.BizType),
		RawCode:       r.RawCode,
		StdCode:       r.StdCode,
		ErrorCategory: int32(r.ErrorCategory),
		IsFinalFail:   r.IsFinalFail == 1,
		AllowFailover: r.AllowFailover == 1,
		I18NKey:       r.I18nKey,
		Remark:        r.Remark,
		CreatedAt:     r.CreatedAt.UTC().Format(time.RFC3339),
	}
}
