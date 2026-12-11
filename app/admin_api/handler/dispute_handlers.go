package handler

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/zeromicro/go-zero/rest/pathvar"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/admin_api/perm"
	"trade_go/app/admin_api/svc"
	payinpb "trade_go/app/payin/rpc/pb"
	"trade_go/pkg/adminauth"
	"trade_go/pkg/errx"
	"trade_go/pkg/trace"
)

const maxBatchImportRows = 500

// disputeRoutes 声明预拒付、正式拒付、售后时间轴以及退款/预拒付/正式拒付批量导入路由。
func disputeRoutes(svcCtx *svc.ServiceContext) []RouteSpec {
	return []RouteSpec{
		// 退款批量导入
		{Method: http.MethodPost, Path: "/v1/payin/refunds/batch-import", Auth: AuthPerm, Perms: []string{perm.DisputeRefundOperate}, Handler: batchImportPayinRefundsHandler(svcCtx)},

		// 预拒付（RDR / Ethoca）查询、登记、处置与批量导入
		{Method: http.MethodGet, Path: "/v1/payin/pre-disputes", Auth: AuthPerm, Perms: []string{perm.DisputeView}, Handler: listPayinPreDisputesHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/payin/pre-disputes", Auth: AuthPerm, Perms: []string{perm.DisputeCaseOperate}, Handler: createPayinPreDisputeHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/payin/pre-disputes/:pre_dispute_no/handle", Auth: AuthPerm, Perms: []string{perm.DisputeCaseOperate}, Handler: handlePayinPreDisputeHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/payin/pre-disputes/batch-import", Auth: AuthPerm, Perms: []string{perm.DisputeCaseOperate}, Handler: batchImportPayinPreDisputesHandler(svcCtx)},

		// 正式拒付（Chargeback）查询、登记、处置与批量导入
		{Method: http.MethodGet, Path: "/v1/payin/disputes", Auth: AuthPerm, Perms: []string{perm.DisputeView}, Handler: listPayinDisputesHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/payin/disputes", Auth: AuthPerm, Perms: []string{perm.DisputeCaseOperate}, Handler: createPayinDisputeHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/payin/disputes/:dispute_no/handle", Auth: AuthPerm, Perms: []string{perm.DisputeCaseOperate}, Handler: handlePayinDisputeHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/payin/disputes/batch-import", Auth: AuthPerm, Perms: []string{perm.DisputeCaseOperate}, Handler: batchImportPayinDisputesHandler(svcCtx)},

		// 售后与拒付统一操作时间轴
		{Method: http.MethodGet, Path: "/v1/payin/case-timelines", Auth: AuthPerm, Perms: []string{perm.DisputeView}, Handler: listPayinCaseTimelinesHandler(svcCtx)},
	}
}

// writeTradeRPCError 将交易域 gRPC 错误码精确映射为前端可感知的 HTTP 业务错误（400/404/409/503）。
func writeTradeRPCError(w http.ResponseWriter, r *http.Request, fallback string, err error) {
	if st, ok := status.FromError(err); ok {
		msg := strings.TrimSpace(st.Message())
		if msg == "" {
			msg = fallback
		}
		switch st.Code() {
		case codes.InvalidArgument:
			errx.WriteError(w, r, errx.BadRequest(msg))
			return
		case codes.NotFound:
			errx.WriteError(w, r, errx.NotFound(msg))
			return
		case codes.FailedPrecondition, codes.AlreadyExists:
			errx.WriteError(w, r, errx.Conflict(msg))
			return
		case codes.PermissionDenied:
			errx.WriteError(w, r, errx.Forbidden(msg))
			return
		case codes.Unavailable, codes.DeadlineExceeded:
			errx.WriteError(w, r, errx.New(http.StatusServiceUnavailable, "UPSTREAM_UNAVAILABLE", msg))
			return
		}
	}
	errx.WriteError(w, r, errx.Internal(fallback, err))
}

// batchImportRowResult 表示批量导入中单行记录的执行结果。
type batchImportRowResult struct {
	RowNo        int    `json:"row_no"`
	OrderNo      string `json:"order_no"`
	CaseNo       string `json:"case_no,omitempty"`
	Deduplicated bool   `json:"deduplicated,omitempty"`
	OK           bool   `json:"ok"`
	Error        string `json:"error,omitempty"`
}

// listPayinPreDisputesHandler 分页查询预拒付案件列表（GET /v1/payin/pre-disputes）。
func listPayinPreDisputesHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		resp, err := svcCtx.PayinRpc.ListPayinPreDisputes(r.Context(), &payinpb.ListPayinPreDisputesReq{
			Page:         parseInt64(q.Get("page"), 1),
			PageSize:     parseInt64(q.Get("page_size"), 20),
			MerchantId:   uint64(parseInt64(q.Get("merchant_id"), 0)),
			OrderNo:      q.Get("order_no"),
			PreDisputeNo: q.Get("pre_dispute_no"),
			ChannelCode:  q.Get("channel_code"),
			Status:       int32(parseInt64(q.Get("status"), 0)),
			DeductStatus: int32(parseInt64(q.Get("deduct_status"), 0)),
		})
		if err != nil {
			writeTradeRPCError(w, r, "failed to list payin pre-disputes", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// createPayinPreDisputeHandler 手工登记单笔预拒付案件（POST /v1/payin/pre-disputes）。
func createPayinPreDisputeHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ac, _ := adminauth.FromContext(r.Context())
		var req payinpb.CreatePayinPreDisputeReq
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid pre-dispute request body"))
			return
		}
		req.TraceId = trace.FromContext(r.Context())
		req.OperatorId = ac.AccountID
		resp, err := svcCtx.PayinRpc.CreatePayinPreDispute(r.Context(), &req)
		if err != nil {
			writeTradeRPCError(w, r, "failed to create payin pre-dispute", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// handlePayinPreDisputeHandler 处置预拒付案件（自动退款/匹配原单/解决/转正式拒付/重试扣费/关闭）。
func handlePayinPreDisputeHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ac, _ := adminauth.FromContext(r.Context())
		no := strings.TrimSpace(pathvar.Vars(r)["pre_dispute_no"])
		var body struct {
			Action  string `json:"action"`
			OrderNo string `json:"order_no"`
			Remark  string `json:"remark"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid handle pre-dispute body"))
			return
		}
		resp, err := svcCtx.PayinRpc.HandlePayinPreDispute(r.Context(), &payinpb.HandlePayinPreDisputeReq{
			TraceId:      trace.FromContext(r.Context()),
			PreDisputeNo: no,
			Action:       body.Action,
			OrderNo:      body.OrderNo,
			Remark:       body.Remark,
			OperatorId:   ac.AccountID,
		})
		if err != nil {
			writeTradeRPCError(w, r, "failed to handle payin pre-dispute", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// listPayinDisputesHandler 分页查询正式拒付案件列表（GET /v1/payin/disputes）。
func listPayinDisputesHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		isAfterRefund := int32(-1)
		if raw := strings.TrimSpace(q.Get("is_after_refund")); raw != "" {
			isAfterRefund = int32(parseInt64(raw, -1))
		}
		resp, err := svcCtx.PayinRpc.ListPayinDisputes(r.Context(), &payinpb.ListPayinDisputesReq{
			Page:          parseInt64(q.Get("page"), 1),
			PageSize:      parseInt64(q.Get("page_size"), 20),
			MerchantId:    uint64(parseInt64(q.Get("merchant_id"), 0)),
			OrderNo:       q.Get("order_no"),
			DisputeNo:     q.Get("dispute_no"),
			ChannelCode:   q.Get("channel_code"),
			Status:        int32(parseInt64(q.Get("status"), 0)),
			DeductStatus:  int32(parseInt64(q.Get("deduct_status"), 0)),
			IsAfterRefund: isAfterRefund,
		})
		if err != nil {
			writeTradeRPCError(w, r, "failed to list payin disputes", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// createPayinDisputeHandler 手工登记单笔正式拒付案件（POST /v1/payin/disputes）。
func createPayinDisputeHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ac, _ := adminauth.FromContext(r.Context())
		var req payinpb.CreatePayinDisputeReq
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid dispute request body"))
			return
		}
		req.TraceId = trace.FromContext(r.Context())
		req.OperatorId = ac.AccountID
		resp, err := svcCtx.PayinRpc.CreatePayinDispute(r.Context(), &req)
		if err != nil {
			writeTradeRPCError(w, r, "failed to create payin dispute", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// handlePayinDisputeHandler 处置正式拒付案件（举证/人工匹配/胜诉/败诉/接受/撤销/重试扣款）。
func handlePayinDisputeHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ac, _ := adminauth.FromContext(r.Context())
		no := strings.TrimSpace(pathvar.Vars(r)["dispute_no"])
		var body struct {
			Action        string `json:"action"`
			OrderNo       string `json:"order_no"`
			EvidenceFiles string `json:"evidence_files"`
			Remark        string `json:"remark"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid handle dispute body"))
			return
		}
		resp, err := svcCtx.PayinRpc.HandlePayinDispute(r.Context(), &payinpb.HandlePayinDisputeReq{
			TraceId:       trace.FromContext(r.Context()),
			DisputeNo:     no,
			Action:        body.Action,
			OrderNo:       body.OrderNo,
			EvidenceFiles: body.EvidenceFiles,
			Remark:        body.Remark,
			OperatorId:    ac.AccountID,
		})
		if err != nil {
			writeTradeRPCError(w, r, "failed to handle payin dispute", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// listPayinCaseTimelinesHandler 查询退款/预拒付/正式拒付统一时间轴（GET /v1/payin/case-timelines）。
func listPayinCaseTimelinesHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		resp, err := svcCtx.PayinRpc.ListPayinCaseTimelines(r.Context(), &payinpb.ListPayinCaseTimelinesReq{
			CaseType: int32(parseInt64(q.Get("case_type"), 0)),
			CaseNo:   q.Get("case_no"),
			OrderNo:  q.Get("order_no"),
			Page:     parseInt64(q.Get("page"), 1),
			PageSize: parseInt64(q.Get("page_size"), 50),
		})
		if err != nil {
			writeTradeRPCError(w, r, "failed to list case timelines", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// batchImportPayinRefundsHandler 批量导入代收退款单（逐行调用幂等 CreateRefund，返回逐行成功/失败明细）。
func batchImportPayinRefundsHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ac, _ := adminauth.FromContext(r.Context())
		var body struct {
			BatchKey string `json:"batch_key"`
			Items    []struct {
				IdempotentKey    string `json:"idempotent_key"`
				OrderNo          string `json:"order_no"`
				RefundAmount     string `json:"refund_amount"`
				ReasonType       int32  `json:"reason_type"`
				ReasonDetail     string `json:"reason_detail"`
				MerchantRefundNo string `json:"merchant_refund_no"`
			} `json:"items"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid batch refund import payload"))
			return
		}
		if len(body.Items) == 0 || len(body.Items) > maxBatchImportRows {
			errx.WriteError(w, r, errx.BadRequest(fmt.Sprintf("items count must be between 1 and %d", maxBatchImportRows)))
			return
		}
		batchKey := strings.TrimSpace(body.BatchKey)
		if batchKey == "" {
			batchKey = fmt.Sprintf("BATCH-RF-%d", time.Now().UTC().UnixNano())
		}

		results := make([]batchImportRowResult, 0, len(body.Items))
		succeeded := 0
		failed := 0
		for i, row := range body.Items {
			idemKey := strings.TrimSpace(row.IdempotentKey)
			if idemKey == "" {
				idemKey = fmt.Sprintf("%s:%d:%s", batchKey, i+1, strings.TrimSpace(row.OrderNo))
			}
			resp, err := svcCtx.PayinRpc.CreateRefund(r.Context(), &payinpb.CreateRefundReq{
				TraceId:          trace.FromContext(r.Context()),
				IdempotentKey:    idemKey,
				OrderNo:          strings.TrimSpace(row.OrderNo),
				RefundAmount:     strings.TrimSpace(row.RefundAmount),
				ReasonType:       row.ReasonType,
				ReasonDetail:     strings.TrimSpace(row.ReasonDetail),
				MerchantRefundNo: strings.TrimSpace(row.MerchantRefundNo),
				OperatorId:       ac.AccountID,
				OperatorType:     2,
			})
			if err != nil {
				failed++
				results = append(results, batchImportRowResult{
					RowNo:   i + 1,
					OrderNo: strings.TrimSpace(row.OrderNo),
					OK:      false,
					Error:   rpcErrorMessage(err),
				})
				continue
			}
			succeeded++
			results = append(results, batchImportRowResult{
				RowNo:   i + 1,
				OrderNo: strings.TrimSpace(row.OrderNo),
				CaseNo:  resp.RefundNo,
				OK:      true,
			})
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"total":     len(body.Items),
			"succeeded": succeeded,
			"failed":    failed,
			"results":   results,
		})
	}
}

// batchImportPayinPreDisputesHandler 批量导入预拒付订单（逐行幂等建案并返回逐行明细）。
func batchImportPayinPreDisputesHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ac, _ := adminauth.FromContext(r.Context())
		var body struct {
			Items []*payinpb.CreatePayinPreDisputeReq `json:"items"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid batch pre-dispute import payload"))
			return
		}
		if len(body.Items) == 0 || len(body.Items) > maxBatchImportRows {
			errx.WriteError(w, r, errx.BadRequest(fmt.Sprintf("items count must be between 1 and %d", maxBatchImportRows)))
			return
		}

		results := make([]batchImportRowResult, 0, len(body.Items))
		succeeded := 0
		failed := 0
		for i, row := range body.Items {
			if row == nil {
				failed++
				results = append(results, batchImportRowResult{RowNo: i + 1, OK: false, Error: "empty row"})
				continue
			}
			row.TraceId = trace.FromContext(r.Context())
			row.OperatorId = ac.AccountID
			resp, err := svcCtx.PayinRpc.CreatePayinPreDispute(r.Context(), row)
			if err != nil {
				failed++
				results = append(results, batchImportRowResult{
					RowNo:   i + 1,
					OrderNo: strings.TrimSpace(row.OrderNo),
					OK:      false,
					Error:   rpcErrorMessage(err),
				})
				continue
			}
			succeeded++
			caseNo := ""
			orderNo := strings.TrimSpace(row.OrderNo)
			if resp.Item != nil {
				caseNo = resp.Item.PreDisputeNo
				if resp.Item.OrderNo != "" {
					orderNo = resp.Item.OrderNo
				}
			}
			results = append(results, batchImportRowResult{
				RowNo:        i + 1,
				OrderNo:      orderNo,
				CaseNo:       caseNo,
				Deduplicated: resp.Deduplicated,
				OK:           true,
			})
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"total":     len(body.Items),
			"succeeded": succeeded,
			"failed":    failed,
			"results":   results,
		})
	}
}

// batchImportPayinDisputesHandler 批量导入正式拒付订单（逐行幂等建案并自动识别退款转争议）。
func batchImportPayinDisputesHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ac, _ := adminauth.FromContext(r.Context())
		var body struct {
			Items []*payinpb.CreatePayinDisputeReq `json:"items"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid batch dispute import payload"))
			return
		}
		if len(body.Items) == 0 || len(body.Items) > maxBatchImportRows {
			errx.WriteError(w, r, errx.BadRequest(fmt.Sprintf("items count must be between 1 and %d", maxBatchImportRows)))
			return
		}

		results := make([]batchImportRowResult, 0, len(body.Items))
		succeeded := 0
		failed := 0
		for i, row := range body.Items {
			if row == nil {
				failed++
				results = append(results, batchImportRowResult{RowNo: i + 1, OK: false, Error: "empty row"})
				continue
			}
			row.TraceId = trace.FromContext(r.Context())
			row.OperatorId = ac.AccountID
			resp, err := svcCtx.PayinRpc.CreatePayinDispute(r.Context(), row)
			if err != nil {
				failed++
				results = append(results, batchImportRowResult{
					RowNo:   i + 1,
					OrderNo: strings.TrimSpace(row.OrderNo),
					OK:      false,
					Error:   rpcErrorMessage(err),
				})
				continue
			}
			succeeded++
			caseNo := ""
			orderNo := strings.TrimSpace(row.OrderNo)
			if resp.Item != nil {
				caseNo = resp.Item.DisputeNo
				if resp.Item.OrderNo != "" {
					orderNo = resp.Item.OrderNo
				}
			}
			results = append(results, batchImportRowResult{
				RowNo:        i + 1,
				OrderNo:      orderNo,
				CaseNo:       caseNo,
				Deduplicated: resp.Deduplicated,
				OK:           true,
			})
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"total":     len(body.Items),
			"succeeded": succeeded,
			"failed":    failed,
			"results":   results,
		})
	}
}

func rpcErrorMessage(err error) string {
	if st, ok := status.FromError(err); ok && strings.TrimSpace(st.Message()) != "" {
		return st.Message()
	}
	return err.Error()
}
