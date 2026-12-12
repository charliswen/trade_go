package logic

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/payout/domain"
	"trade_go/app/payout/model"
	"trade_go/app/payout/rpc/internal/svc"
	"trade_go/app/payout/rpc/pb"
)

// UpsertPayoutMerchantPolicyLogic 负责按 (merchant_id, app_id, currency) 幂等保存代付风控与二次确认策略。
type UpsertPayoutMerchantPolicyLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewUpsertPayoutMerchantPolicyLogic 创建代付策略保存处理器。
func NewUpsertPayoutMerchantPolicyLogic(ctx context.Context, svcCtx *svc.ServiceContext) *UpsertPayoutMerchantPolicyLogic {
	return &UpsertPayoutMerchantPolicyLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// UpsertPayoutMerchantPolicy 校验外/内扣方式、余额比例、防重间隔与催办超时参数并落库；
// 编辑默认保留突发挂起标志 burst_hold_active，仅在显式传 release_burst_hold=true 时解除挂起并记录解除时间。
func (l *UpsertPayoutMerchantPolicyLogic) UpsertPayoutMerchantPolicy(in *pb.UpsertPayoutMerchantPolicyReq) (*pb.UpsertPayoutMerchantPolicyResp, error) {
	if in.MerchantId == 0 {
		return nil, status.Error(codes.InvalidArgument, "merchant_id is required")
	}
	currency, err := domain.NormalizeCurrency(in.Currency, false)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	deductMode, balanceRatio, confirmThreshold, err := domain.ValidatePayoutPolicy(
		in.DeductMode,
		in.BalanceRatioLimit,
		in.ConfirmAmountThreshold,
		in.ConfirmRemind_1Min,
		in.ConfirmRemind_2Min,
		in.ConfirmTimeoutMin,
	)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}

	approvers := normalizeApprovers(in.ConfirmApprovers)
	if len(approvers) > 512 {
		return nil, status.Error(codes.InvalidArgument, "confirm_approvers exceeds 512 characters")
	}
	apiVersion := strings.TrimSpace(in.ApiVersion)
	if len(apiVersion) > 32 {
		return nil, status.Error(codes.InvalidArgument, "api_version exceeds 32 characters")
	}
	remark := strings.TrimSpace(in.Remark)
	if len(remark) > 512 {
		return nil, status.Error(codes.InvalidArgument, "remark exceeds 512 characters")
	}

	burstWindow := in.BurstWindowSec
	if burstWindow == 0 {
		burstWindow = 5
	}
	var unclaimedInt int64
	if in.UnclaimedEnabled {
		unclaimedInt = 1
	}

	current, err := l.svcCtx.MerchantPolicyModel.FindOneByMerchantIdAppIdCurrency(l.ctx, int64(in.MerchantId), int64(in.AppId), currency)
	if err != nil && !errors.Is(err, model.ErrNotFound) {
		return nil, status.Errorf(codes.Internal, "query payout merchant policy failed: %v", err)
	}

	if errors.Is(err, model.ErrNotFound) {
		res, err := l.svcCtx.MerchantPolicyModel.Insert(l.ctx, &model.TPayoutMerchantPolicy{
			MerchantId:             int64(in.MerchantId),
			AppId:                  int64(in.AppId),
			Currency:               currency,
			DeductMode:             int64(deductMode),
			BalanceRatioLimit:      balanceRatio,
			DupCheckIntervalSec:    int64(in.DupCheckIntervalSec),
			ConfirmAmountThreshold: confirmThreshold,
			BurstWindowSec:         int64(burstWindow),
			BurstCountThreshold:    int64(in.BurstCountThreshold),
			BurstHoldActive:        0,
			ConfirmApprovers:       approvers,
			ConfirmRemind1Min:      int64(in.ConfirmRemind_1Min),
			ConfirmRemind2Min:      int64(in.ConfirmRemind_2Min),
			ConfirmTimeoutMin:      int64(in.ConfirmTimeoutMin),
			UnclaimedEnabled:       unclaimedInt,
			ApiVersion:             apiVersion,
			Remark:                 remark,
		})
		if err != nil {
			if isDuplicateEntryErr(err) {
				return nil, status.Error(codes.AlreadyExists, "payout merchant policy already exists")
			}
			return nil, status.Errorf(codes.Internal, "insert payout merchant policy failed: %v", err)
		}
		id, err := res.LastInsertId()
		if err != nil {
			return nil, status.Errorf(codes.Internal, "read inserted payout policy id failed: %v", err)
		}
		if err := l.svcCtx.MerchantPolicyModel.SetAllowEmptyMemberID(l.ctx, id, in.AllowEmptyMemberId); err != nil {
			return nil, status.Errorf(codes.Internal, "save allow_empty_member_id failed: %v", err)
		}
		created, err := l.svcCtx.MerchantPolicyModel.FindOne(l.ctx, id)
		if err != nil {
			return nil, status.Errorf(codes.Internal, "load created payout policy failed: %v", err)
		}
		item := toPayoutMerchantPolicyInfo(created)
		item.AllowEmptyMemberId = in.AllowEmptyMemberId
		return &pb.UpsertPayoutMerchantPolicyResp{Item: item}, nil
	}

	current.DeductMode = int64(deductMode)
	current.BalanceRatioLimit = balanceRatio
	current.DupCheckIntervalSec = int64(in.DupCheckIntervalSec)
	current.ConfirmAmountThreshold = confirmThreshold
	current.BurstWindowSec = int64(burstWindow)
	current.BurstCountThreshold = int64(in.BurstCountThreshold)
	// 默认不清空既有的短时突发挂起标记，仅当运营人工确认解除时才复位并写解除时间戳。
	if in.ReleaseBurstHold {
		current.BurstHoldActive = 0
		current.BurstReleasedAt = sql.NullTime{Time: time.Now().UTC().Truncate(time.Second), Valid: true}
	}
	current.ConfirmApprovers = approvers
	current.ConfirmRemind1Min = int64(in.ConfirmRemind_1Min)
	current.ConfirmRemind2Min = int64(in.ConfirmRemind_2Min)
	current.ConfirmTimeoutMin = int64(in.ConfirmTimeoutMin)
	current.UnclaimedEnabled = unclaimedInt
	current.ApiVersion = apiVersion
	current.Remark = remark

	if err := l.svcCtx.MerchantPolicyModel.Update(l.ctx, current); err != nil {
		return nil, status.Errorf(codes.Internal, "update payout merchant policy failed: %v", err)
	}
	if err := l.svcCtx.MerchantPolicyModel.SetAllowEmptyMemberID(l.ctx, current.Id, in.AllowEmptyMemberId); err != nil {
		return nil, status.Errorf(codes.Internal, "update allow_empty_member_id failed: %v", err)
	}
	_ = l.svcCtx.MerchantPolicyModel.EvictCache(l.ctx, current.Id, current.MerchantId, current.AppId, current.Currency)

	updated, err := l.svcCtx.MerchantPolicyModel.FindOne(l.ctx, current.Id)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "reload payout merchant policy failed: %v", err)
	}
	item := toPayoutMerchantPolicyInfo(updated)
	item.AllowEmptyMemberId = in.AllowEmptyMemberId
	return &pb.UpsertPayoutMerchantPolicyResp{Item: item}, nil
}

func normalizeApprovers(raw string) string {
	if strings.TrimSpace(raw) == "" {
		return ""
	}
	seen := make(map[string]struct{})
	out := make([]string, 0)
	for _, part := range strings.Split(raw, ",") {
		item := strings.TrimSpace(part)
		if item == "" {
			continue
		}
		if _, dup := seen[item]; dup {
			continue
		}
		seen[item] = struct{}{}
		out = append(out, item)
	}
	return strings.Join(out, ",")
}
