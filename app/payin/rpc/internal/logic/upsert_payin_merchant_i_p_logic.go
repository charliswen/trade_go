package logic

import (
	"context"
	"errors"
	"strings"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/charliswen/trade_go/app/payin/domain"
	"github.com/charliswen/trade_go/app/payin/model"
	"github.com/charliswen/trade_go/app/payin/rpc/internal/svc"
	"github.com/charliswen/trade_go/app/payin/rpc/pb"
)

// UpsertPayinMerchantIPLogic 负责新增或编辑代收 API 调用 IP/CIDR 白名单条目。
type UpsertPayinMerchantIPLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewUpsertPayinMerchantIPLogic 创建代收 API IP 白名单新增/编辑处理器。
func NewUpsertPayinMerchantIPLogic(ctx context.Context, svcCtx *svc.ServiceContext) *UpsertPayinMerchantIPLogic {
	return &UpsertPayinMerchantIPLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// UpsertPayinMerchantIP 校验单条 IPv4/IPv6 或 CIDR 后按 id=0 新增、id>0 编辑并清理新旧唯一索引缓存。
func (l *UpsertPayinMerchantIPLogic) UpsertPayinMerchantIP(in *pb.UpsertPayinMerchantIPReq) (*pb.UpsertPayinMerchantIPResp, error) {
	ipAddr, err := domain.ValidateSingleIPOrCIDR(in.IpAddr)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	st := in.Status
	if st == 0 {
		st = 1
	}
	if st != 1 && st != 2 {
		return nil, status.Error(codes.InvalidArgument, "status must be 1 (enabled) or 2 (disabled)")
	}
	remark := strings.TrimSpace(in.Remark)
	if len(remark) > 255 {
		return nil, status.Error(codes.InvalidArgument, "remark exceeds 255 characters")
	}

	if in.Id == 0 {
		if in.MerchantId == 0 {
			return nil, status.Error(codes.InvalidArgument, "merchant_id is required")
		}
		if existing, err := l.svcCtx.MerchantIPModel.FindOneByMerchantIdAppIdIpAddr(l.ctx, int64(in.MerchantId), int64(in.AppId), ipAddr); err == nil && existing != nil {
			return nil, status.Error(codes.AlreadyExists, "payin ip whitelist entry already exists")
		} else if err != nil && !errors.Is(err, model.ErrNotFound) {
			return nil, status.Errorf(codes.Internal, "check duplicate payin ip failed: %v", err)
		}

		res, err := l.svcCtx.MerchantIPModel.Insert(l.ctx, &model.TPayinMerchantIp{
			MerchantId: int64(in.MerchantId),
			AppId:      int64(in.AppId),
			IpAddr:     ipAddr,
			Status:     int64(st),
			Remark:     remark,
			CreatedBy:  int64(in.OperatorId),
			UpdatedBy:  int64(in.OperatorId),
		})
		if err != nil {
			if isDuplicateEntryErr(err) {
				return nil, status.Error(codes.AlreadyExists, "payin ip whitelist entry already exists")
			}
			return nil, status.Errorf(codes.Internal, "insert payin ip failed: %v", err)
		}
		id, err := res.LastInsertId()
		if err != nil {
			return nil, status.Errorf(codes.Internal, "read inserted payin ip id failed: %v", err)
		}
		created, err := l.svcCtx.MerchantIPModel.FindOne(l.ctx, id)
		if err != nil {
			return nil, status.Errorf(codes.Internal, "load created payin ip failed: %v", err)
		}
		return &pb.UpsertPayinMerchantIPResp{Item: toPayinMerchantIPInfo(created)}, nil
	}

	current, err := l.svcCtx.MerchantIPModel.FindOne(l.ctx, int64(in.Id))
	if err != nil {
		if errors.Is(err, model.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "payin merchant ip not found")
		}
		return nil, status.Errorf(codes.Internal, "query payin merchant ip failed: %v", err)
	}
	if in.MerchantId > 0 && int64(in.MerchantId) != current.MerchantId {
		return nil, status.Error(codes.InvalidArgument, "cannot change merchant_id of existing ip rule")
	}

	oldAppID := current.AppId
	oldIP := current.IpAddr
	newAppID := int64(in.AppId)
	if newAppID != oldAppID || ipAddr != oldIP {
		if dup, err := l.svcCtx.MerchantIPModel.FindOneByMerchantIdAppIdIpAddr(l.ctx, current.MerchantId, newAppID, ipAddr); err == nil && dup != nil && dup.Id != current.Id {
			return nil, status.Error(codes.AlreadyExists, "payin ip whitelist entry already exists")
		} else if err != nil && !errors.Is(err, model.ErrNotFound) {
			return nil, status.Errorf(codes.Internal, "check duplicate payin ip failed: %v", err)
		}
	}

	current.AppId = newAppID
	current.IpAddr = ipAddr
	current.Status = int64(st)
	current.Remark = remark
	current.UpdatedBy = int64(in.OperatorId)
	if err := l.svcCtx.MerchantIPModel.Update(l.ctx, current); err != nil {
		if isDuplicateEntryErr(err) {
			return nil, status.Error(codes.AlreadyExists, "payin ip whitelist entry already exists")
		}
		return nil, status.Errorf(codes.Internal, "update payin merchant ip failed: %v", err)
	}
	// 同时清理更新前与更新后的唯一索引缓存，避免旧键命中脏数据。
	_ = l.svcCtx.MerchantIPModel.EvictCache(l.ctx, current.Id, current.MerchantId, oldAppID, oldIP)
	_ = l.svcCtx.MerchantIPModel.EvictCache(l.ctx, current.Id, current.MerchantId, current.AppId, current.IpAddr)

	updated, err := l.svcCtx.MerchantIPModel.FindOne(l.ctx, current.Id)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "reload payin merchant ip failed: %v", err)
	}
	return &pb.UpsertPayinMerchantIPResp{Item: toPayinMerchantIPInfo(updated)}, nil
}
