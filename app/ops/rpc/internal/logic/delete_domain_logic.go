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

// DeleteDomainLogic 实现平台域名的安全删除（默认主域名受保护禁止直接删除）。
type DeleteDomainLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewDeleteDomainLogic 创建域名删除逻辑实例。
func NewDeleteDomainLogic(ctx context.Context, svcCtx *svc.ServiceContext) *DeleteDomainLogic {
	return &DeleteDomainLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// DeleteDomain 删除非主域名记录并同步广播缓存失效与审计留痕。
func (l *DeleteDomainLogic) DeleteDomain(in *pb.DeleteDomainReq) (*pb.DeleteDomainResp, error) {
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
	if row.IsDefault == 1 {
		return nil, status.Error(codes.FailedPrecondition, "默认主域名禁止直接删除，请先将其他启用域名设为主域名")
	}

	beforeSnap := domainAuditSnapshot(row)
	if err := l.svcCtx.DomainModel.Delete(l.ctx, row.Id); err != nil {
		return nil, err
	}

	_ = l.svcCtx.OpsCache.InvalidateDomains(l.ctx, "delete_domain:"+row.DomainName)
	writeAuditLog(l.ctx, l.svcCtx, "domain.delete", "domain", row.DomainName, in.GetOperator(), "删除备用域名", beforeSnap, nil)

	return &pb.DeleteDomainResp{Deleted: true}, nil
}
