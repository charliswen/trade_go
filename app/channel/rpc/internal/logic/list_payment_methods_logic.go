package logic

import (
	"context"
	"strconv"
	"strings"

	sq "github.com/Masterminds/squirrel"
	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/charliswen/trade_go/app/channel/model"
	"github.com/charliswen/trade_go/app/channel/rpc/internal/svc"
	"github.com/charliswen/trade_go/app/channel/rpc/pb"
	"github.com/charliswen/trade_go/pkg/dbx"
)

// ListPaymentMethodsLogic 处理全局支付方式字典列表查询。
type ListPaymentMethodsLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewListPaymentMethodsLogic 创建支付方式查询逻辑处理器。
func NewListPaymentMethodsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListPaymentMethodsLogic {
	return &ListPaymentMethodsLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ListPaymentMethods 查询支付方式列表，支持按状态与大类筛选，并将 biz_scene（1:代收 2:代付 3:双向）拆分为布尔能力标识。
func (l *ListPaymentMethodsLogic) ListPaymentMethods(in *pb.ListPaymentMethodsReq) (*pb.ListPaymentMethodsResp, error) {
	sb := dbx.Builder().
		Select("id", "method_code", "category", "biz_scene", "name", "i18n_key", "logo_url",
			"support_refund", "support_preauth", "support_3ds", "status", "sort", "remark", "created_at", "updated_at").
		From("t_payment_method").
		OrderBy("sort ASC, id ASC")
	if in.Status > 0 {
		sb = sb.Where(sq.Eq{"status": in.Status})
	}
	if catStr := strings.TrimSpace(in.Category); catStr != "" {
		if cat, err := strconv.Atoi(catStr); err == nil && cat > 0 {
			sb = sb.Where(sq.Eq{"category": cat})
		}
	}
	query, args, err := sb.ToSql()
	if err != nil {
		return nil, status.Errorf(codes.Internal, "build payment_method sql failed: %v", err)
	}
	var rows []*model.TPaymentMethod
	if err := l.svcCtx.DB.QueryRowsCtx(l.ctx, &rows, query, args...); err != nil {
		return nil, status.Errorf(codes.Internal, "query payment methods failed: %v", err)
	}
	items := make([]*pb.PaymentMethodInfo, 0, len(rows))
	for _, r := range rows {
		items = append(items, &pb.PaymentMethodInfo{
			Id:            uint64(r.Id),
			MethodCode:    r.MethodCode,
			Category:      strconv.FormatInt(r.Category, 10),
			Name:          r.Name,
			SupportPayin:  r.BizScene == 1 || r.BizScene == 3,
			SupportPayout: r.BizScene == 2 || r.BizScene == 3,
			SupportRefund: r.SupportRefund == 1,
			Support_3Ds:   r.Support3Ds == 1,
			Status:        int32(r.Status),
		})
	}
	return &pb.ListPaymentMethodsResp{Items: items}, nil
}
