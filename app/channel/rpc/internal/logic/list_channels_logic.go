package logic

import (
	"context"
	"strings"
	"time"

	sq "github.com/Masterminds/squirrel"
	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/charliswen/trade_go/app/channel/model"
	"github.com/charliswen/trade_go/app/channel/rpc/internal/svc"
	"github.com/charliswen/trade_go/app/channel/rpc/pb"
	"github.com/charliswen/trade_go/pkg/dbx"
)

// ListChannelsLogic 处理后台上游通道列表分页查询。
type ListChannelsLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewListChannelsLogic 创建通道列表查询逻辑处理器。
func NewListChannelsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListChannelsLogic {
	return &ListChannelsLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ListChannels 支持按状态与关键词（通道编码/名称/适配器编码）分页检索通道档案。
func (l *ListChannelsLogic) ListChannels(in *pb.ListChannelsReq) (*pb.ListChannelsResp, error) {
	_, size, offset := (dbx.PageReq{Page: in.Page, PageSize: in.PageSize}).Normalize()

	cond := sq.And{}
	if in.Status > 0 {
		cond = append(cond, sq.Eq{"status": in.Status})
	}
	if kw := strings.TrimSpace(in.Keyword); kw != "" {
		like := "%" + kw + "%"
		cond = append(cond, sq.Or{
			sq.Like{"channel_code": like},
			sq.Like{"channel_name": like},
			sq.Like{"adapter_code": like},
		})
	}

	countSQL, countArgs, err := dbx.Builder().Select("COUNT(*)").From("t_channel").Where(cond).ToSql()
	if err != nil {
		return nil, status.Errorf(codes.Internal, "build count sql failed: %v", err)
	}
	var total int64
	if err := l.svcCtx.DB.QueryRowCtx(l.ctx, &total, countSQL, countArgs...); err != nil {
		return nil, status.Errorf(codes.Internal, "count channels failed: %v", err)
	}
	if total == 0 {
		return &pb.ListChannelsResp{Total: 0}, nil
	}

	listSQL, listArgs, err := dbx.Builder().
		Select("id", "channel_code", "channel_name", "channel_type", "adapter_code", "env",
			"api_base_url", "callback_domain", "callback_token", "return_domain", "checkout_domain",
			"webhook_ip_whitelist", "timeout_ms", "support_partial_auto_refund", "sync_order",
			"check_bill", "check_bill_time", "status", "remark", "created_at", "updated_at").
		From("t_channel").
		Where(cond).
		OrderBy("id DESC").
		Limit(size).
		Offset(offset).
		ToSql()
	if err != nil {
		return nil, status.Errorf(codes.Internal, "build list sql failed: %v", err)
	}
	var rows []*model.TChannel
	if err := l.svcCtx.DB.QueryRowsCtx(l.ctx, &rows, listSQL, listArgs...); err != nil {
		return nil, status.Errorf(codes.Internal, "list channels failed: %v", err)
	}

	items := make([]*pb.ChannelInfo, 0, len(rows))
	for _, r := range rows {
		items = append(items, &pb.ChannelInfo{
			Id:                       uint64(r.Id),
			ChannelCode:              r.ChannelCode,
			ChannelName:              r.ChannelName,
			ChannelType:              int32(r.ChannelType),
			AdapterCode:              r.AdapterCode,
			CallbackDomain:           r.CallbackDomain,
			ReturnDomain:             r.ReturnDomain,
			SupportPartialAutoRefund: r.SupportPartialAutoRefund == 1,
			Status:                   int32(r.Status),
			CreatedAt:                r.CreatedAt.UTC().Format(time.RFC3339),
		})
	}
	return &pb.ListChannelsResp{Total: total, Items: items}, nil
}
