package logic

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/merchant/model"
	"trade_go/app/merchant/rpc/internal/svc"
	"trade_go/app/merchant/rpc/pb"
)

// GetMerchantLogic 负责按主键 ID 或商户号查询商户基础档案、已开通币种、分组、介绍人及应用站点详情。
type GetMerchantLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewGetMerchantLogic 创建商户详情查询逻辑处理器。
func NewGetMerchantLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetMerchantLogic {
	return &GetMerchantLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// GetMerchant 查询商户主档并聚合已启用币种、所属启用分组详情、有效介绍人绑定与应用列表。
func (l *GetMerchantLogic) GetMerchant(in *pb.GetMerchantReq) (*pb.GetMerchantResp, error) {
	var (
		m   *model.TMerchant
		err error
	)
	switch {
	case in.Id > 0:
		m, err = l.svcCtx.MerchantModel.FindOne(l.ctx, int64(in.Id))
	case strings.TrimSpace(in.MerchantNo) != "":
		m, err = l.svcCtx.MerchantModel.FindOneByMerchantNo(l.ctx, strings.TrimSpace(in.MerchantNo))
	default:
		return nil, status.Error(codes.InvalidArgument, "id or merchant_no is required")
	}
	if err != nil {
		if errors.Is(err, model.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "merchant not found")
		}
		return nil, status.Errorf(codes.Internal, "query merchant failed: %v", err)
	}

	info := toMerchantInfo(m)
	if err := enrichMerchantInfos(l.ctx, l.svcCtx.DB, []*pb.MerchantInfo{info}); err != nil {
		return nil, err
	}

	groupIDs := make([]uint64, 0, len(info.Groups))
	for _, g := range info.Groups {
		groupIDs = append(groupIDs, g.Id)
	}

	// 聚合有效且未软删的介绍人绑定关系（同步构造 ID 列表与结构化绑定详情）。
	var refRows []model.TMerchantReferrer
	if err := l.svcCtx.DB.QueryRowsCtx(l.ctx, &refRows,
		`SELECT id, merchant_id, referrer_id, coop_mode, effective_at, expire_at, status, deleted_ts, remark, operator_id, created_at, updated_at
		 FROM t_merchant_referrer
		 WHERE merchant_id = ? AND status = 1 AND deleted_ts = 0
		 ORDER BY id ASC`, m.Id); err != nil {
		return nil, status.Errorf(codes.Internal, "query merchant referrers failed: %v", err)
	}
	referrerIDs := make([]uint64, 0, len(refRows))
	referrers := make([]*pb.ReferrerBindingInfo, 0, len(refRows))
	for _, r := range refRows {
		referrerIDs = append(referrerIDs, uint64(r.ReferrerId))
		refInfo := &pb.ReferrerBindingInfo{
			Id:         uint64(r.Id),
			MerchantId: uint64(r.MerchantId),
			ReferrerId: uint64(r.ReferrerId),
			CoopMode:   int32(r.CoopMode),
			Status:     int32(r.Status),
		}
		if r.EffectiveAt.Valid {
			refInfo.EffectiveAt = r.EffectiveAt.Time.UTC().Format(time.RFC3339)
		}
		if r.ExpireAt.Valid {
			refInfo.ExpireAt = r.ExpireAt.Time.UTC().Format(time.RFC3339)
		}
		referrers = append(referrers, refInfo)
	}

	// 聚合商户下属应用/独立站列表。
	var appRows []model.TMerchantApp
	if err := l.svcCtx.DB.QueryRowsCtx(l.ctx, &appRows,
		`SELECT id, merchant_id, app_no, app_name, app_type, domain, mcc, billing_descriptor, status, remark, created_at, updated_at
		 FROM t_merchant_app
		 WHERE merchant_id = ?
		 ORDER BY id ASC`, m.Id); err != nil {
		return nil, status.Errorf(codes.Internal, "query merchant apps failed: %v", err)
	}
	apps := make([]*pb.MerchantAppInfo, 0, len(appRows))
	for i := range appRows {
		apps = append(apps, toMerchantAppInfo(&appRows[i]))
	}

	return &pb.GetMerchantResp{
		CurrencyPermissions: info.CurrencyPermissions,
		Merchant:            info,
		Currencies:          info.Currencies,
		ReferrerIds:         referrerIDs,
		GroupIds:            groupIDs,
		Groups:              info.Groups,
		Referrers:           referrers,
		Apps:                apps,
	}, nil
}
