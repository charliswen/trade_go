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

// UpsertMerchantTemplateLogic 新增或更新商户配置模板（每次编辑自动递增版本号，校验名称唯一性与 JSON 合法性）。
type UpsertMerchantTemplateLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewUpsertMerchantTemplateLogic 创建商户配置模板维护处理器。
func NewUpsertMerchantTemplateLogic(ctx context.Context, svcCtx *svc.ServiceContext) *UpsertMerchantTemplateLogic {
	return &UpsertMerchantTemplateLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// UpsertMerchantTemplate 新增（id=0）或编辑（id>0）t_merchant_config_template。
func (l *UpsertMerchantTemplateLogic) UpsertMerchantTemplate(in *pb.UpsertMerchantTemplateReq) (*pb.UpsertMerchantTemplateResp, error) {
	templateName := strings.TrimSpace(in.TemplateName)
	if templateName == "" {
		return nil, status.Error(codes.InvalidArgument, "template_name is required")
	}
	payload := strings.TrimSpace(in.ConfigPayload)
	if payload == "" {
		payload = "{}"
	}
	if !isValidJSONObject(payload) {
		return nil, status.Error(codes.InvalidArgument, "config_payload must be valid JSON object")
	}
	st := int64(in.Status)
	if st == 0 {
		st = 1
	}
	if st != 1 && st != 2 {
		return nil, status.Error(codes.InvalidArgument, "status must be 1 or 2")
	}

	if in.Id > 0 {
		existing, err := l.svcCtx.TemplateModel.FindOne(l.ctx, int64(in.Id))
		if err != nil {
			if errors.Is(err, model.ErrNotFound) {
				return nil, status.Error(codes.NotFound, "merchant template not found")
			}
			return nil, status.Errorf(codes.Internal, "query merchant template: %v", err)
		}
		if byName, nameErr := l.svcCtx.TemplateModel.FindOneByTemplateName(l.ctx, templateName); nameErr == nil && byName != nil && byName.Id != existing.Id {
			return nil, status.Error(codes.AlreadyExists, "template_name already exists")
		}
		oldName := existing.TemplateName
		existing.TemplateName = templateName
		existing.Description = strings.TrimSpace(in.Description)
		existing.Version++
		existing.ConfigPayload = sql.NullString{String: payload, Valid: true}
		existing.Status = st
		existing.UpdatedBy = int64(in.OperatorId)
		if err := l.svcCtx.TemplateModel.Update(l.ctx, existing); err != nil {
			return nil, status.Errorf(codes.Internal, "update merchant template: %v", err)
		}
		_ = l.svcCtx.TemplateModel.EvictCache(l.ctx, existing.Id, existing.TemplateNo, oldName)
		_ = l.svcCtx.TemplateModel.EvictCache(l.ctx, existing.Id, existing.TemplateNo, templateName)
		fresh, qErr := l.svcCtx.TemplateModel.FindOne(l.ctx, existing.Id)
		if qErr == nil && fresh != nil {
			existing = fresh
		}
		return &pb.UpsertMerchantTemplateResp{Template: templateModelToPB(existing)}, nil
	}

	if byName, nameErr := l.svcCtx.TemplateModel.FindOneByTemplateName(l.ctx, templateName); nameErr == nil && byName != nil {
		return nil, status.Error(codes.AlreadyExists, "template_name already exists")
	}
	templateNo := strings.TrimSpace(in.TemplateNo)
	if templateNo == "" {
		templateNo = l.svcCtx.IDGen.Next("TM")
	} else if byNo, noErr := l.svcCtx.TemplateModel.FindOneByTemplateNo(l.ctx, templateNo); noErr == nil && byNo != nil {
		return nil, status.Error(codes.AlreadyExists, "template_no already exists")
	}

	row := &model.TMerchantConfigTemplate{
		TemplateNo:    templateNo,
		TemplateName:  templateName,
		Description:   strings.TrimSpace(in.Description),
		Version:       1,
		ConfigPayload: sql.NullString{String: payload, Valid: true},
		UsedCount:     0,
		Status:        st,
		CreatedBy:     int64(in.OperatorId),
		UpdatedBy:     int64(in.OperatorId),
	}
	res, err := l.svcCtx.TemplateModel.Insert(l.ctx, row)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "insert merchant template: %v", err)
	}
	if id, idErr := res.LastInsertId(); idErr == nil {
		row.Id = id
	}
	_ = l.svcCtx.TemplateModel.EvictCache(l.ctx, row.Id, row.TemplateNo, row.TemplateName)
	fresh, qErr := l.svcCtx.TemplateModel.FindOneByTemplateNo(l.ctx, templateNo)
	if qErr == nil && fresh != nil {
		row = fresh
	}
	return &pb.UpsertMerchantTemplateResp{Template: templateModelToPB(row)}, nil
}
