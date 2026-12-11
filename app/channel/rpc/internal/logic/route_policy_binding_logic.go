package logic

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/channel/model"
	"trade_go/app/channel/rpc/internal/svc"
	"trade_go/app/channel/rpc/pb"
	"trade_go/pkg/payutil"
)

// ListRoutePolicyBindingsLogic 查询商户组按业务方向与币种绑定的路由策略模板列表。
type ListRoutePolicyBindingsLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewListRoutePolicyBindingsLogic 创建商户组模板绑定查询处理器。
func NewListRoutePolicyBindingsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListRoutePolicyBindingsLogic {
	return &ListRoutePolicyBindingsLogic{ctx: ctx, svcCtx: svcCtx, Logger: logx.WithContext(ctx)}
}

// ListRoutePolicyBindings 返回商户组在各币种下关联的路由策略模板信息。
func (l *ListRoutePolicyBindingsLogic) ListRoutePolicyBindings(in *pb.ListRoutePolicyBindingsReq) (*pb.ListRoutePolicyBindingsResp, error) {
	var (
		where []string
		args  []any
	)
	if in.GroupId > 0 {
		where = append(where, "b.`group_id` = ?")
		args = append(args, in.GroupId)
	}
	if in.BizType > 0 {
		where = append(where, "b.`biz_type` = ?")
		args = append(args, in.BizType)
	}
	if cur := payutil.NormalizeCurrencyCode(in.Currency); cur != "" {
		where = append(where, "b.`currency` = ?")
		args = append(args, cur)
	}

	type bindingRow struct {
		Id         int64  `db:"id"`
		GroupId    int64  `db:"group_id"`
		BizType    int64  `db:"biz_type"`
		Currency   string `db:"currency"`
		PolicyId   int64  `db:"policy_id"`
		PolicyCode string `db:"policy_code"`
		PolicyName string `db:"policy_name"`
		Priority   int64  `db:"priority"`
		Status     int64  `db:"status"`
	}
	q := "SELECT b.`id`,b.`group_id`,b.`biz_type`,b.`currency`,b.`policy_id`,COALESCE(p.`policy_code`,'') AS `policy_code`," +
		"COALESCE(p.`policy_name`,'') AS `policy_name`,b.`priority`,b.`status` " +
		"FROM `t_route_policy_binding` b LEFT JOIN `t_route_policy` p ON b.`policy_id` = p.`id`"
	if len(where) > 0 {
		q += " WHERE " + strings.Join(where, " AND ")
	}
	q += " ORDER BY b.`priority` ASC, b.`id` ASC"

	var rows []bindingRow
	if err := l.svcCtx.DB.QueryRowsCtx(l.ctx, &rows, q, args...); err != nil {
		return nil, status.Errorf(codes.Internal, "query route policy bindings failed: %v", err)
	}
	items := make([]*pb.RoutePolicyBindingInfo, 0, len(rows))
	for _, r := range rows {
		items = append(items, &pb.RoutePolicyBindingInfo{
			Id:         uint64(r.Id),
			GroupId:    uint64(r.GroupId),
			BizType:    int32(r.BizType),
			Currency:   r.Currency,
			PolicyId:   uint64(r.PolicyId),
			PolicyCode: r.PolicyCode,
			PolicyName: r.PolicyName,
			Priority:   r.Priority,
			Status:     int32(r.Status),
		})
	}
	return &pb.ListRoutePolicyBindingsResp{Items: items}, nil
}

// SaveGroupRouteBindingsLogic 保存或解除商户组在指定业务方向与币种下的策略模板绑定。
type SaveGroupRouteBindingsLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewSaveGroupRouteBindingsLogic 创建商户组模板绑定写入处理器。
func NewSaveGroupRouteBindingsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *SaveGroupRouteBindingsLogic {
	return &SaveGroupRouteBindingsLogic{ctx: ctx, svcCtx: svcCtx, Logger: logx.WithContext(ctx)}
}

// SaveGroupRouteBindings 在 policy_id=0 时解除绑定（恢复跟随全局默认），否则校验模板方向/币种匹配并写入绑定。
func (l *SaveGroupRouteBindingsLogic) SaveGroupRouteBindings(in *pb.SaveGroupRouteBindingsReq) (*pb.SaveGroupRouteBindingsResp, error) {
	if in.GroupId == 0 {
		return nil, status.Error(codes.InvalidArgument, "group_id is required")
	}
	if in.BizType != 1 && in.BizType != 2 {
		return nil, status.Error(codes.InvalidArgument, "biz_type must be 1 or 2")
	}
	currency := payutil.NormalizeCurrencyCode(in.Currency)
	if currency == "" {
		return nil, status.Errorf(codes.InvalidArgument, "valid ISO 4217 currency is required, got %q", in.Currency)
	}

	if in.PolicyId == 0 {
		if existing, err := l.svcCtx.RoutePolicyBindingModel.FindOneByGroupIdBizTypeCurrency(l.ctx, int64(in.GroupId), int64(in.BizType), currency); err == nil && existing != nil {
			_ = l.svcCtx.RoutePolicyBindingModel.Delete(l.ctx, existing.Id)
		}
		if l.svcCtx.ConfigCache != nil {
			_ = l.svcCtx.ConfigCache.InvalidateRouteBindings(l.ctx, int64(in.BizType), currency, "unbind_group_policy")
		}
		return &pb.SaveGroupRouteBindingsResp{}, nil
	}

	var pol model.TRoutePolicy
	const qPol = "SELECT `id`,`policy_code`,`policy_name`,`biz_type`,`currency`,`is_default`,`skip_open_cb`,`skip_limit_exceeded`," +
		"`skip_off_hours`,`skip_low_balance`,`auto_failover`,`max_failover_retries`,`status`,`description`,`created_at`,`updated_at` " +
		"FROM `t_route_policy` WHERE `id` = ? LIMIT 1"
	if err := l.svcCtx.DB.QueryRowCtx(l.ctx, &pol, qPol, in.PolicyId); err != nil {
		if errors.Is(err, sqlx.ErrNotFound) {
			return nil, status.Errorf(codes.NotFound, "policy_id %d not found", in.PolicyId)
		}
		return nil, status.Errorf(codes.Internal, "query policy %d failed: %v", in.PolicyId, err)
	}
	if pol.BizType != int64(in.BizType) || !strings.EqualFold(pol.Currency, currency) {
		return nil, status.Error(codes.InvalidArgument, "所选策略模板的业务方向或币种与当前绑定项不匹配")
	}

	prio := in.Priority
	if prio <= 0 {
		prio = 100
	}

	existing, findErr := l.svcCtx.RoutePolicyBindingModel.FindOneByGroupIdBizTypeCurrency(l.ctx, int64(in.GroupId), int64(in.BizType), currency)
	if findErr != nil && !errors.Is(findErr, model.ErrNotFound) {
		return nil, status.Errorf(codes.Internal, "query group binding failed: %v", findErr)
	}

	row := &model.TRoutePolicyBinding{
		GroupId:  int64(in.GroupId),
		BizType:  int64(in.BizType),
		Currency: currency,
		PolicyId: int64(in.PolicyId),
		Priority: prio,
		Status:   1,
	}
	if existing == nil {
		res, err := l.svcCtx.RoutePolicyBindingModel.Insert(l.ctx, row)
		if err != nil {
			return nil, status.Errorf(codes.Internal, "insert group route binding failed: %v", err)
		}
		if id, err := res.LastInsertId(); err == nil {
			row.Id = id
		}
	} else {
		row.Id = existing.Id
		if err := l.svcCtx.RoutePolicyBindingModel.Update(l.ctx, row); err != nil {
			return nil, status.Errorf(codes.Internal, "update group route binding failed: %v", err)
		}
	}

	if l.svcCtx.ConfigCache != nil {
		_ = l.svcCtx.ConfigCache.InvalidateRouteBindings(l.ctx, int64(in.BizType), currency, "save_group_policy_binding")
	}
	if l.svcCtx.AuditLogModel != nil {
		snap, _ := json.Marshal(row)
		_, _ = l.svcCtx.AuditLogModel.Insert(l.ctx, &model.TChannelAuditLog{
			TargetType:    5,
			TargetId:      row.Id,
			Action:        "BIND_GROUP_POLICY",
			AfterData:     nullString(string(snap)),
			TriggerSource: 2,
			OperatorId:    int64(in.OperatorId),
			Reason:        pol.PolicyName,
		})
	}

	return &pb.SaveGroupRouteBindingsResp{
		Binding: &pb.RoutePolicyBindingInfo{
			Id:         uint64(row.Id),
			GroupId:    uint64(row.GroupId),
			BizType:    int32(row.BizType),
			Currency:   row.Currency,
			PolicyId:   uint64(row.PolicyId),
			PolicyCode: pol.PolicyCode,
			PolicyName: pol.PolicyName,
			Priority:   row.Priority,
			Status:     int32(row.Status),
		},
	}, nil
}
