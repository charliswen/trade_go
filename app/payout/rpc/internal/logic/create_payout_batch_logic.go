package logic

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	merchantpb "trade_go/app/merchant/rpc/pb"
	"trade_go/app/payout/model"
	"trade_go/app/payout/rpc/internal/svc"
	"trade_go/app/payout/rpc/pb"
	"trade_go/pkg/money"
)

// 批量代付批次状态常量（对应 t_payout_batch.status）。
const (
	BatchStatusValidating     int64 = 1 // 校验中
	BatchStatusPendingConfirm int64 = 2 // 待确认
	BatchStatusProcessing     int64 = 3 // 处理中
	BatchStatusCompleted      int64 = 4 // 已完成
	BatchStatusRejected       int64 = 5 // 已驳回/失败
)

const maxPayoutBatchItems = 500

// CreatePayoutBatchLogic 处理批量代付批次创建、明细预检、逐笔派发与实时进度汇总。
type CreatePayoutBatchLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewCreatePayoutBatchLogic 创建批量代付建批处理器。
func NewCreatePayoutBatchLogic(ctx context.Context, svcCtx *svc.ServiceContext) *CreatePayoutBatchLogic {
	return &CreatePayoutBatchLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// CreatePayoutBatch 创建批量代付批次，校验明细总额并逐笔调用 CreatePayoutOrder 落单，随后自动汇总批次进度。
func (l *CreatePayoutBatchLogic) CreatePayoutBatch(in *pb.CreatePayoutBatchReq) (*pb.CreatePayoutBatchResp, error) {
	if l.svcCtx.BatchModel == nil {
		return nil, status.Error(codes.Unavailable, "payout batch model unavailable")
	}
	currency := strings.ToUpper(strings.TrimSpace(in.Currency))
	if currency == "" {
		return nil, status.Error(codes.InvalidArgument, "currency is required")
	}
	if len(in.Items) == 0 {
		return nil, status.Error(codes.InvalidArgument, "batch items cannot be empty")
	}
	if len(in.Items) > maxPayoutBatchItems {
		return nil, status.Errorf(codes.InvalidArgument, "batch items exceed maximum limit %d", maxPayoutBatchItems)
	}

	merchantID := in.MerchantId
	merchantNo := strings.TrimSpace(in.MerchantNo)
	if merchantID == 0 && merchantNo == "" {
		return nil, status.Error(codes.InvalidArgument, "merchant_id or merchant_no is required")
	}
	if l.svcCtx.MerchantRpc != nil {
		access, err := l.svcCtx.MerchantRpc.VerifyMerchantAccess(l.ctx, &merchantpb.VerifyMerchantAccessReq{
			MerchantId: merchantID,
			MerchantNo: merchantNo,
			AppId:      in.AppId,
			BizType:    2,
			Currency:   currency,
		})
		if err != nil {
			return nil, status.Errorf(codes.Unavailable, "verify merchant access failed: %v", err)
		}
		if !access.Allowed {
			return nil, status.Errorf(codes.PermissionDenied, "merchant payout access denied: %s", access.DenyReason)
		}
		if access.Merchant != nil {
			merchantID = access.Merchant.Id
			merchantNo = access.Merchant.MerchantNo
		}
	}
	if merchantID == 0 {
		return nil, status.Error(codes.InvalidArgument, "unable to resolve merchant_id")
	}

	// 1. 预检所有明细基础格式与总金额
	totalAmount := decimal.Zero
	for i, it := range in.Items {
		if it == nil {
			return nil, status.Errorf(codes.InvalidArgument, "item[%d] is nil", i)
		}
		amt, err := money.Parse(it.ApplyAmount)
		if err != nil || !amt.IsPositive() {
			return nil, status.Errorf(codes.InvalidArgument, "item[%d] invalid apply_amount %q", i, it.ApplyAmount)
		}
		if strings.TrimSpace(it.AccountNo) == "" || strings.TrimSpace(it.AccountName) == "" {
			return nil, status.Errorf(codes.InvalidArgument, "item[%d] account_no and account_name are required", i)
		}
		if strings.TrimSpace(it.MethodCode) == "" {
			return nil, status.Errorf(codes.InvalidArgument, "item[%d] method_code is required", i)
		}
		totalAmount = totalAmount.Add(money.RoundAmount(amt))
	}

	// 2. 落库批次主单
	batchNo := l.svcCtx.IDGen.Next("PB")
	initStatus := BatchStatusProcessing
	if !in.AutoExecute {
		initStatus = BatchStatusPendingConfirm
	}
	batch := &model.TPayoutBatch{
		BatchNo:       batchNo,
		MerchantId:    int64(merchantID),
		MerchantNo:    merchantNo,
		Currency:      currency,
		TotalCount:    int64(len(in.Items)),
		TotalAmount:   money.RoundAmount(totalAmount),
		SuccessCount:  0,
		SuccessAmount: decimal.Zero,
		FailedCount:   0,
		Status:        initStatus,
		FileKey:       truncateStr(strings.TrimSpace(in.FileKey), 250),
		OperatorId:    int64(in.OperatorId),
		Remark:        truncateStr(strings.TrimSpace(in.Remark), 500),
	}
	res, err := l.svcCtx.BatchModel.Insert(l.ctx, batch)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "insert payout batch failed: %v", err)
	}
	if id, idErr := res.LastInsertId(); idErr == nil {
		batch.Id = id
	}

	// 3. 逐笔调用 CreatePayoutOrder 落单（自带幂等、防重、风控、冻结与路由派发全链路）
	results := make([]*pb.PayoutBatchItemResult, 0, len(in.Items))
	var accepted, rejected int64
	orderLogic := NewCreatePayoutOrderLogic(l.ctx, l.svcCtx)
	for i, it := range in.Items {
		mOrderNo := strings.TrimSpace(it.MerchantOrderNo)
		if mOrderNo == "" {
			mOrderNo = fmt.Sprintf("%s_%04d", batchNo, i+1)
		}
		orderResp, oErr := orderLogic.CreatePayoutOrder(&pb.CreatePayoutOrderReq{
			TraceId:         strings.TrimSpace(in.TraceId),
			MerchantId:      merchantID,
			MerchantNo:      merchantNo,
			AppId:           in.AppId,
			MerchantOrderNo: mOrderNo,
			BatchNo:         batchNo,
			MethodCode:      strings.TrimSpace(it.MethodCode),
			CountryCode:     strings.TrimSpace(it.CountryCode),
			Currency:        currency,
			ApplyAmount:     strings.TrimSpace(it.ApplyAmount),
			PayeeType:       strings.TrimSpace(it.PayeeType),
			BankCode:        strings.TrimSpace(it.BankCode),
			BankName:        strings.TrimSpace(it.BankName),
			AccountNo:       strings.TrimSpace(it.AccountNo),
			AccountName:     strings.TrimSpace(it.AccountName),
			RoutingNo:       strings.TrimSpace(it.RoutingNo),
			SwiftBic:        strings.TrimSpace(it.SwiftBic),
			MemberId:        strings.TrimSpace(it.MemberId),
			PayeePhone:      strings.TrimSpace(it.PayeePhone),
			PayeeEmail:      strings.TrimSpace(it.PayeeEmail),
			Remark:          strings.TrimSpace(it.Remark),
			OrderFrom:       3, // 3: 批量代付
		})
		if oErr != nil {
			rejected++
			results = append(results, &pb.PayoutBatchItemResult{
				Index:           int32(i + 1),
				MerchantOrderNo: mOrderNo,
				Accepted:        false,
				ErrorMsg:        oErr.Error(),
			})
			continue
		}
		accepted++
		var oNo string
		if orderResp != nil && orderResp.Order != nil {
			oNo = orderResp.Order.OrderNo
		}
		results = append(results, &pb.PayoutBatchItemResult{
			Index:           int32(i + 1),
			MerchantOrderNo: mOrderNo,
			OrderNo:         oNo,
			Accepted:        true,
			RequireConfirm:  orderResp != nil && orderResp.RequireConfirm,
		})
	}

	// 4. 实时回算批次进度（含全拒单立即标记失败/完成）
	if updated := refreshPayoutBatchProgress(l.ctx, l.svcCtx, batchNo, rejected); updated != nil {
		batch = updated
	}

	return &pb.CreatePayoutBatchResp{
		Batch:         batchToPB(batch),
		AcceptedCount: accepted,
		RejectedCount: rejected,
		Results:       results,
	}, nil
}

// batchToPB 将批量代付批次模型转换为标准 Protobuf 视图。
func batchToPB(b *model.TPayoutBatch) *pb.PayoutBatchInfo {
	if b == nil {
		return nil
	}
	return &pb.PayoutBatchInfo{
		Id:            uint64(b.Id),
		BatchNo:       b.BatchNo,
		MerchantId:    uint64(b.MerchantId),
		MerchantNo:    b.MerchantNo,
		Currency:      b.Currency,
		TotalCount:    b.TotalCount,
		TotalAmount:   b.TotalAmount.String(),
		SuccessCount:  b.SuccessCount,
		SuccessAmount: b.SuccessAmount.String(),
		FailedCount:   b.FailedCount,
		Status:        int32(b.Status),
		FileKey:       b.FileKey,
		OperatorId:    uint64(b.OperatorId),
		Remark:        b.Remark,
		CreatedAt:     b.CreatedAt.UTC().Format(time.RFC3339),
		UpdatedAt:     b.UpdatedAt.UTC().Format(time.RFC3339),
	}
}

// refreshPayoutBatchProgress 基于 t_payout_order 子单实况聚合更新 t_payout_batch 的成功/失败笔数、成功金额与批次终态。
func refreshPayoutBatchProgress(ctx context.Context, svcCtx *svc.ServiceContext, batchNo string, preRejected ...int64) *model.TPayoutBatch {
	batchNo = strings.TrimSpace(batchNo)
	if svcCtx == nil || svcCtx.BatchModel == nil || svcCtx.DB == nil || batchNo == "" {
		return nil
	}
	batch, err := svcCtx.BatchModel.FindOneByBatchNo(ctx, batchNo)
	if err != nil || batch == nil {
		return nil
	}
	type batchAggRow struct {
		TotalOrders   int64          `db:"total_orders"`
		SuccessCnt    int64          `db:"success_cnt"`
		FailedCnt     int64          `db:"failed_cnt"`
		PendingConf   int64          `db:"pending_conf"`
		SuccessAmtRaw sql.NullString `db:"success_amt"`
	}
	var agg batchAggRow
	qErr := svcCtx.DB.QueryRowCtx(ctx, &agg,
		"SELECT "+
			"COUNT(1) AS `total_orders`, "+
			"COALESCE(SUM(CASE WHEN `status` IN (4, 5) THEN 1 ELSE 0 END), 0) AS `success_cnt`, "+
			"COALESCE(SUM(CASE WHEN `status` IN (6, 7) THEN 1 ELSE 0 END), 0) AS `failed_cnt`, "+
			"COALESCE(SUM(CASE WHEN `status` = 1 THEN 1 ELSE 0 END), 0) AS `pending_conf`, "+
			"COALESCE(SUM(CASE WHEN `status` = 4 THEN `apply_amount` WHEN `status` = 5 THEN `success_amount` ELSE 0 END), 0) AS `success_amt` "+
			"FROM `t_payout_order` WHERE `batch_no` = ?",
		batchNo,
	)
	if qErr != nil {
		return batch
	}

	var preRej int64
	if len(preRejected) > 0 && preRejected[0] > 0 {
		preRej = preRejected[0]
	}
	if batch.TotalCount > agg.TotalOrders && preRej == 0 {
		// 建批阶段被前置校验拒绝的笔数已计入总笔数差额
		preRej = batch.TotalCount - agg.TotalOrders
	}

	successAmt := decimal.Zero
	if agg.SuccessAmtRaw.Valid {
		if v, pErr := money.Parse(agg.SuccessAmtRaw.String); pErr == nil {
			successAmt = money.RoundAmount(v)
		}
	}

	batch.SuccessCount = agg.SuccessCnt
	batch.SuccessAmount = successAmt
	batch.FailedCount = agg.FailedCnt + preRej

	// 已驳回的批次不再覆盖状态
	if batch.Status != BatchStatusRejected {
		doneCount := batch.SuccessCount + batch.FailedCount
		switch {
		case batch.TotalCount > 0 && doneCount >= batch.TotalCount:
			if batch.SuccessCount == 0 && batch.FailedCount == batch.TotalCount {
				batch.Status = BatchStatusRejected
			} else {
				batch.Status = BatchStatusCompleted
			}
		case agg.PendingConf > 0 && agg.PendingConf == agg.TotalOrders:
			batch.Status = BatchStatusPendingConfirm
		default:
			batch.Status = BatchStatusProcessing
		}
	}
	_ = svcCtx.BatchModel.Update(ctx, batch)
	return batch
}
