package logic

import (
	"context"
	"strings"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/payout/model"
	"trade_go/app/payout/rpc/internal/svc"
	"trade_go/app/payout/rpc/pb"
)

// ListPayoutMerchantIPsLogic 查询商户代付独立 API IP 白名单。
type ListPayoutMerchantIPsLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewListPayoutMerchantIPsLogic 创建代付 IP 白名单查询处理器。
func NewListPayoutMerchantIPsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListPayoutMerchantIPsLogic {
	return &ListPayoutMerchantIPsLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ListPayoutMerchantIPs 查询 t_payout_merchant_ip。
func (l *ListPayoutMerchantIPsLogic) ListPayoutMerchantIPs(in *pb.ListPayoutMerchantIPsReq) (*pb.ListPayoutMerchantIPsResp, error) {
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
	var rows []model.TPayoutMerchantIp
	if err := l.svcCtx.DB.QueryRowsCtx(l.ctx, &rows,
		"SELECT `id`,`merchant_id`,`app_id`,`ip_addr`,`status`,`remark`,`created_by`,`updated_by`,`created_at`,`updated_at` FROM `t_payout_merchant_ip` "+where+" ORDER BY `id` DESC LIMIT 200",
		args...,
	); err != nil {
		return nil, status.Errorf(codes.Internal, "list payout merchant ips: %v", err)
	}
	items := make([]*pb.PayoutMerchantIPInfo, 0, len(rows))
	for i := range rows {
		items = append(items, ipToPB(&rows[i]))
	}
	return &pb.ListPayoutMerchantIPsResp{Items: items}, nil
}
