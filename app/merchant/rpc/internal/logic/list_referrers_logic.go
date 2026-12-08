package logic

import (
	"context"
	"time"

	sq "github.com/Masterminds/squirrel"
	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/merchant/model"
	"trade_go/app/merchant/rpc/internal/svc"
	"trade_go/app/merchant/rpc/pb"
)

// ListReferrersLogic 供 ledger 计佣引擎与运营后台查询商户关联的介绍人绑定列表。
type ListReferrersLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewListReferrersLogic 创建商户介绍人列表查询处理器。
func NewListReferrersLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListReferrersLogic {
	return &ListReferrersLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ListReferrers 查询未软删的介绍人绑定记录；支持按 merchant_id / referrer_id 筛选，only_active=true 时仅返回状态生效且处于有效时间窗内的记录。
func (l *ListReferrersLogic) ListReferrers(in *pb.ListReferrersReq) (*pb.ListReferrersResp, error) {
	where := sq.And{
		sq.Eq{"deleted_ts": 0},
	}
	if in.MerchantId > 0 {
		where = append(where, sq.Eq{"merchant_id": in.MerchantId})
	}
	if in.ReferrerId > 0 {
		where = append(where, sq.Eq{"referrer_id": in.ReferrerId})
	}
	if in.OnlyActive {
		where = append(where, sq.Eq{"status": 1})
	}

	orderBy := "`id` DESC"
	if in.MerchantId > 0 {
		orderBy = "`id` ASC"
	}

	sqlStr, args, err := sq.Select(
		"`id`", "`merchant_id`", "`referrer_id`", "`coop_mode`",
		"`effective_at`", "`expire_at`", "`status`", "`deleted_ts`",
		"`remark`", "`operator_id`", "`created_at`", "`updated_at`",
	).From("`t_merchant_referrer`").
		Where(where).
		OrderBy(orderBy).
		ToSql()
	if err != nil {
		return nil, status.Errorf(codes.Internal, "build referrer query failed: %v", err)
	}

	var rows []model.TMerchantReferrer
	if err := l.svcCtx.DB.QueryRowsCtx(l.ctx, &rows, sqlStr, args...); err != nil {
		return nil, status.Errorf(codes.Internal, "query merchant referrers failed: %v", err)
	}

	now := time.Now().UTC()
	items := make([]*pb.ReferrerBindingInfo, 0, len(rows))
	for _, r := range rows {
		if in.OnlyActive {
			if r.EffectiveAt.Valid && r.EffectiveAt.Time.UTC().After(now) {
				continue
			}
			if r.ExpireAt.Valid && !r.ExpireAt.Time.UTC().After(now) {
				continue
			}
		}
		info := &pb.ReferrerBindingInfo{
			Id:         uint64(r.Id),
			MerchantId: uint64(r.MerchantId),
			ReferrerId: uint64(r.ReferrerId),
			CoopMode:   int32(r.CoopMode),
			Status:     int32(r.Status),
			Remark:     r.Remark,
		}
		if !r.CreatedAt.IsZero() {
			info.CreatedAt = r.CreatedAt.UTC().Format(time.RFC3339)
		}
		if r.EffectiveAt.Valid {
			info.EffectiveAt = r.EffectiveAt.Time.UTC().Format(time.RFC3339)
		}
		if r.ExpireAt.Valid {
			info.ExpireAt = r.ExpireAt.Time.UTC().Format(time.RFC3339)
		}
		items = append(items, info)
	}
	return &pb.ListReferrersResp{Items: items}, nil
}
