package logic

import (
	"context"
	"errors"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/ops/model"
	"trade_go/app/ops/rpc/internal/svc"
	"trade_go/app/ops/rpc/pb"
)

// SetDefaultDomainLogic 实现同类型同国家主域名的原子切换。
type SetDefaultDomainLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewSetDefaultDomainLogic 创建主域名切换逻辑实例。
func NewSetDefaultDomainLogic(ctx context.Context, svcCtx *svc.ServiceContext) *SetDefaultDomainLogic {
	return &SetDefaultDomainLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// SetDefaultDomain 将目标启用域名设为同类型、同国家的唯一默认主域名，并广播跨服务热更新。
func (l *SetDefaultDomainLogic) SetDefaultDomain(in *pb.SetDefaultDomainReq) (*pb.SetDefaultDomainResp, error) {
	if in.GetId() <= 0 {
		return nil, invalidArg("id is required")
	}
	row, err := l.svcCtx.DomainModel.FindOne(l.ctx, in.GetId())
	if err != nil {
		if errors.Is(err, model.ErrNotFound) {
			return nil, status.Errorf(codes.NotFound, "domain id=%d not found", in.GetId())
		}
		return nil, err
	}
	if row.Status != 1 {
		return nil, status.Error(codes.FailedPrecondition, "停用状态的域名不可设为默认主域名，请先启用")
	}

	beforeSnap := domainAuditSnapshot(row)
	if err := clearSiblingDefaults(l.ctx, l.svcCtx, row.DomainType, row.CountryCode, row.Id); err != nil {
		return nil, err
	}
	if row.IsDefault != 1 {
		row.IsDefault = 1
		if err := l.svcCtx.DomainModel.Update(l.ctx, row); err != nil {
			return nil, err
		}
	}

	_ = l.svcCtx.OpsCache.InvalidateDomains(l.ctx, "set_default_domain:"+row.DomainName)
	writeAuditLog(l.ctx, l.svcCtx, "domain.set_default", "domain", row.DomainName, in.GetOperator(), "切换默认主域名", beforeSnap, domainAuditSnapshot(row))

	return &pb.SetDefaultDomainResp{
		Domain: domainModelToPB(row),
	}, nil
}
