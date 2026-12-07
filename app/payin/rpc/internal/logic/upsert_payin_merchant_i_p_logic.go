package logic

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/payin/model"
	"trade_go/app/payin/rpc/internal/svc"
	"trade_go/app/payin/rpc/pb"
)

// UpsertPayinMerchantIPLogic 新增或更新商户代收 API IP 白名单条目（与代付 IP 白名单物理隔离）。
type UpsertPayinMerchantIPLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewUpsertPayinMerchantIPLogic 创建代收 IP 白名单维护处理器。
func NewUpsertPayinMerchantIPLogic(ctx context.Context, svcCtx *svc.ServiceContext) *UpsertPayinMerchantIPLogic {
	return &UpsertPayinMerchantIPLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// UpsertPayinMerchantIP 按 (merchant_id, app_id, ip_addr) 幂等写入或更新 t_payin_merchant_ip。
func (l *UpsertPayinMerchantIPLogic) UpsertPayinMerchantIP(in *pb.UpsertPayinMerchantIPReq) (*pb.UpsertPayinMerchantIPResp, error) {
	ipAddr := strings.TrimSpace(in.IpAddr)
	if in.MerchantId == 0 || ipAddr == "" {
		return nil, status.Error(codes.InvalidArgument, "merchant_id and ip_addr are required")
	}
	st := int64(in.Status)
	if st != 1 && st != 2 {
		st = 1
	}

	existing, err := l.svcCtx.MerchantIPModel.FindOneByMerchantIdAppIdIpAddr(l.ctx, int64(in.MerchantId), int64(in.AppId), ipAddr)
	if err != nil && !errors.Is(err, model.ErrNotFound) {
		return nil, status.Errorf(codes.Internal, "query payin merchant ip: %v", err)
	}
	if existing != nil {
		existing.Status = st
		existing.Remark = truncateStr(strings.TrimSpace(in.Remark), 250)
		existing.UpdatedBy = int64(in.OperatorId)
		if err := l.svcCtx.MerchantIPModel.Update(l.ctx, existing); err != nil {
			return nil, status.Errorf(codes.Internal, "update payin merchant ip: %v", err)
		}
		return &pb.UpsertPayinMerchantIPResp{Item: ipToPB(existing)}, nil
	}

	row := &model.TPayinMerchantIp{
		MerchantId: int64(in.MerchantId),
		AppId:      int64(in.AppId),
		IpAddr:     ipAddr,
		Status:     st,
		Remark:     truncateStr(strings.TrimSpace(in.Remark), 250),
		CreatedBy:  int64(in.OperatorId),
		UpdatedBy:  int64(in.OperatorId),
	}
	res, err := l.svcCtx.MerchantIPModel.Insert(l.ctx, row)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "insert payin merchant ip: %v", err)
	}
	if id, idErr := res.LastInsertId(); idErr == nil {
		row.Id = id
	}
	row.CreatedAt = time.Now().UTC()
	return &pb.UpsertPayinMerchantIPResp{Item: ipToPB(row)}, nil
}

func ipToPB(r *model.TPayinMerchantIp) *pb.PayinMerchantIPInfo {
	return &pb.PayinMerchantIPInfo{
		Id:         uint64(r.Id),
		MerchantId: uint64(r.MerchantId),
		AppId:      uint64(r.AppId),
		IpAddr:     r.IpAddr,
		Status:     int32(r.Status),
		Remark:     r.Remark,
		CreatedAt:  r.CreatedAt.UTC().Format(time.RFC3339),
	}
}
