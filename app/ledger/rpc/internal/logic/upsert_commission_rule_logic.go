package logic

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/ledger/kernel"
	"trade_go/app/ledger/model"
	"trade_go/app/ledger/rpc/internal/svc"
	"trade_go/app/ledger/rpc/pb"
	"trade_go/pkg/money"
)

// UpsertCommissionRuleLogic 创建或更新代理/介绍人返佣费率规则。
type UpsertCommissionRuleLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewUpsertCommissionRuleLogic 创建返佣规则写入处理器。
func NewUpsertCommissionRuleLogic(ctx context.Context, svcCtx *svc.ServiceContext) *UpsertCommissionRuleLogic {
	return &UpsertCommissionRuleLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// UpsertCommissionRule 校验计佣模式、费率及保底封顶参数后写入或更新返佣规则。
func (l *UpsertCommissionRuleLogic) UpsertCommissionRule(in *pb.UpsertCommissionRuleReq) (*pb.UpsertCommissionRuleResp, error) {
	if in.BeneficiaryId == 0 {
		return nil, status.Error(codes.InvalidArgument, "beneficiary_id is required")
	}
	ccy := strings.ToUpper(strings.TrimSpace(in.Currency))
	methodCode := strings.ToUpper(strings.TrimSpace(in.MethodCode))
	countryCode := strings.ToUpper(strings.TrimSpace(in.CountryCode))
	if countryCode != "" && len(countryCode) != 2 {
		return nil, status.Error(codes.InvalidArgument, "country_code must be empty or 2-letter ISO code")
	}

	baseRate, _, err := parseOptionalNonNegDecimal(in.BaseFeeRate, "base_fee_rate", money.DBRateScale)
	if err != nil {
		return nil, err
	}
	baseFixed, _, err := parseOptionalNonNegDecimal(in.BaseFixedFee, "base_fixed_fee", money.DBAmountScale)
	if err != nil {
		return nil, err
	}
	commRate, _, err := parseOptionalNonNegDecimal(in.CommRate, "comm_rate", money.DBRateScale)
	if err != nil {
		return nil, err
	}
	commFixed, _, err := parseOptionalNonNegDecimal(in.CommFixedAmount, "comm_fixed_amount", money.DBAmountScale)
	if err != nil {
		return nil, err
	}
	minComm, _, err := parseOptionalNonNegDecimal(in.MinCommAmount, "min_comm_amount", money.DBAmountScale)
	if err != nil {
		return nil, err
	}
	maxComm, _, err := parseOptionalNonNegDecimal(in.MaxCommAmount, "max_comm_amount", money.DBAmountScale)
	if err != nil {
		return nil, err
	}

	if err := kernel.ValidateCommissionRule(
		int64(in.BeneficiaryType), int64(in.BizType), int64(in.CalcMode), ccy,
		kernel.CommissionRuleInput{
			CalcMode:        int64(in.CalcMode),
			BaseFeeRate:     baseRate,
			BaseFixedFee:    baseFixed,
			CommRate:        commRate,
			CommFixedAmount: commFixed,
			MinCommAmount:   minComm,
			MaxCommAmount:   maxComm,
		},
	); err != nil {
		return nil, mapKernelErr(err)
	}

	effAt, err := parseOptionalRFC3339(in.EffectiveAt, "effective_at")
	if err != nil {
		return nil, err
	}
	expAt, err := parseOptionalRFC3339(in.ExpireAt, "expire_at")
	if err != nil {
		return nil, err
	}
	if effAt.Valid && expAt.Valid && !expAt.Time.After(effAt.Time) {
		return nil, status.Error(codes.InvalidArgument, "expire_at must be after effective_at")
	}

	priority := int64(in.Priority)
	if priority <= 0 {
		priority = 100
	}
	ruleStatus := int64(in.Status)
	if ruleStatus == 0 {
		ruleStatus = 1
	}
	if ruleStatus != 1 && ruleStatus != 2 {
		return nil, status.Error(codes.InvalidArgument, "status must be 1(enabled) or 2(disabled)")
	}
	remark := strings.TrimSpace(in.Remark)

	var targetID int64
	if in.Id > 0 {
		existing, err := l.svcCtx.CommissionRuleModel.FindOne(l.ctx, int64(in.Id))
		if err != nil {
			if errors.Is(err, model.ErrNotFound) || errors.Is(err, sql.ErrNoRows) {
				return nil, status.Errorf(codes.NotFound, "commission rule %d not found", in.Id)
			}
			return nil, status.Errorf(codes.Internal, "query commission rule %d failed: %v", in.Id, err)
		}
		ruleCode := strings.TrimSpace(in.RuleCode)
		if ruleCode == "" {
			ruleCode = existing.RuleCode
		}
		if _, err := l.svcCtx.DB.ExecCtx(l.ctx,
			`UPDATE t_ledger_commission_rule
			    SET rule_code = ?, beneficiary_type = ?, beneficiary_id = ?, merchant_id = ?,
			        biz_type = ?, method_code = ?, country_code = ?, currency = ?, calc_mode = ?,
			        base_fee_rate = ?, base_fixed_fee = ?, comm_rate = ?, comm_fixed_amount = ?,
			        min_comm_amount = ?, max_comm_amount = ?, priority = ?, effective_at = ?,
			        expire_at = ?, status = ?, remark = ?, updated_by = ?
			  WHERE id = ?`,
			ruleCode, in.BeneficiaryType, in.BeneficiaryId, in.MerchantId,
			in.BizType, methodCode, countryCode, ccy, in.CalcMode,
			baseRate, baseFixed, commRate, commFixed,
			minComm, maxComm, priority, effAt, expAt, ruleStatus, remark, in.OperatorId, in.Id,
		); err != nil {
			if isMySQLDuplicateErr(err) {
				return nil, status.Errorf(codes.AlreadyExists, "rule_code %q already exists", ruleCode)
			}
			return nil, status.Errorf(codes.Internal, "update commission rule %d failed: %v", in.Id, err)
		}
		_ = l.svcCtx.CommissionRuleModel.EvictCache(l.ctx, existing)
		targetID = int64(in.Id)
	} else {
		ruleCode := strings.TrimSpace(in.RuleCode)
		if ruleCode == "" {
			ruleCode = l.svcCtx.IDGen.Next("CR")
		}
		res, err := l.svcCtx.DB.ExecCtx(l.ctx,
			`INSERT INTO t_ledger_commission_rule (
			   rule_code, beneficiary_type, beneficiary_id, merchant_id, biz_type,
			   method_code, country_code, currency, calc_mode, base_fee_rate, base_fixed_fee,
			   comm_rate, comm_fixed_amount, min_comm_amount, max_comm_amount, priority,
			   effective_at, expire_at, status, remark, created_by, updated_by
			 ) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			ruleCode, in.BeneficiaryType, in.BeneficiaryId, in.MerchantId, in.BizType,
			methodCode, countryCode, ccy, in.CalcMode, baseRate, baseFixed,
			commRate, commFixed, minComm, maxComm, priority,
			effAt, expAt, ruleStatus, remark, in.OperatorId, in.OperatorId,
		)
		if err != nil {
			if isMySQLDuplicateErr(err) {
				return nil, status.Errorf(codes.AlreadyExists, "rule_code %q already exists", ruleCode)
			}
			return nil, status.Errorf(codes.Internal, "insert commission rule failed: %v", err)
		}
		targetID, err = res.LastInsertId()
		if err != nil {
			return nil, status.Errorf(codes.Internal, "read inserted commission rule id failed: %v", err)
		}
	}

	var saved model.TLedgerCommissionRule
	if err := l.svcCtx.DB.QueryRowCtx(l.ctx, &saved,
		`SELECT id, rule_code, beneficiary_type, beneficiary_id, merchant_id, biz_type,
		        method_code, country_code, currency, calc_mode, base_fee_rate, base_fixed_fee,
		        comm_rate, comm_fixed_amount, min_comm_amount, max_comm_amount, priority,
		        effective_at, expire_at, status, remark, created_by, updated_by, created_at, updated_at
		   FROM t_ledger_commission_rule
		  WHERE id = ?`, targetID,
	); err != nil && !errors.Is(err, sqlx.ErrNotFound) {
		return nil, status.Errorf(codes.Internal, "reload commission rule %d failed: %v", targetID, err)
	}
	_ = l.svcCtx.CommissionRuleModel.EvictCache(l.ctx, &saved)

	return &pb.UpsertCommissionRuleResp{Rule: commissionRuleToPB(&saved)}, nil
}
