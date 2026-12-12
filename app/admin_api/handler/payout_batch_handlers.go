package handler

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/zeromicro/go-zero/rest/pathvar"

	"trade_go/app/admin_api/svc"
	payoutpb "trade_go/app/payout/rpc/pb"
	"trade_go/pkg/adminauth"
	"trade_go/pkg/errx"
	"trade_go/pkg/trace"
)

// updatePayoutCreateFailHandler 运营更新代付下单失败记录处置状态（PUT /v1/payout/create-fails/:fail_no）。
func updatePayoutCreateFailHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ac, _ := adminauth.FromContext(r.Context())
		failNo := strings.TrimSpace(pathvar.Vars(r)["fail_no"])
		var body struct {
			HandleStatus int32  `json:"handle_status"`
			HandleRemark string `json:"handle_remark"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid update create fail body"))
			return
		}
		resp, err := svcCtx.PayoutRpc.UpdatePayoutCreateFail(r.Context(), &payoutpb.UpdatePayoutCreateFailReq{
			FailNo:       failNo,
			HandleStatus: body.HandleStatus,
			HandleRemark: body.HandleRemark,
			HandlerId:    ac.AccountID,
		})
		if err != nil {
			writeTradeRPCError(w, r, "failed to update payout create fail", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// remindPayoutConfirmHandler 运营手动催办待二次确认代付单（POST /v1/payout/confirms/:confirm_no/remind）。
func remindPayoutConfirmHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ac, _ := adminauth.FromContext(r.Context())
		confirmNo := strings.TrimSpace(pathvar.Vars(r)["confirm_no"])
		var body struct {
			Note string `json:"note"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		resp, err := svcCtx.PayoutRpc.RemindPayoutConfirm(r.Context(), &payoutpb.RemindPayoutConfirmReq{
			TraceId:    trace.FromContext(r.Context()),
			ConfirmNo:  confirmNo,
			OperatorId: ac.AccountID,
			Note:       body.Note,
		})
		if err != nil {
			writeTradeRPCError(w, r, "failed to remind payout confirm", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// releasePayoutBurstHoldHandler 运营解除商户短时突发挂起状态（POST /v1/payout/policies/:id/release-burst）。
func releasePayoutBurstHoldHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ac, _ := adminauth.FromContext(r.Context())
		policyID := uint64(parseInt64(pathvar.Vars(r)["id"], 0))
		var body struct {
			Reason string `json:"reason"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		resp, err := svcCtx.PayoutRpc.ReleaseBurstHold(r.Context(), &payoutpb.ReleaseBurstHoldReq{
			PolicyId:   policyID,
			OperatorId: ac.AccountID,
			Reason:     body.Reason,
		})
		if err != nil {
			writeTradeRPCError(w, r, "failed to release payout burst hold", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// listPayoutBatchesHandler 分页查询批量代付批次列表（GET /v1/payout/batches）。
func listPayoutBatchesHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		resp, err := svcCtx.PayoutRpc.ListPayoutBatches(r.Context(), &payoutpb.ListPayoutBatchesReq{
			Page:       parseInt64(q.Get("page"), 1),
			PageSize:   parseInt64(q.Get("page_size"), 20),
			MerchantId: uint64(parseInt64(q.Get("merchant_id"), 0)),
			BatchNo:    strings.TrimSpace(q.Get("batch_no")),
			Currency:   strings.TrimSpace(q.Get("currency")),
			Status:     int32(parseInt64(q.Get("status"), 0)),
			StartTime:  strings.TrimSpace(q.Get("start_time")),
			EndTime:    strings.TrimSpace(q.Get("end_time")),
		})
		if err != nil {
			writeTradeRPCError(w, r, "failed to list payout batches", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// createPayoutBatchHandler 创建批量代付批次并逐笔建单（POST /v1/payout/batches）。
func createPayoutBatchHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ac, _ := adminauth.FromContext(r.Context())
		var req payoutpb.CreatePayoutBatchReq
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid create payout batch body"))
			return
		}
		req.TraceId = trace.FromContext(r.Context())
		req.OperatorId = ac.AccountID
		resp, err := svcCtx.PayoutRpc.CreatePayoutBatch(r.Context(), &req)
		if err != nil {
			writeTradeRPCError(w, r, "failed to create payout batch", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// getPayoutBatchHandler 查询单个批量代付批次详情与子订单明细（GET /v1/payout/batches/:batch_no）。
func getPayoutBatchHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		batchNo := strings.TrimSpace(pathvar.Vars(r)["batch_no"])
		resp, err := svcCtx.PayoutRpc.GetPayoutBatch(r.Context(), &payoutpb.GetPayoutBatchReq{
			BatchNo:  batchNo,
			Page:     parseInt64(q.Get("page"), 1),
			PageSize: parseInt64(q.Get("page_size"), 50),
		})
		if err != nil {
			writeTradeRPCError(w, r, "failed to get payout batch", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// operatePayoutBatchHandler 对批量代付批次执行审批放行、驳回或刷新统计（POST /v1/payout/batches/:batch_no/operate）。
func operatePayoutBatchHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ac, _ := adminauth.FromContext(r.Context())
		batchNo := strings.TrimSpace(pathvar.Vars(r)["batch_no"])
		var body struct {
			Action string `json:"action"`
			Reason string `json:"reason"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid operate payout batch body"))
			return
		}
		resp, err := svcCtx.PayoutRpc.OperatePayoutBatch(r.Context(), &payoutpb.OperatePayoutBatchReq{
			TraceId:    trace.FromContext(r.Context()),
			BatchNo:    batchNo,
			Action:     body.Action,
			Reason:     body.Reason,
			OperatorId: ac.AccountID,
		})
		if err != nil {
			writeTradeRPCError(w, r, "failed to operate payout batch", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}
