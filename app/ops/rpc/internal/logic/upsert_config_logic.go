package logic

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/ops/domain"
	"trade_go/app/ops/model"
	"trade_go/app/ops/rpc/internal/svc"
	"trade_go/app/ops/rpc/pb"
)

// UpsertConfigLogic 实现平台全局 KV 参数的创建与版本递增更新。
type UpsertConfigLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewUpsertConfigLogic 创建全局参数写入逻辑实例。
func NewUpsertConfigLogic(ctx context.Context, svcCtx *svc.ServiceContext) *UpsertConfigLogic {
	return &UpsertConfigLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ValidateConfigValue 委托领域包校验全局参数值类型合法性。
func ValidateConfigValue(valueType, rawValue string) error {
	return domain.ValidateConfigValue(valueType, rawValue)
}

// UpsertConfig 按 config_key 创建或更新全局参数；敏感配置使用 AEAD 加密落库且自动递增版本号。
func (l *UpsertConfigLogic) UpsertConfig(in *pb.UpsertConfigReq) (*pb.UpsertConfigResp, error) {
	cfgKey := strings.TrimSpace(in.GetConfigKey())
	if cfgKey == "" {
		return nil, invalidArg("config_key is required")
	}
	cfgGroup := strings.TrimSpace(in.GetConfigGroup())
	if cfgGroup == "" {
		cfgGroup = "platform"
	}
	valType := strings.ToLower(strings.TrimSpace(in.GetValueType()))
	if valType == "" {
		valType = "string"
	}

	st := int64(in.GetStatus())
	if st == 0 {
		st = 1
	}
	if st != 1 && st != 2 {
		return nil, invalidArg("status must be 1 or 2")
	}

	existing, err := l.svcCtx.ConfigModel.FindOneByConfigKey(l.ctx, cfgKey)
	if err != nil && !errors.Is(err, model.ErrNotFound) {
		return nil, err
	}

	rawVal := in.GetConfigValue()
	isSecret := in.GetIsSecret()
	if existing != nil && existing.IsSecret == 1 {
		// 若已有敏感配置在编辑时提交空串或脱敏占位符，则保留原密文不变
		if strings.TrimSpace(rawVal) == "" || strings.TrimSpace(rawVal) == MaskedSecretPlaceholder {
			isSecret = true
		}
	}

	var storedVal sql.NullString
	if isSecret {
		if existing != nil && (strings.TrimSpace(rawVal) == "" || strings.TrimSpace(rawVal) == MaskedSecretPlaceholder) {
			storedVal = existing.ConfigValue
		} else {
			if err := ValidateConfigValue(valType, rawVal); err != nil {
				return nil, invalidArg("%v", err)
			}
			if l.svcCtx.AEAD == nil {
				return nil, status.Error(codes.FailedPrecondition, "未配置主加密密钥（SecretCrypto / OPS_SECRET_KEY_V1），拒绝存储敏感配置")
			}
			enc, encErr := l.svcCtx.AEAD.Encrypt([]byte(rawVal))
			if encErr != nil {
				return nil, status.Errorf(codes.Internal, "encrypt secret config failed: %v", encErr)
			}
			storedVal = sql.NullString{String: enc, Valid: true}
		}
	} else {
		if err := ValidateConfigValue(valType, rawVal); err != nil {
			return nil, invalidArg("%v", err)
		}
		storedVal = sql.NullString{String: rawVal, Valid: true}
	}

	isSecretInt := int64(0)
	if isSecret {
		isSecretInt = 1
	}
	op := strings.TrimSpace(in.GetOperator())
	if op == "" {
		op = "system"
	}

	beforeSnap := configAuditSnapshot(existing)
	var saved *model.TOpsConfig
	if existing == nil {
		row := &model.TOpsConfig{
			ConfigGroup: cfgGroup,
			ConfigKey:   cfgKey,
			ConfigValue: storedVal,
			ValueType:   valType,
			IsSecret:    isSecretInt,
			Status:      st,
			Version:     1,
			Description: strings.TrimSpace(in.GetDescription()),
			UpdatedBy:   op,
		}
		res, insErr := l.svcCtx.ConfigModel.Insert(l.ctx, row)
		if insErr != nil {
			return nil, insErr
		}
		id, _ := res.LastInsertId()
		row.Id = id
		saved, err = l.svcCtx.ConfigModel.FindOne(l.ctx, id)
		if err != nil {
			saved = row
		}
	} else {
		existing.ConfigGroup = cfgGroup
		existing.ConfigValue = storedVal
		existing.ValueType = valType
		existing.IsSecret = isSecretInt
		existing.Status = st
		existing.Version++
		existing.Description = strings.TrimSpace(in.GetDescription())
		existing.UpdatedBy = op
		if updErr := l.svcCtx.ConfigModel.Update(l.ctx, existing); updErr != nil {
			return nil, updErr
		}
		saved = existing
	}

	writeAuditLog(l.ctx, l.svcCtx, "config.upsert", "config", saved.ConfigKey, op, saved.Description, beforeSnap, configAuditSnapshot(saved))

	return &pb.UpsertConfigResp{
		Config: configModelToPB(saved, "", false),
	}, nil
}
