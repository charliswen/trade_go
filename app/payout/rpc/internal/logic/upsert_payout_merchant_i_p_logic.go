package logic

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/payout/model"
	"trade_go/app/payout/rpc/internal/svc"
	"trade_go/app/payout/rpc/pb"
)

// UpsertPayoutMerchantIPLogic 维护商户代付独立 API IP 白名单。
type UpsertPayoutMerchantIPLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewUpsertPayoutMerchantIPLogic 创建代付 IP 白名单维护处理器。
func NewUpsertPayoutMerchantIPLogic(ctx context.Context, svcCtx *svc.ServiceContext) *UpsertPayoutMerchantIPLogic {
	return &UpsertPayoutMerchantIPLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// UpsertPayoutMerchantIP 幂等写入或更新 t_payout_merchant_ip。
func (l *UpsertPayoutMerchantIPLogic) UpsertPayoutMerchantIP(in *pb.UpsertPayoutMerchantIPReq) (*pb.UpsertPayoutMerchantIPResp, error) {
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
		return nil, status.Errorf(codes.Internal, "query payout merchant ip: %v", err)
	}
	if existing != nil {
		existing.Status = st
		existing.Remark = truncateStr(strings.TrimSpace(in.Remark), 250)
		existing.UpdatedBy = int64(in.OperatorId)
		if err := l.svcCtx.MerchantIPModel.Update(l.ctx, existing); err != nil {
			return nil, status.Errorf(codes.Internal, "update payout merchant ip: %v", err)
		}
		return &pb.UpsertPayoutMerchantIPResp{Item: ipToPB(existing)}, nil
	}
	row := &model.TPayoutMerchantIp{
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
		return nil, status.Errorf(codes.Internal, "insert payout merchant ip: %v", err)
	}
	if id, idErr := res.LastInsertId(); idErr == nil {
		row.Id = id
	}
	row.CreatedAt = time.Now().UTC()
	return &pb.UpsertPayoutMerchantIPResp{Item: ipToPB(row)}, nil
}

func ipToPB(r *model.TPayoutMerchantIp) *pb.PayoutMerchantIPInfo {
	return &pb.PayoutMerchantIPInfo{
		Id:         uint64(r.Id),
		MerchantId: uint64(r.MerchantId),
		AppId:      uint64(r.AppId),
		IpAddr:     r.IpAddr,
		Status:     int32(r.Status),
		Remark:     r.Remark,
		CreatedAt:  r.CreatedAt.UTC().Format(time.RFC3339),
	}
}
