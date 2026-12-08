package logic

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	sq "github.com/Masterminds/squirrel"

	"trade_go/app/merchant/model"
	"trade_go/app/merchant/rpc/internal/svc"
	"trade_go/app/merchant/rpc/pb"
	"trade_go/pkg/dbx"
)

func kybModelToPB(r *model.TMerchantKyb, merchantNo, merchantName string) *pb.MerchantKYBInfo {
	reviewedAt := ""
	if r.ReviewedAt.Valid {
		reviewedAt = r.ReviewedAt.Time.UTC().Format(time.RFC3339)
	}
	return &pb.MerchantKYBInfo{
		Id:           uint64(r.Id),
		MerchantId:   uint64(r.MerchantId),
		MerchantNo:   merchantNo,
		MerchantName: merchantName,
		LegalName:    r.LegalName,
		DbaName:      r.DbaName,
		EntityType:   int32(r.EntityType),
		RegCountry:   r.RegCountry,
		RegNo:        r.RegNo,
		TaxId:        r.TaxId,
		Mcc:          r.Mcc,
		WebsiteUrl:   r.WebsiteUrl,
		RegAddress:   r.RegAddress,
		ContactName:  r.ContactName,
		ContactEmail: r.ContactEmail,
		UboInfo:      r.UboInfo.String,
		Documents:    r.Documents.String,
		KybStatus:    int32(r.KybStatus),
		RejectReason: r.RejectReason,
		ReviewedBy:   uint64(r.ReviewedBy),
		ReviewedAt:   reviewedAt,
		CreatedAt:    r.CreatedAt.UTC().Format(time.RFC3339),
		UpdatedAt:    r.UpdatedAt.UTC().Format(time.RFC3339),
	}
}

func templateModelToPB(r *model.TMerchantConfigTemplate) *pb.MerchantConfigTemplateInfo {
	return &pb.MerchantConfigTemplateInfo{
		Id:            uint64(r.Id),
		TemplateNo:    r.TemplateNo,
		TemplateName:  r.TemplateName,
		Description:   r.Description,
		Version:       uint32(r.Version),
		ConfigPayload: r.ConfigPayload.String,
		UsedCount:     uint32(r.UsedCount),
		Status:        int32(r.Status),
		CreatedBy:     uint64(r.CreatedBy),
		UpdatedBy:     uint64(r.UpdatedBy),
		CreatedAt:     r.CreatedAt.UTC().Format(time.RFC3339),
		UpdatedAt:     r.UpdatedAt.UTC().Format(time.RFC3339),
	}
}

func batchTaskModelToPB(r *model.TMerchantBatchTask) *pb.MerchantBatchTaskInfo {
	reviewedAt := ""
	if r.ReviewedAt.Valid {
		reviewedAt = r.ReviewedAt.Time.UTC().Format(time.RFC3339)
	}
	finishedAt := ""
	if r.FinishedAt.Valid {
		finishedAt = r.FinishedAt.Time.UTC().Format(time.RFC3339)
	}
	return &pb.MerchantBatchTaskInfo{
		Id:               uint64(r.Id),
		BatchNo:          r.BatchNo,
		BizType:          int32(r.BizType),
		ChangeFields:     r.ChangeFields,
		MethodOpType:     int32(r.MethodOpType),
		NewConfigPayload: r.NewConfigPayload.String,
		TotalCount:       uint32(r.TotalCount),
		SuccessCount:     uint32(r.SuccessCount),
		FailedCount:      uint32(r.FailedCount),
		SkippedCount:     uint32(r.SkippedCount),
		Status:           int32(r.Status),
		Reason:           r.Reason,
		OperatorId:       uint64(r.OperatorId),
		ReviewerId:       uint64(r.ReviewerId),
		ReviewedAt:       reviewedAt,
		FinishedAt:       finishedAt,
		CreatedAt:        r.CreatedAt.UTC().Format(time.RFC3339),
		UpdatedAt:        r.UpdatedAt.UTC().Format(time.RFC3339),
	}
}

func batchTaskItemModelToPB(r *model.TMerchantBatchTaskItem) *pb.MerchantBatchTaskItemInfo {
	executedAt := ""
	if r.ExecutedAt.Valid {
		executedAt = r.ExecutedAt.Time.UTC().Format(time.RFC3339)
	}
	return &pb.MerchantBatchTaskItemInfo{
		Id:           uint64(r.Id),
		BatchNo:      r.BatchNo,
		MerchantId:   uint64(r.MerchantId),
		MerchantNo:   r.MerchantNo,
		MerchantName: r.MerchantName,
		BeforeConfig: r.BeforeConfig.String,
		AfterConfig:  r.AfterConfig.String,
		Status:       int32(r.Status),
		FailReason:   r.FailReason,
		ExecutedAt:   executedAt,
		CreatedAt:    r.CreatedAt.UTC().Format(time.RFC3339),
	}
}

func listBatchTaskItems(ctx context.Context, svcCtx *svc.ServiceContext, batchNo string) ([]*pb.MerchantBatchTaskItemInfo, error) {
	querySQL, args, err := dbx.Builder().
		Select("`id`", "`batch_no`", "`merchant_id`", "`merchant_no`", "`merchant_name`", "`before_config`", "`after_config`", "`status`", "`fail_reason`", "`executed_at`", "`created_at`").
		From("`t_merchant_batch_task_item`").
		Where(sq.Eq{"`batch_no`": batchNo}).
		OrderBy("`id` ASC").
		ToSql()
	if err != nil {
		return nil, err
	}
	var rows []model.TMerchantBatchTaskItem
	if err := svcCtx.DB.QueryRowsCtx(ctx, &rows, querySQL, args...); err != nil {
		return nil, err
	}
	items := make([]*pb.MerchantBatchTaskItemInfo, 0, len(rows))
	for i := range rows {
		items = append(items, batchTaskItemModelToPB(&rows[i]))
	}
	return items, nil
}

func isValidFourDigitMCC(s string) bool {
	if s == "" {
		return true
	}
	if len(s) != 4 {
		return false
	}
	for i := 0; i < 4; i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func isValidJSONString(raw string) bool {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return true
	}
	var v any
	return json.Unmarshal([]byte(trimmed), &v) == nil
}

func isValidJSONObject(raw string) bool {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return false
	}
	var m map[string]any
	return json.Unmarshal([]byte(trimmed), &m) == nil
}
