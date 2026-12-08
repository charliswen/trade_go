package logic

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/merchant/model"
	"trade_go/app/merchant/rpc/internal/svc"
	"trade_go/app/merchant/rpc/pb"
)

// UpsertMerchantKYBLogic 维护商户 KYB 企业合规资质档案，支持提交进入审核中队列。
type UpsertMerchantKYBLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewUpsertMerchantKYBLogic 创建商户 KYB 维护处理器。
func NewUpsertMerchantKYBLogic(ctx context.Context, svcCtx *svc.ServiceContext) *UpsertMerchantKYBLogic {
	return &UpsertMerchantKYBLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// UpsertMerchantKYB 校验主体与资质格式后新增或更新 t_merchant_kyb。
func (l *UpsertMerchantKYBLogic) UpsertMerchantKYB(in *pb.UpsertMerchantKYBReq) (*pb.UpsertMerchantKYBResp, error) {
	if in.MerchantId == 0 {
		return nil, status.Error(codes.InvalidArgument, "merchant_id is required")
	}
	legalName := strings.TrimSpace(in.LegalName)
	if legalName == "" {
		return nil, status.Error(codes.InvalidArgument, "legal_name is required")
	}
	entityType := int64(in.EntityType)
	if entityType == 0 {
		entityType = 1
	}
	if entityType < 1 || entityType > 3 {
		return nil, status.Error(codes.InvalidArgument, "entity_type must be 1, 2 or 3")
	}
	regCountry := strings.ToUpper(strings.TrimSpace(in.RegCountry))
	if regCountry != "" && len(regCountry) != 2 {
		return nil, status.Error(codes.InvalidArgument, "reg_country must be 2-letter ISO code")
	}
	mcc := strings.TrimSpace(in.Mcc)
	if !isValidFourDigitMCC(mcc) {
		return nil, status.Error(codes.InvalidArgument, "mcc must be empty or 4 digits")
	}
	uboInfo := strings.TrimSpace(in.UboInfo)
	if !isValidJSONString(uboInfo) {
		return nil, status.Error(codes.InvalidArgument, "ubo_info must be valid JSON")
	}
	documents := strings.TrimSpace(in.Documents)
	if !isValidJSONString(documents) {
		return nil, status.Error(codes.InvalidArgument, "documents must be valid JSON")
	}

	merchant, err := l.svcCtx.MerchantModel.FindOne(l.ctx, int64(in.MerchantId))
	if err != nil {
		if errors.Is(err, model.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "merchant not found")
		}
		return nil, status.Errorf(codes.Internal, "query merchant: %v", err)
	}

	existing, err := l.svcCtx.KybModel.FindOneByMerchantId(l.ctx, merchant.Id)
	if err != nil && !errors.Is(err, model.ErrNotFound) {
		return nil, status.Errorf(codes.Internal, "query merchant kyb: %v", err)
	}

	if existing != nil {
		existing.LegalName = legalName
		existing.DbaName = strings.TrimSpace(in.DbaName)
		existing.EntityType = entityType
		existing.RegCountry = regCountry
		existing.RegNo = strings.TrimSpace(in.RegNo)
		existing.TaxId = strings.TrimSpace(in.TaxId)
		existing.Mcc = mcc
		existing.WebsiteUrl = strings.TrimSpace(in.WebsiteUrl)
		existing.RegAddress = strings.TrimSpace(in.RegAddress)
		existing.ContactName = strings.TrimSpace(in.ContactName)
		existing.ContactEmail = strings.TrimSpace(in.ContactEmail)
		existing.UboInfo = sql.NullString{String: uboInfo, Valid: uboInfo != ""}
		existing.Documents = sql.NullString{String: documents, Valid: documents != ""}
		if in.SubmitForReview && (existing.KybStatus == 0 || existing.KybStatus == 3 || existing.KybStatus == 4) {
			existing.KybStatus = 1
			existing.RejectReason = ""
		}
		if err := l.svcCtx.KybModel.Update(l.ctx, existing); err != nil {
			return nil, status.Errorf(codes.Internal, "update merchant kyb: %v", err)
		}
		updated, qErr := l.svcCtx.KybModel.FindOne(l.ctx, existing.Id)
		if qErr != nil {
			updated = existing
		}
		return &pb.UpsertMerchantKYBResp{Kyb: kybModelToPB(updated, merchant.MerchantNo, merchant.MerchantName)}, nil
	}

	kybStatus := int64(0)
	if in.SubmitForReview {
		kybStatus = 1
	}
	row := &model.TMerchantKyb{
		MerchantId:   merchant.Id,
		LegalName:    legalName,
		DbaName:      strings.TrimSpace(in.DbaName),
		EntityType:   entityType,
		RegCountry:   regCountry,
		RegNo:        strings.TrimSpace(in.RegNo),
		TaxId:        strings.TrimSpace(in.TaxId),
		Mcc:          mcc,
		WebsiteUrl:   strings.TrimSpace(in.WebsiteUrl),
		RegAddress:   strings.TrimSpace(in.RegAddress),
		ContactName:  strings.TrimSpace(in.ContactName),
		ContactEmail: strings.TrimSpace(in.ContactEmail),
		UboInfo:      sql.NullString{String: uboInfo, Valid: uboInfo != ""},
		Documents:    sql.NullString{String: documents, Valid: documents != ""},
		KybStatus:    kybStatus,
	}
	res, err := l.svcCtx.KybModel.Insert(l.ctx, row)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "insert merchant kyb: %v", err)
	}
	if id, idErr := res.LastInsertId(); idErr == nil {
		row.Id = id
	}
	if err := l.svcCtx.KybModel.EvictCache(l.ctx, row.Id, merchant.Id); err != nil {
		l.Errorf("evict kyb cache after insert failed: %v", err)
	}
	fresh, qErr := l.svcCtx.KybModel.FindOneByMerchantId(l.ctx, merchant.Id)
	if qErr == nil && fresh != nil {
		row = fresh
	}
	return &pb.UpsertMerchantKYBResp{Kyb: kybModelToPB(row, merchant.MerchantNo, merchant.MerchantName)}, nil
}
