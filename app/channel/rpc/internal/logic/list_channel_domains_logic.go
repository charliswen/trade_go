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
)

// ListChannelDomainsLogic 查询通道域名池配置（t_channel_domain_pool），支持按域名类型、国家与状态筛选。
type ListChannelDomainsLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewListChannelDomainsLogic 创建域名池查询处理器。
func NewListChannelDomainsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListChannelDomainsLogic {
	return &ListChannelDomainsLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ListChannelDomains 返回符合筛选条件的域名池记录列表。
func (l *ListChannelDomainsLogic) ListChannelDomains(in *pb.ListChannelDomainsReq) (*pb.ListChannelDomainsResp, error) {
	where := sq.And{}
	if in.DomainType > 0 {
		where = append(where, sq.Eq{"domain_type": in.DomainType})
	}
	if in.Status > 0 {
		where = append(where, sq.Eq{"status": in.Status})
	}
	if country := strings.ToUpper(strings.TrimSpace(in.CountryCode)); country != "" {
		where = append(where, sq.Eq{"country_code": country})
	}

	sqlStr, args, err := sq.Select(
		"`id`", "`domain_name`", "`domain_type`", "`domain_url`",
		"`country_code`", "`status`", "`remark`", "`created_at`", "`updated_at`",
	).From("`t_channel_domain_pool`").
		Where(where).
		OrderBy("`domain_type` ASC", "`id` ASC").
		ToSql()
	if err != nil {
		return nil, status.Errorf(codes.Internal, "build domain query failed: %v", err)
	}

	var rows []model.TChannelDomainPool
	if err := l.svcCtx.DB.QueryRowsCtx(l.ctx, &rows, sqlStr, args...); err != nil {
		return nil, status.Errorf(codes.Internal, "query channel domains failed: %v", err)
	}

	items := make([]*pb.ChannelDomainInfo, 0, len(rows))
	for i := range rows {
		items = append(items, buildChannelDomainInfo(&rows[i]))
	}
	return &pb.ListChannelDomainsResp{Items: items}, nil
}

func buildChannelDomainInfo(row *model.TChannelDomainPool) *pb.ChannelDomainInfo {
	if row == nil {
		return nil
	}
	return &pb.ChannelDomainInfo{
		Id:          uint64(row.Id),
		DomainName:  row.DomainName,
		DomainType:  int32(row.DomainType),
		DomainUrl:   row.DomainUrl,
		CountryCode: row.CountryCode,
		Status:      int32(row.Status),
		Remark:      row.Remark,
		CreatedAt:   row.CreatedAt.UTC().Format(time.RFC3339),
	}
}
