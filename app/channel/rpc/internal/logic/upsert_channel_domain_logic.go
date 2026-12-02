package logic

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"strings"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/charliswen/trade_go/app/channel/model"
	"github.com/charliswen/trade_go/app/channel/rpc/internal/svc"
	"github.com/charliswen/trade_go/app/channel/rpc/pb"
	"github.com/charliswen/trade_go/pkg/payutil"
)

// UpsertChannelDomainLogic 处理管理后台新增或更新通道域名池配置（t_channel_domain_pool），
// 落库后立即广播全集群淘汰域名池与通道凭据 L1 缓存，实现零重启热更新。
type UpsertChannelDomainLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewUpsertChannelDomainLogic 创建通道域名池写入处理器。
func NewUpsertChannelDomainLogic(ctx context.Context, svcCtx *svc.ServiceContext) *UpsertChannelDomainLogic {
	return &UpsertChannelDomainLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// UpsertChannelDomain 新增或更新单条全局/分国家域名配置。
func (l *UpsertChannelDomainLogic) UpsertChannelDomain(in *pb.UpsertChannelDomainReq) (*pb.UpsertChannelDomainResp, error) {
	name := strings.TrimSpace(in.DomainName)
	rawURL := strings.TrimRight(strings.TrimSpace(in.DomainUrl), "/")
	if name == "" || rawURL == "" {
		return nil, status.Error(codes.InvalidArgument, "domain_name and domain_url are required")
	}
	if in.DomainType < 1 || in.DomainType > 4 {
		return nil, status.Error(codes.InvalidArgument, "domain_type must be 1 (callback), 2 (return), 3 (checkout), or 4 (gateway)")
	}
	parsed, err := url.Parse(rawURL)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return nil, status.Errorf(codes.InvalidArgument, "invalid domain_url %q: must be valid http(s):// URL", rawURL)
	}

	country := ""
	if strings.TrimSpace(in.CountryCode) != "" {
		country = payutil.NormalizeCountryCode(in.CountryCode)
		if country == "" {
			return nil, status.Errorf(codes.InvalidArgument, "invalid country_code %q", in.CountryCode)
		}
	}

	st := int64(in.Status)
	if st <= 0 {
		st = 1
	}

	existing, findErr := l.svcCtx.DomainPoolModel.FindOneByDomainName(l.ctx, name)
	if findErr != nil && !errors.Is(findErr, model.ErrNotFound) {
		return nil, status.Errorf(codes.Internal, "query domain %q failed: %v", name, findErr)
	}

	row := &model.TChannelDomainPool{
		DomainName:  name,
		DomainType:  int64(in.DomainType),
		DomainUrl:   rawURL,
		CountryCode: country,
		Status:      st,
		Remark:      strings.TrimSpace(in.Remark),
	}

	action := "CREATE"
	var beforeSnap string
	if existing == nil {
		res, insErr := l.svcCtx.DomainPoolModel.Insert(l.ctx, row)
		if insErr != nil {
			return nil, status.Errorf(codes.Internal, "insert domain %q failed: %v", name, insErr)
		}
		if id, idErr := res.LastInsertId(); idErr == nil {
			row.Id = id
		}
	} else {
		action = "UPDATE"
		if b, mErr := json.Marshal(existing); mErr == nil {
			beforeSnap = string(b)
		}
		row.Id = existing.Id
		if updErr := l.svcCtx.DomainPoolModel.Update(l.ctx, row); updErr != nil {
			return nil, status.Errorf(codes.Internal, "update domain %q failed: %v", name, updErr)
		}
	}

	// 广播全集群淘汰域名池与通道凭据 L1 缓存，零重启即时生效
	if l.svcCtx.ConfigCache != nil {
		_ = l.svcCtx.ConfigCache.InvalidateDomains(l.ctx, "upsert_domain:"+name)
	}

	if l.svcCtx.AuditLogModel != nil {
		afterBytes, _ := json.Marshal(row)
		_, _ = l.svcCtx.AuditLogModel.Insert(l.ctx, &model.TChannelAuditLog{
			TargetType:    5, // 5: t_channel_domain_pool
			TargetId:      row.Id,
			ChannelCode:   "GLOBAL_DOMAIN_POOL",
			Action:        action,
			BeforeData:    nullString(beforeSnap),
			AfterData:     nullString(string(afterBytes)),
			TriggerSource: 2,
			OperatorId:    int64(in.OperatorId),
			Reason:        row.Remark,
		})
	}

	if reloaded, err := l.svcCtx.DomainPoolModel.FindOneByDomainName(l.ctx, name); err == nil && reloaded != nil {
		row = reloaded
	}
	return &pb.UpsertChannelDomainResp{
		Domain: buildChannelDomainInfo(row),
	}, nil
}
