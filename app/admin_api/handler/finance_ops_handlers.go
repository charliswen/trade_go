package handler

import (
	"encoding/json"
	"net/http"

	"trade_go/app/admin_api/perm"
	"trade_go/app/admin_api/svc"
	ledgerpb "trade_go/app/ledger/rpc/pb"
	"trade_go/pkg/adminauth"
	"trade_go/pkg/errx"
)

// listFinanceDepositsHandler 分页查询商户内充单列表（GET /v1/finance/deposits）。
func listFinanceDepositsHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		resp, err := svcCtx.LedgerRpc.ListDepositOrders(r.Context(), &ledgerpb.ListDepositOrdersReq{
			Page:           parseInt64(q.Get("page"), 1),
			PageSize:       parseInt64(q.Get("page_size"), 20),
			MerchantId:     parseUint64(q.Get("merchant_id")),
			TargetCurrency: q.Get("target_currency"),
			Status:         int32(parseInt64(q.Get("status"), 0)),
			DepositNo:      q.Get("deposit_no"),
		})
		if err != nil {
			writeLedgerRPCError(w, r, "failed to list deposit orders", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// createFinanceDepositHandler 发起商户内充单（POST /v1/finance/deposits），申请人 ID 强制取自管理员网关身份。
func createFinanceDepositHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ac, _ := adminauth.FromContext(r.Context())
		var body struct {
			MerchantID      uint64 `json:"merchant_id"`
			MerchantNo      string `json:"merchant_no"`
			OriginCurrency  string `json:"origin_currency"`
			OriginAmount    string `json:"origin_amount"`
			TargetCurrency  string `json:"target_currency"`
			FxRate          string `json:"fx_rate"`
			MerchantVoucher string `json:"merchant_voucher"`
			SourceChannel   int32  `json:"source_channel"`
			ExtRequestID    string `json:"ext_request_id"`
			Remark          string `json:"remark"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid create deposit body"))
			return
		}
		resp, err := svcCtx.LedgerRpc.CreateDepositOrder(r.Context(), &ledgerpb.CreateDepositOrderReq{
			MerchantId:      body.MerchantID,
			MerchantNo:      body.MerchantNo,
			OriginCurrency:  body.OriginCurrency,
			OriginAmount:    body.OriginAmount,
			TargetCurrency:  body.TargetCurrency,
			FxRate:          body.FxRate,
			MerchantVoucher: body.MerchantVoucher,
			SourceChannel:   body.SourceChannel,
			ExtRequestId:    body.ExtRequestID,
			ApplicantId:     operatorAccountID(ac),
			Remark:          body.Remark,
		})
		if err != nil {
			writeLedgerRPCError(w, r, "failed to create deposit order", err)
			return
		}
		writeJSON(w, http.StatusCreated, resp)
	}
}

// reviewFinanceDepositHandler 审核商户内充单（POST /v1/finance/deposits/:deposit_no/review）。
func reviewFinanceDepositHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ac, _ := adminauth.FromContext(r.Context())
		depositNo, ok := parsePathString(r, "deposit_no")
		if !ok {
			errx.WriteError(w, r, errx.BadRequest("invalid deposit_no"))
			return
		}
		var body struct {
			Action          int32  `json:"action"`
			PlatformVoucher string `json:"platform_voucher"`
			RejectReason    string `json:"reject_reason"`
			Remark          string `json:"remark"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid review deposit body"))
			return
		}
		resp, err := svcCtx.LedgerRpc.ReviewDepositOrder(r.Context(), &ledgerpb.ReviewDepositOrderReq{
			DepositNo:       depositNo,
			Action:          body.Action,
			PlatformVoucher: body.PlatformVoucher,
			RejectReason:    body.RejectReason,
			ReviewerId:      operatorAccountID(ac),
			Remark:          body.Remark,
		})
		if err != nil {
			writeLedgerRPCError(w, r, "failed to review deposit order", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// listFinanceWithdrawsHandler 分页查询商户提现单列表（GET /v1/finance/withdraws）。
func listFinanceWithdrawsHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		resp, err := svcCtx.LedgerRpc.ListWithdrawOrders(r.Context(), &ledgerpb.ListWithdrawOrdersReq{
			Page:       parseInt64(q.Get("page"), 1),
			PageSize:   parseInt64(q.Get("page_size"), 20),
			MerchantId: parseUint64(q.Get("merchant_id")),
			Currency:   q.Get("currency"),
			Status:     int32(parseInt64(q.Get("status"), 0)),
			WithdrawNo: q.Get("withdraw_no"),
		})
		if err != nil {
			writeLedgerRPCError(w, r, "failed to list withdraw orders", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// createFinanceWithdrawHandler 创建商户提现单并冻结可用余额（POST /v1/finance/withdraws）。
func createFinanceWithdrawHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ac, _ := adminauth.FromContext(r.Context())
		var body struct {
			MerchantID     uint64 `json:"merchant_id"`
			MerchantNo     string `json:"merchant_no"`
			Currency       string `json:"currency"`
			ApplyAmount    string `json:"apply_amount"`
			PayoutCurrency string `json:"payout_currency"`
			BaseFxRate     string `json:"base_fx_rate"`
			FxMarkupRate   string `json:"fx_markup_rate"`
			FxRate         string `json:"fx_rate"`
			FeeAmount      string `json:"fee_amount"`
			WalletAddress  string `json:"wallet_address"`
			WalletNetwork  string `json:"wallet_network"`
			IsFirstTest    bool   `json:"is_first_test"`
			SourceChannel  int32  `json:"source_channel"`
			ExtRequestID   string `json:"ext_request_id"`
			Remark         string `json:"remark"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid create withdraw body"))
			return
		}
		resp, err := svcCtx.LedgerRpc.CreateWithdrawOrder(r.Context(), &ledgerpb.CreateWithdrawOrderReq{
			MerchantId:     body.MerchantID,
			MerchantNo:     body.MerchantNo,
			Currency:       body.Currency,
			ApplyAmount:    body.ApplyAmount,
			PayoutCurrency: body.PayoutCurrency,
			BaseFxRate:     body.BaseFxRate,
			FxMarkupRate:   body.FxMarkupRate,
			FxRate:         body.FxRate,
			FeeAmount:      body.FeeAmount,
			WalletAddress:  body.WalletAddress,
			WalletNetwork:  body.WalletNetwork,
			IsFirstTest:    body.IsFirstTest,
			SourceChannel:  body.SourceChannel,
			ExtRequestId:   body.ExtRequestID,
			ApplicantId:    operatorAccountID(ac),
			Remark:         body.Remark,
		})
		if err != nil {
			writeLedgerRPCError(w, r, "failed to create withdraw order", err)
			return
		}
		writeJSON(w, http.StatusCreated, resp)
	}
}

// reviewFinanceWithdrawHandler 审核提现单（POST /v1/finance/withdraws/:withdraw_no/review）。
func reviewFinanceWithdrawHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ac, _ := adminauth.FromContext(r.Context())
		withdrawNo, ok := parsePathString(r, "withdraw_no")
		if !ok {
			errx.WriteError(w, r, errx.BadRequest("invalid withdraw_no"))
			return
		}
		var body struct {
			Approved     bool   `json:"approved"`
			FxRate       string `json:"fx_rate"`
			FeeAmount    string `json:"fee_amount"`
			RejectReason string `json:"reject_reason"`
			Remark       string `json:"remark"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid review withdraw body"))
			return
		}
		resp, err := svcCtx.LedgerRpc.ReviewWithdrawOrder(r.Context(), &ledgerpb.ReviewWithdrawOrderReq{
			WithdrawNo:   withdrawNo,
			Approved:     body.Approved,
			FxRate:       body.FxRate,
			FeeAmount:    body.FeeAmount,
			RejectReason: body.RejectReason,
			ReviewerId:   operatorAccountID(ac),
			Remark:       body.Remark,
		})
		if err != nil {
			writeLedgerRPCError(w, r, "failed to review withdraw order", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// completeFinanceWithdrawHandler 上传打款凭证与交易哈希完成提现核销（POST /v1/finance/withdraws/:withdraw_no/complete）。
func completeFinanceWithdrawHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ac, _ := adminauth.FromContext(r.Context())
		withdrawNo, ok := parsePathString(r, "withdraw_no")
		if !ok {
			errx.WriteError(w, r, errx.BadRequest("invalid withdraw_no"))
			return
		}
		var body struct {
			TransferVoucher string `json:"transfer_voucher"`
			TxHash          string `json:"tx_hash"`
			Remark          string `json:"remark"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid complete withdraw body"))
			return
		}
		resp, err := svcCtx.LedgerRpc.CompleteWithdrawOrder(r.Context(), &ledgerpb.CompleteWithdrawOrderReq{
			WithdrawNo:      withdrawNo,
			TransferVoucher: body.TransferVoucher,
			TxHash:          body.TxHash,
			PayerId:         operatorAccountID(ac),
			Remark:          body.Remark,
		})
		if err != nil {
			writeLedgerRPCError(w, r, "failed to complete withdraw order", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// listFinanceAdjustsHandler 分页查询人工调账单列表（GET /v1/finance/adjusts）。
func listFinanceAdjustsHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		resp, err := svcCtx.LedgerRpc.ListAdjustOrders(r.Context(), &ledgerpb.ListAdjustOrdersReq{
			Page:      parseInt64(q.Get("page"), 1),
			PageSize:  parseInt64(q.Get("page_size"), 20),
			AccountId: parseUint64(q.Get("account_id")),
			OwnerType: int32(parseInt64(q.Get("owner_type"), 0)),
			OwnerId:   parseUint64(q.Get("owner_id")),
			Currency:  q.Get("currency"),
			Status:    int32(parseInt64(q.Get("status"), 0)),
			AdjustNo:  q.Get("adjust_no"),
		})
		if err != nil {
			writeLedgerRPCError(w, r, "failed to list adjust orders", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// createFinanceAdjustHandler 发起人工调账申请单（POST /v1/finance/adjusts），申请人 ID 强制绑定当前管理员。
func createFinanceAdjustHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ac, _ := adminauth.FromContext(r.Context())
		var body struct {
			AccountID     uint64 `json:"account_id"`
			PoolType      int32  `json:"pool_type"`
			Direction     int32  `json:"direction"`
			AdjustType    int32  `json:"adjust_type"`
			Amount        string `json:"amount"`
			Reason        string `json:"reason"`
			Attachments   string `json:"attachments"`
			SourceChannel int32  `json:"source_channel"`
			ExtRequestID  string `json:"ext_request_id"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid create adjust body"))
			return
		}
		resp, err := svcCtx.LedgerRpc.CreateAdjustOrder(r.Context(), &ledgerpb.CreateAdjustOrderReq{
			AccountId:     body.AccountID,
			PoolType:      body.PoolType,
			Direction:     body.Direction,
			AdjustType:    body.AdjustType,
			Amount:        body.Amount,
			Reason:        body.Reason,
			Attachments:   body.Attachments,
			SourceChannel: body.SourceChannel,
			ExtRequestId:  body.ExtRequestID,
			ApplicantId:   operatorAccountID(ac),
		})
		if err != nil {
			writeLedgerRPCError(w, r, "failed to create adjust order", err)
			return
		}
		writeJSON(w, http.StatusCreated, resp)
	}
}

// reviewFinanceAdjustHandler 复核或撤回人工调账单（POST /v1/finance/adjusts/:adjust_no/review）。
// 除发起人撤回（action=3）外，通过或驳回必须持有 acquiring.finance.adjust_approve（或超管）权限。
func reviewFinanceAdjustHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ac, _ := adminauth.FromContext(r.Context())
		adjustNo, ok := parsePathString(r, "adjust_no")
		if !ok {
			errx.WriteError(w, r, errx.BadRequest("invalid adjust_no"))
			return
		}
		var body struct {
			Action       int32  `json:"action"`
			RejectReason string `json:"reject_reason"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid review adjust body"))
			return
		}
		// 路由层放行 adjust_create 仅用于原发起人撤回（action=3）；审批/驳回等其余动作必须强校验 adjust_approve
		if body.Action != 3 && (ac == nil || (!ac.IsSuper && !ac.HasPermission(perm.FinanceAdjustApprove))) {
			errx.WriteError(w, r, errx.Forbidden("acquiring.finance.adjust_approve permission required to approve or reject adjust order"))
			return
		}
		resp, err := svcCtx.LedgerRpc.ReviewAdjustOrder(r.Context(), &ledgerpb.ReviewAdjustOrderReq{
			AdjustNo:     adjustNo,
			Action:       body.Action,
			RejectReason: body.RejectReason,
			ReviewerId:   operatorAccountID(ac),
		})
		if err != nil {
			writeLedgerRPCError(w, r, "failed to review adjust order", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// operateFinanceFixedReserveHandler 执行定额保证金划转锁定或释放（POST /v1/finance/reserves/operate）。
func operateFinanceFixedReserveHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ac, _ := adminauth.FromContext(r.Context())
		var body struct {
			IdempotencyKey string `json:"idempotency_key"`
			AccountID      uint64 `json:"account_id"`
			Action         int32  `json:"action"`
			Amount         string `json:"amount"`
			Remark         string `json:"remark"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid fixed reserve body"))
			return
		}
		resp, err := svcCtx.LedgerRpc.OperateFixedReserve(r.Context(), &ledgerpb.OperateFixedReserveReq{
			IdempotencyKey: body.IdempotencyKey,
			AccountId:      body.AccountID,
			Action:         body.Action,
			Amount:         body.Amount,
			OperatorId:     operatorAccountID(ac),
			Remark:         body.Remark,
		})
		if err != nil {
			writeLedgerRPCError(w, r, "failed to operate fixed reserve", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// grantFinanceAdvanceHandler 发放商户预支/授信额度（POST /v1/finance/advances/grant）。
func grantFinanceAdvanceHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ac, _ := adminauth.FromContext(r.Context())
		var body struct {
			IdempotencyKey string `json:"idempotency_key"`
			AccountID      uint64 `json:"account_id"`
			Amount         string `json:"amount"`
			DueAt          string `json:"due_at"`
			Remark         string `json:"remark"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid grant advance body"))
			return
		}
		resp, err := svcCtx.LedgerRpc.GrantAdvance(r.Context(), &ledgerpb.GrantAdvanceReq{
			IdempotencyKey: body.IdempotencyKey,
			AccountId:      body.AccountID,
			Amount:         body.Amount,
			DueAt:          body.DueAt,
			OperatorId:     operatorAccountID(ac),
			Remark:         body.Remark,
		})
		if err != nil {
			writeLedgerRPCError(w, r, "failed to grant advance", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// operateFinanceManualFreezeHandler 执行风控人工冻结或解冻（POST /v1/finance/freezes/operate）。
func operateFinanceManualFreezeHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ac, _ := adminauth.FromContext(r.Context())
		var body struct {
			IdempotencyKey string `json:"idempotency_key"`
			AccountID      uint64 `json:"account_id"`
			Action         int32  `json:"action"`
			Amount         string `json:"amount"`
			FreezeNo       string `json:"freeze_no"`
			Reason         string `json:"reason"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid manual freeze body"))
			return
		}
		resp, err := svcCtx.LedgerRpc.OperateManualFreeze(r.Context(), &ledgerpb.OperateManualFreezeReq{
			IdempotencyKey: body.IdempotencyKey,
			AccountId:      body.AccountID,
			Action:         body.Action,
			Amount:         body.Amount,
			FreezeNo:       body.FreezeNo,
			OperatorId:     operatorAccountID(ac),
			Reason:         body.Reason,
		})
		if err != nil {
			writeLedgerRPCError(w, r, "failed to operate manual freeze", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// transferFinanceMerchantBalanceHandler 执行同币种商户间可用余额互转（POST /v1/finance/transfers）。
func transferFinanceMerchantBalanceHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ac, _ := adminauth.FromContext(r.Context())
		var body struct {
			IdempotencyKey string `json:"idempotency_key"`
			FromMerchantID uint64 `json:"from_merchant_id"`
			ToMerchantID   uint64 `json:"to_merchant_id"`
			Currency       string `json:"currency"`
			Amount         string `json:"amount"`
			Remark         string `json:"remark"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid merchant transfer body"))
			return
		}
		resp, err := svcCtx.LedgerRpc.TransferMerchantBalance(r.Context(), &ledgerpb.TransferMerchantBalanceReq{
			IdempotencyKey: body.IdempotencyKey,
			FromMerchantId: body.FromMerchantID,
			ToMerchantId:   body.ToMerchantID,
			Currency:       body.Currency,
			Amount:         body.Amount,
			OperatorId:     operatorAccountID(ac),
			Remark:         body.Remark,
		})
		if err != nil {
			writeLedgerRPCError(w, r, "failed to transfer merchant balance", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}
