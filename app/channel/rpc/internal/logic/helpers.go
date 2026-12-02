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

	"github.com/charliswen/trade_go/app/channel/adapter"
	"github.com/charliswen/trade_go/app/channel/model"
	"github.com/charliswen/trade_go/app/channel/rpc/internal/svc"
)

// resolveTargetCode 优先使用自定义子商户账号编码（account_code），为空时回退至通道编码（channel_code）。
func resolveTargetCode(accountCode, channelCode string) string {
	if s := strings.TrimSpace(accountCode); s != "" {
		return s
	}
	return strings.TrimSpace(channelCode)
}

// mapAdapterErr 将适配器哨兵错误映射为标准化 gRPC 状态码；未知错误返回 nil 表示按上游通信异常（UNKNOWN）降级处理。
func mapAdapterErr(targetCode string, err error) error {
	if err == nil {
		return nil
	}
	switch {
	case errors.Is(err, adapter.ErrOrderNotFound), errors.Is(err, adapter.ErrAdapterNotFound):
		return status.Errorf(codes.NotFound, "channel %q or order not found: %v", targetCode, err)
	case errors.Is(err, adapter.ErrChannelDisabled):
		return status.Errorf(codes.FailedPrecondition, "channel %q disabled: %v", targetCode, err)
	case errors.Is(err, adapter.ErrNotSupported):
		return status.Errorf(codes.Unimplemented, "channel %q capability not supported: %v", targetCode, err)
	case errors.Is(err, adapter.ErrInvalidRequest), errors.Is(err, adapter.ErrInvalidCredentials):
		return status.Errorf(codes.InvalidArgument, "channel %q invalid request or credentials: %v", targetCode, err)
	default:
		return nil
	}
}

// maxInt64 返回两个 int64 中的较大值，用于防止时钟误差产生负耗时。
func maxInt64(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}

// insertPayinLogSafe 将代收/退款报文日志写入 t_channel_payin_log；Model 未初始化或写库失败不阻断主流程。
func insertPayinLogSafe(ctx context.Context, logger logx.Logger, svcCtx *svc.ServiceContext, rec *model.TChannelPayinLog) uint64 {
	if svcCtx == nil || svcCtx.PayinLogModel == nil || rec == nil {
		return 0
	}
	res, err := svcCtx.PayinLogModel.Insert(ctx, rec)
	if err != nil {
		if logger != nil {
			logger.Errorf("insert t_channel_payin_log failed for order=%s action=%s: %v", rec.OrderNo, rec.Action, err)
		}
		return 0
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0
	}
	return uint64(id)
}

// insertPayoutLogSafe 将代付/取消报文日志写入 t_channel_payout_log；Model 未初始化或写库失败不阻断主流程。
func insertPayoutLogSafe(ctx context.Context, logger logx.Logger, svcCtx *svc.ServiceContext, rec *model.TChannelPayoutLog) uint64 {
	if svcCtx == nil || svcCtx.PayoutLogModel == nil || rec == nil {
		return 0
	}
	res, err := svcCtx.PayoutLogModel.Insert(ctx, rec)
	if err != nil {
		if logger != nil {
			logger.Errorf("insert t_channel_payout_log failed for order=%s action=%s: %v", rec.OrderNo, rec.Action, err)
		}
		return 0
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0
	}
	return uint64(id)
}

func formatTimePtr(t *time.Time) string {
	if t == nil || t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}

func nullString(s string) sql.NullString {
	return sql.NullString{String: s, Valid: s != ""}
}
