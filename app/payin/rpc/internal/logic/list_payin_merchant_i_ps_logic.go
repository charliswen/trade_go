package logic

import (
	"context"
	"strings"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/payin/model"
	"trade_go/app/payin/rpc/internal/svc"
	"trade_go/app/payin/rpc/pb"
)

// ListPayinMerchantIPsLogic 查询商户代收 API IP 白名单列表。
type ListPayinMerchantIPsLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewListPayinMerchantIPsLogic 创建代收 IP 白名单查询处理器。
func NewListPayinMerchantIPsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListPayinMerchantIPsLogic {
	return &ListPayinMerchantIPsLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ListPayinMerchantIPs 按商户/应用/状态查询 t_payin_merchant_ip。
func (l *ListPayinMerchantIPsLogic) ListPayinMerchantIPs(in *pb.ListPayinMerchantIPsReq) (*pb.ListPayinMerchantIPsResp, error) {
	var conds []string
	var args []any
	if in.MerchantId > 0 {
		conds = append(conds, "`merchant_id` = ?")
		args = append(args, in.MerchantId)
	}
	if in.AppId > 0 {
		conds = append(conds, "`app_id` = ?")
		args = append(args, in.AppId)
	}
	if in.Status > 0 {
		conds = append(conds, "`status` = ?")
		args = append(args, in.Status)
	}
	where := ""
	if len(conds) > 0 {
		where = "WHERE " + strings.Join(conds, " AND ")
	}
	var rows []model.TPayinMerchantIp
	if err := l.svcCtx.DB.QueryRowsCtx(l.ctx, &rows,
		"SELECT `id`,`merchant_id`,`app_id`,`ip_addr`,`status`,`remark`,`created_by`,`updated_by`,`created_at`,`updated_at` FROM `t_payin_merchant_ip` "+where+" ORDER BY `id` DESC LIMIT 200",
		args...,
	); err != nil {
		return nil, status.Errorf(codes.Internal, "list payin merchant ips: %v", err)
	}
	items := make([]*pb.PayinMerchantIPInfo, 0, len(rows))
	for i := range rows {
		items = append(items, ipToPB(&rows[i]))
	}
	return &pb.ListPayinMerchantIPsResp{Items: items}, nil
}
