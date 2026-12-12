package adminapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"

	"github.com/zeromicro/go-zero/rest/router"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/admin_api/handler"
	"trade_go/app/admin_api/perm"
	"trade_go/app/admin_api/svc"
	ledgerpb "trade_go/app/ledger/rpc/pb"
	"trade_go/pkg/adminauth"
	"trade_go/pkg/health"
)

// stubLedgerRPC 为 admin_api 财务域单测提供内存桩实现，用于验证请求字段透传、管理员身份注入及错误码映射。
type stubLedgerRPC struct {
	err error

	lastListAccountsReq       *ledgerpb.ListAccountsReq
	lastEnsureAccountReq      *ledgerpb.EnsureAccountReq
	lastUpdateStatusReq       *ledgerpb.UpdateAccountStatusReq
	lastGetPolicyReq          *ledgerpb.GetAccountPolicyReq
	lastUpsertPolicyReq       *ledgerpb.UpsertAccountPolicyReq
	lastListEntriesReq        *ledgerpb.ListLedgerEntriesReq
	lastListFreezesReq        *ledgerpb.ListFreezeRecordsReq
	lastListPendingItemsReq   *ledgerpb.ListPendingItemsReq
	lastListReservesReq       *ledgerpb.ListReserveRecordsReq
	lastListAdvancesReq       *ledgerpb.ListAdvanceRecordsReq
	lastListPendingDeductsReq *ledgerpb.ListPendingDeductsReq

	lastListDepositsReq     *ledgerpb.ListDepositOrdersReq
	lastCreateDepositReq    *ledgerpb.CreateDepositOrderReq
	lastReviewDepositReq    *ledgerpb.ReviewDepositOrderReq
	lastListWithdrawsReq    *ledgerpb.ListWithdrawOrdersReq
	lastCreateWithdrawReq   *ledgerpb.CreateWithdrawOrderReq
	lastReviewWithdrawReq   *ledgerpb.ReviewWithdrawOrderReq
	lastCompleteWithdrawReq *ledgerpb.CompleteWithdrawOrderReq
	lastListAdjustsReq      *ledgerpb.ListAdjustOrdersReq
	lastCreateAdjustReq     *ledgerpb.CreateAdjustOrderReq
	lastReviewAdjustReq     *ledgerpb.ReviewAdjustOrderReq
	lastFixedReserveReq     *ledgerpb.OperateFixedReserveReq
	lastGrantAdvanceReq     *ledgerpb.GrantAdvanceReq
	lastManualFreezeReq     *ledgerpb.OperateManualFreezeReq
	lastTransferReq         *ledgerpb.TransferMerchantBalanceReq

	lastListStatementsReq    *ledgerpb.ListCommissionStatementsReq
	lastListHolidaysReq      *ledgerpb.ListHolidaysReq
	lastUpsertHolidayReq     *ledgerpb.UpsertHolidayReq
	lastDeleteHolidayReq     *ledgerpb.DeleteHolidayReq
	lastSyncHolidaysReq      *ledgerpb.SyncHolidaysReq
	lastImportHolidaysReq    *ledgerpb.ImportHolidaysReq
	lastListRulesReq         *ledgerpb.ListCommissionRulesReq
	lastUpsertRuleReq        *ledgerpb.UpsertCommissionRuleReq
	lastListPlansReq         *ledgerpb.ListCommissionPlansReq
	lastUpsertPlanReq        *ledgerpb.UpsertCommissionPlanReq
	lastListCommissionsReq   *ledgerpb.ListCommissionsReq
	lastGenerateStatementReq *ledgerpb.GenerateCommissionStatementReq
	lastReviewStatementReq   *ledgerpb.ReviewCommissionStatementReq
	lastPayStatementReq      *ledgerpb.PayCommissionStatementReq
	lastListBatchesReq       *ledgerpb.ListReconcileBatchesReq
	lastCreateBatchReq       *ledgerpb.CreateReconcileBatchReq
	lastListDiffsReq         *ledgerpb.ListReconcileDiffsReq
	lastHandleDiffReq        *ledgerpb.HandleReconcileDiffReq
}

func (s *stubLedgerRPC) GetAccount(_ context.Context, _ *ledgerpb.GetAccountReq, _ ...grpc.CallOption) (*ledgerpb.GetAccountResp, error) {
	return &ledgerpb.GetAccountResp{}, nil
}

func (s *stubLedgerRPC) ListAccounts(_ context.Context, in *ledgerpb.ListAccountsReq, _ ...grpc.CallOption) (*ledgerpb.ListAccountsResp, error) {
	s.lastListAccountsReq = in
	if s.err != nil {
		return nil, s.err
	}
	return &ledgerpb.ListAccountsResp{Total: 1, Items: []*ledgerpb.AccountInfo{{Id: 11, Currency: "BRL"}}}, nil
}

func (s *stubLedgerRPC) CreditPayin(_ context.Context, _ *ledgerpb.CreditPayinReq, _ ...grpc.CallOption) (*ledgerpb.CreditPayinResp, error) {
	return &ledgerpb.CreditPayinResp{}, nil
}

func (s *stubLedgerRPC) FreezeForPayout(_ context.Context, _ *ledgerpb.FreezeForPayoutReq, _ ...grpc.CallOption) (*ledgerpb.FreezeForPayoutResp, error) {
	return &ledgerpb.FreezeForPayoutResp{}, nil
}

func (s *stubLedgerRPC) SettlePayout(_ context.Context, _ *ledgerpb.SettlePayoutReq, _ ...grpc.CallOption) (*ledgerpb.SettlePayoutResp, error) {
	return &ledgerpb.SettlePayoutResp{}, nil
}

func (s *stubLedgerRPC) DeductForDispute(_ context.Context, _ *ledgerpb.DeductForDisputeReq, _ ...grpc.CallOption) (*ledgerpb.DeductForDisputeResp, error) {
	return &ledgerpb.DeductForDisputeResp{}, nil
}

func (s *stubLedgerRPC) ReverseDisputeDeduct(_ context.Context, _ *ledgerpb.ReverseDisputeDeductReq, _ ...grpc.CallOption) (*ledgerpb.ReverseDisputeDeductResp, error) {
	return &ledgerpb.ReverseDisputeDeductResp{}, nil
}

func (s *stubLedgerRPC) RunDueSettlements(_ context.Context, _ *ledgerpb.RunDueSettlementsReq, _ ...grpc.CallOption) (*ledgerpb.RunDueSettlementsResp, error) {
	return &ledgerpb.RunDueSettlementsResp{}, nil
}

func (s *stubLedgerRPC) RunDueReserves(_ context.Context, _ *ledgerpb.RunDueReservesReq, _ ...grpc.CallOption) (*ledgerpb.RunDueReservesResp, error) {
	return &ledgerpb.RunDueReservesResp{}, nil
}

func (s *stubLedgerRPC) ListLedgerEntries(_ context.Context, in *ledgerpb.ListLedgerEntriesReq, _ ...grpc.CallOption) (*ledgerpb.ListLedgerEntriesResp, error) {
	s.lastListEntriesReq = in
	if s.err != nil {
		return nil, s.err
	}
	return &ledgerpb.ListLedgerEntriesResp{Total: 1}, nil
}

func (s *stubLedgerRPC) ListCommissionStatements(_ context.Context, in *ledgerpb.ListCommissionStatementsReq, _ ...grpc.CallOption) (*ledgerpb.ListCommissionStatementsResp, error) {
	s.lastListStatementsReq = in
	if s.err != nil {
		return nil, s.err
	}
	return &ledgerpb.ListCommissionStatementsResp{Total: 1}, nil
}

func (s *stubLedgerRPC) EnsureAccount(_ context.Context, in *ledgerpb.EnsureAccountReq, _ ...grpc.CallOption) (*ledgerpb.EnsureAccountResp, error) {
	s.lastEnsureAccountReq = in
	if s.err != nil {
		return nil, s.err
	}
	return &ledgerpb.EnsureAccountResp{
		Account: &ledgerpb.AccountInfo{Id: 201, OwnerType: in.OwnerType, OwnerId: in.OwnerId, Currency: in.Currency},
	}, nil
}

func (s *stubLedgerRPC) UpdateAccountStatus(_ context.Context, in *ledgerpb.UpdateAccountStatusReq, _ ...grpc.CallOption) (*ledgerpb.UpdateAccountStatusResp, error) {
	s.lastUpdateStatusReq = in
	if s.err != nil {
		return nil, s.err
	}
	return &ledgerpb.UpdateAccountStatusResp{
		Account: &ledgerpb.AccountInfo{Id: in.AccountId, Status: in.Status},
	}, nil
}

func (s *stubLedgerRPC) GetAccountPolicy(_ context.Context, in *ledgerpb.GetAccountPolicyReq, _ ...grpc.CallOption) (*ledgerpb.GetAccountPolicyResp, error) {
	s.lastGetPolicyReq = in
	if s.err != nil {
		return nil, s.err
	}
	return &ledgerpb.GetAccountPolicyResp{
		Exists: true,
		Policy: &ledgerpb.AccountPolicyInfo{AccountId: in.AccountId, SettleCycleType: 2, SettleDays: 1},
	}, nil
}

func (s *stubLedgerRPC) UpsertAccountPolicy(_ context.Context, in *ledgerpb.UpsertAccountPolicyReq, _ ...grpc.CallOption) (*ledgerpb.UpsertAccountPolicyResp, error) {
	s.lastUpsertPolicyReq = in
	if s.err != nil {
		return nil, s.err
	}
	return &ledgerpb.UpsertAccountPolicyResp{
		Policy: &ledgerpb.AccountPolicyInfo{AccountId: in.AccountId, SettleCycleType: in.SettleCycleType, SettleDays: in.SettleDays},
	}, nil
}

func (s *stubLedgerRPC) ListFreezeRecords(_ context.Context, in *ledgerpb.ListFreezeRecordsReq, _ ...grpc.CallOption) (*ledgerpb.ListFreezeRecordsResp, error) {
	s.lastListFreezesReq = in
	if s.err != nil {
		return nil, s.err
	}
	return &ledgerpb.ListFreezeRecordsResp{Total: 1}, nil
}

func (s *stubLedgerRPC) ListPendingItems(_ context.Context, in *ledgerpb.ListPendingItemsReq, _ ...grpc.CallOption) (*ledgerpb.ListPendingItemsResp, error) {
	s.lastListPendingItemsReq = in
	if s.err != nil {
		return nil, s.err
	}
	return &ledgerpb.ListPendingItemsResp{Total: 1}, nil
}

func (s *stubLedgerRPC) ListReserveRecords(_ context.Context, in *ledgerpb.ListReserveRecordsReq, _ ...grpc.CallOption) (*ledgerpb.ListReserveRecordsResp, error) {
	s.lastListReservesReq = in
	if s.err != nil {
		return nil, s.err
	}
	return &ledgerpb.ListReserveRecordsResp{Total: 1}, nil
}

func (s *stubLedgerRPC) ListAdvanceRecords(_ context.Context, in *ledgerpb.ListAdvanceRecordsReq, _ ...grpc.CallOption) (*ledgerpb.ListAdvanceRecordsResp, error) {
	s.lastListAdvancesReq = in
	if s.err != nil {
		return nil, s.err
	}
	return &ledgerpb.ListAdvanceRecordsResp{Total: 1}, nil
}

func (s *stubLedgerRPC) ListPendingDeducts(_ context.Context, in *ledgerpb.ListPendingDeductsReq, _ ...grpc.CallOption) (*ledgerpb.ListPendingDeductsResp, error) {
	s.lastListPendingDeductsReq = in
	if s.err != nil {
		return nil, s.err
	}
	return &ledgerpb.ListPendingDeductsResp{Total: 1}, nil
}

func (s *stubLedgerRPC) CreateDepositOrder(_ context.Context, in *ledgerpb.CreateDepositOrderReq, _ ...grpc.CallOption) (*ledgerpb.CreateDepositOrderResp, error) {
	s.lastCreateDepositReq = in
	if s.err != nil {
		return nil, s.err
	}
	return &ledgerpb.CreateDepositOrderResp{Order: &ledgerpb.DepositOrderInfo{DepositNo: "DEP001"}}, nil
}

func (s *stubLedgerRPC) ListDepositOrders(_ context.Context, in *ledgerpb.ListDepositOrdersReq, _ ...grpc.CallOption) (*ledgerpb.ListDepositOrdersResp, error) {
	s.lastListDepositsReq = in
	if s.err != nil {
		return nil, s.err
	}
	return &ledgerpb.ListDepositOrdersResp{Total: 1}, nil
}

func (s *stubLedgerRPC) ReviewDepositOrder(_ context.Context, in *ledgerpb.ReviewDepositOrderReq, _ ...grpc.CallOption) (*ledgerpb.ReviewDepositOrderResp, error) {
	s.lastReviewDepositReq = in
	if s.err != nil {
		return nil, s.err
	}
	return &ledgerpb.ReviewDepositOrderResp{Order: &ledgerpb.DepositOrderInfo{DepositNo: in.DepositNo}}, nil
}

func (s *stubLedgerRPC) CreateWithdrawOrder(_ context.Context, in *ledgerpb.CreateWithdrawOrderReq, _ ...grpc.CallOption) (*ledgerpb.CreateWithdrawOrderResp, error) {
	s.lastCreateWithdrawReq = in
	if s.err != nil {
		return nil, s.err
	}
	return &ledgerpb.CreateWithdrawOrderResp{Order: &ledgerpb.WithdrawOrderInfo{WithdrawNo: "WDR001"}}, nil
}

func (s *stubLedgerRPC) ListWithdrawOrders(_ context.Context, in *ledgerpb.ListWithdrawOrdersReq, _ ...grpc.CallOption) (*ledgerpb.ListWithdrawOrdersResp, error) {
	s.lastListWithdrawsReq = in
	if s.err != nil {
		return nil, s.err
	}
	return &ledgerpb.ListWithdrawOrdersResp{Total: 1}, nil
}

func (s *stubLedgerRPC) ReviewWithdrawOrder(_ context.Context, in *ledgerpb.ReviewWithdrawOrderReq, _ ...grpc.CallOption) (*ledgerpb.ReviewWithdrawOrderResp, error) {
	s.lastReviewWithdrawReq = in
	if s.err != nil {
		return nil, s.err
	}
	return &ledgerpb.ReviewWithdrawOrderResp{Order: &ledgerpb.WithdrawOrderInfo{WithdrawNo: in.WithdrawNo}}, nil
}

func (s *stubLedgerRPC) CompleteWithdrawOrder(_ context.Context, in *ledgerpb.CompleteWithdrawOrderReq, _ ...grpc.CallOption) (*ledgerpb.CompleteWithdrawOrderResp, error) {
	s.lastCompleteWithdrawReq = in
	if s.err != nil {
		return nil, s.err
	}
	return &ledgerpb.CompleteWithdrawOrderResp{Order: &ledgerpb.WithdrawOrderInfo{WithdrawNo: in.WithdrawNo}}, nil
}

func (s *stubLedgerRPC) CreateAdjustOrder(_ context.Context, in *ledgerpb.CreateAdjustOrderReq, _ ...grpc.CallOption) (*ledgerpb.CreateAdjustOrderResp, error) {
	s.lastCreateAdjustReq = in
	if s.err != nil {
		return nil, s.err
	}
	return &ledgerpb.CreateAdjustOrderResp{Order: &ledgerpb.AdjustOrderInfo{AdjustNo: "ADJ001"}}, nil
}

func (s *stubLedgerRPC) ListAdjustOrders(_ context.Context, in *ledgerpb.ListAdjustOrdersReq, _ ...grpc.CallOption) (*ledgerpb.ListAdjustOrdersResp, error) {
	s.lastListAdjustsReq = in
	if s.err != nil {
		return nil, s.err
	}
	return &ledgerpb.ListAdjustOrdersResp{Total: 1}, nil
}

func (s *stubLedgerRPC) ReviewAdjustOrder(_ context.Context, in *ledgerpb.ReviewAdjustOrderReq, _ ...grpc.CallOption) (*ledgerpb.ReviewAdjustOrderResp, error) {
	s.lastReviewAdjustReq = in
	if s.err != nil {
		return nil, s.err
	}
	return &ledgerpb.ReviewAdjustOrderResp{Order: &ledgerpb.AdjustOrderInfo{AdjustNo: in.AdjustNo}}, nil
}

func (s *stubLedgerRPC) OperateFixedReserve(_ context.Context, in *ledgerpb.OperateFixedReserveReq, _ ...grpc.CallOption) (*ledgerpb.OperateFixedReserveResp, error) {
	s.lastFixedReserveReq = in
	if s.err != nil {
		return nil, s.err
	}
	return &ledgerpb.OperateFixedReserveResp{JournalNo: "JRN_RES_1", ReserveNo: "RES_1"}, nil
}

func (s *stubLedgerRPC) GrantAdvance(_ context.Context, in *ledgerpb.GrantAdvanceReq, _ ...grpc.CallOption) (*ledgerpb.GrantAdvanceResp, error) {
	s.lastGrantAdvanceReq = in
	if s.err != nil {
		return nil, s.err
	}
	return &ledgerpb.GrantAdvanceResp{JournalNo: "JRN_ADV_1", AdvanceNo: "ADV_1"}, nil
}

func (s *stubLedgerRPC) OperateManualFreeze(_ context.Context, in *ledgerpb.OperateManualFreezeReq, _ ...grpc.CallOption) (*ledgerpb.OperateManualFreezeResp, error) {
	s.lastManualFreezeReq = in
	if s.err != nil {
		return nil, s.err
	}
	return &ledgerpb.OperateManualFreezeResp{JournalNo: "JRN_FRZ_1", FreezeNo: "FRZ_1"}, nil
}

func (s *stubLedgerRPC) TransferMerchantBalance(_ context.Context, in *ledgerpb.TransferMerchantBalanceReq, _ ...grpc.CallOption) (*ledgerpb.TransferMerchantBalanceResp, error) {
	s.lastTransferReq = in
	if s.err != nil {
		return nil, s.err
	}
	return &ledgerpb.TransferMerchantBalanceResp{JournalNo: "JRN_TRF_1"}, nil
}

func (s *stubLedgerRPC) ListHolidays(_ context.Context, in *ledgerpb.ListHolidaysReq, _ ...grpc.CallOption) (*ledgerpb.ListHolidaysResp, error) {
	s.lastListHolidaysReq = in
	if s.err != nil {
		return nil, s.err
	}
	return &ledgerpb.ListHolidaysResp{Total: 1}, nil
}

func (s *stubLedgerRPC) UpsertHoliday(_ context.Context, in *ledgerpb.UpsertHolidayReq, _ ...grpc.CallOption) (*ledgerpb.UpsertHolidayResp, error) {
	s.lastUpsertHolidayReq = in
	if s.err != nil {
		return nil, s.err
	}
	return &ledgerpb.UpsertHolidayResp{Holiday: &ledgerpb.HolidayInfo{Id: 1, CountryCode: in.CountryCode, CalendarDate: in.CalendarDate}}, nil
}

func (s *stubLedgerRPC) DeleteHoliday(_ context.Context, in *ledgerpb.DeleteHolidayReq, _ ...grpc.CallOption) (*ledgerpb.DeleteHolidayResp, error) {
	s.lastDeleteHolidayReq = in
	if s.err != nil {
		return nil, s.err
	}
	return &ledgerpb.DeleteHolidayResp{Deleted: true}, nil
}

func (s *stubLedgerRPC) SyncHolidays(_ context.Context, in *ledgerpb.SyncHolidaysReq, _ ...grpc.CallOption) (*ledgerpb.SyncHolidaysResp, error) {
	s.lastSyncHolidaysReq = in
	if s.err != nil {
		return nil, s.err
	}
	return &ledgerpb.SyncHolidaysResp{FetchedCount: 12, InsertedCount: 10, SkippedCount: 2}, nil
}

func (s *stubLedgerRPC) ImportHolidays(_ context.Context, in *ledgerpb.ImportHolidaysReq, _ ...grpc.CallOption) (*ledgerpb.ImportHolidaysResp, error) {
	s.lastImportHolidaysReq = in
	if s.err != nil {
		return nil, s.err
	}
	return &ledgerpb.ImportHolidaysResp{TotalCount: uint32(len(in.Items)), InsertedCount: uint32(len(in.Items))}, nil
}

func (s *stubLedgerRPC) ListCommissionRules(_ context.Context, in *ledgerpb.ListCommissionRulesReq, _ ...grpc.CallOption) (*ledgerpb.ListCommissionRulesResp, error) {
	s.lastListRulesReq = in
	if s.err != nil {
		return nil, s.err
	}
	return &ledgerpb.ListCommissionRulesResp{Total: 1}, nil
}

func (s *stubLedgerRPC) UpsertCommissionRule(_ context.Context, in *ledgerpb.UpsertCommissionRuleReq, _ ...grpc.CallOption) (*ledgerpb.UpsertCommissionRuleResp, error) {
	s.lastUpsertRuleReq = in
	if s.err != nil {
		return nil, s.err
	}
	return &ledgerpb.UpsertCommissionRuleResp{Rule: &ledgerpb.CommissionRuleInfo{Id: 10, RuleCode: in.RuleCode}}, nil
}

func (s *stubLedgerRPC) ListCommissionPlans(_ context.Context, in *ledgerpb.ListCommissionPlansReq, _ ...grpc.CallOption) (*ledgerpb.ListCommissionPlansResp, error) {
	s.lastListPlansReq = in
	if s.err != nil {
		return nil, s.err
	}
	return &ledgerpb.ListCommissionPlansResp{Total: 1}, nil
}

func (s *stubLedgerRPC) UpsertCommissionPlan(_ context.Context, in *ledgerpb.UpsertCommissionPlanReq, _ ...grpc.CallOption) (*ledgerpb.UpsertCommissionPlanResp, error) {
	s.lastUpsertPlanReq = in
	if s.err != nil {
		return nil, s.err
	}
	return &ledgerpb.UpsertCommissionPlanResp{Plan: &ledgerpb.CommissionPlanInfo{Id: 20, PlanCode: in.PlanCode}}, nil
}

func (s *stubLedgerRPC) ListCommissions(_ context.Context, in *ledgerpb.ListCommissionsReq, _ ...grpc.CallOption) (*ledgerpb.ListCommissionsResp, error) {
	s.lastListCommissionsReq = in
	if s.err != nil {
		return nil, s.err
	}
	return &ledgerpb.ListCommissionsResp{Total: 1}, nil
}

func (s *stubLedgerRPC) GenerateCommissionStatement(_ context.Context, in *ledgerpb.GenerateCommissionStatementReq, _ ...grpc.CallOption) (*ledgerpb.GenerateCommissionStatementResp, error) {
	s.lastGenerateStatementReq = in
	if s.err != nil {
		return nil, s.err
	}
	return &ledgerpb.GenerateCommissionStatementResp{Statement: &ledgerpb.CommissionStatementInfo{StatementNo: "CS001"}}, nil
}

func (s *stubLedgerRPC) ReviewCommissionStatement(_ context.Context, in *ledgerpb.ReviewCommissionStatementReq, _ ...grpc.CallOption) (*ledgerpb.ReviewCommissionStatementResp, error) {
	s.lastReviewStatementReq = in
	if s.err != nil {
		return nil, s.err
	}
	return &ledgerpb.ReviewCommissionStatementResp{Statement: &ledgerpb.CommissionStatementInfo{StatementNo: in.StatementNo}}, nil
}

func (s *stubLedgerRPC) PayCommissionStatement(_ context.Context, in *ledgerpb.PayCommissionStatementReq, _ ...grpc.CallOption) (*ledgerpb.PayCommissionStatementResp, error) {
	s.lastPayStatementReq = in
	if s.err != nil {
		return nil, s.err
	}
	return &ledgerpb.PayCommissionStatementResp{Statement: &ledgerpb.CommissionStatementInfo{StatementNo: in.StatementNo}}, nil
}

func (s *stubLedgerRPC) ListReconcileBatches(_ context.Context, in *ledgerpb.ListReconcileBatchesReq, _ ...grpc.CallOption) (*ledgerpb.ListReconcileBatchesResp, error) {
	s.lastListBatchesReq = in
	if s.err != nil {
		return nil, s.err
	}
	return &ledgerpb.ListReconcileBatchesResp{Total: 1}, nil
}

func (s *stubLedgerRPC) CreateReconcileBatch(_ context.Context, in *ledgerpb.CreateReconcileBatchReq, _ ...grpc.CallOption) (*ledgerpb.CreateReconcileBatchResp, error) {
	s.lastCreateBatchReq = in
	if s.err != nil {
		return nil, s.err
	}
	return &ledgerpb.CreateReconcileBatchResp{Batch: &ledgerpb.ReconcileBatchInfo{BatchNo: "RB001"}}, nil
}

func (s *stubLedgerRPC) ListReconcileDiffs(_ context.Context, in *ledgerpb.ListReconcileDiffsReq, _ ...grpc.CallOption) (*ledgerpb.ListReconcileDiffsResp, error) {
	s.lastListDiffsReq = in
	if s.err != nil {
		return nil, s.err
	}
	return &ledgerpb.ListReconcileDiffsResp{Total: 1}, nil
}

func (s *stubLedgerRPC) HandleReconcileDiff(_ context.Context, in *ledgerpb.HandleReconcileDiffReq, _ ...grpc.CallOption) (*ledgerpb.HandleReconcileDiffResp, error) {
	s.lastHandleDiffReq = in
	if s.err != nil {
		return nil, s.err
	}
	return &ledgerpb.HandleReconcileDiffResp{Diff: &ledgerpb.ReconcileDiffInfo{DiffNo: in.DiffNo}}, nil
}

func (s *stubLedgerRPC) GetLedgerJournal(_ context.Context, in *ledgerpb.GetLedgerJournalReq, _ ...grpc.CallOption) (*ledgerpb.GetLedgerJournalResp, error) {
	if s.err != nil {
		return nil, s.err
	}
	return &ledgerpb.GetLedgerJournalResp{Journal: &ledgerpb.LedgerJournalInfo{JournalNo: in.JournalNo}, Balanced: true}, nil
}

func (s *stubLedgerRPC) CheckLedgerTrialBalance(_ context.Context, _ *ledgerpb.CheckLedgerTrialBalanceReq, _ ...grpc.CallOption) (*ledgerpb.CheckLedgerTrialBalanceResp, error) {
	if s.err != nil {
		return nil, s.err
	}
	return &ledgerpb.CheckLedgerTrialBalanceResp{AllBalanced: true}, nil
}

func (s *stubLedgerRPC) OperatePendingItem(_ context.Context, in *ledgerpb.OperatePendingItemReq, _ ...grpc.CallOption) (*ledgerpb.OperatePendingItemResp, error) {
	if s.err != nil {
		return nil, s.err
	}
	return &ledgerpb.OperatePendingItemResp{Item: &ledgerpb.PendingItemInfo{ItemNo: in.ItemNo}, JournalNo: "JN-PI-1"}, nil
}

func (s *stubLedgerRPC) OperateReserveRecord(_ context.Context, in *ledgerpb.OperateReserveRecordReq, _ ...grpc.CallOption) (*ledgerpb.OperateReserveRecordResp, error) {
	if s.err != nil {
		return nil, s.err
	}
	return &ledgerpb.OperateReserveRecordResp{Record: &ledgerpb.ReserveRecordInfo{ReserveNo: in.ReserveNo}, JournalNo: "JN-RS-1"}, nil
}

func (s *stubLedgerRPC) OperatePendingDeduct(_ context.Context, in *ledgerpb.OperatePendingDeductReq, _ ...grpc.CallOption) (*ledgerpb.OperatePendingDeductResp, error) {
	if s.err != nil {
		return nil, s.err
	}
	return &ledgerpb.OperatePendingDeductResp{Record: &ledgerpb.PendingDeductInfo{DeductNo: in.DeductNo}, CollectedAmount: "50.000000", JournalNo: "JN-PD-1"}, nil
}

func (s *stubLedgerRPC) RunPendingDeductSweep(_ context.Context, _ *ledgerpb.RunPendingDeductSweepReq, _ ...grpc.CallOption) (*ledgerpb.RunPendingDeductSweepResp, error) {
	if s.err != nil {
		return nil, s.err
	}
	return &ledgerpb.RunPendingDeductSweepResp{ProcessedCount: 2, TotalCollectedAmount: "100.000000"}, nil
}

func (s *stubLedgerRPC) RunDueCommissionStatements(_ context.Context, _ *ledgerpb.RunDueCommissionStatementsReq, _ ...grpc.CallOption) (*ledgerpb.RunDueCommissionStatementsResp, error) {
	if s.err != nil {
		return nil, s.err
	}
	return &ledgerpb.RunDueCommissionStatementsResp{GeneratedCount: 1, StatementNos: []string{"CS001"}}, nil
}

func (s *stubLedgerRPC) SimulateBusinessDate(_ context.Context, in *ledgerpb.SimulateBusinessDateReq, _ ...grpc.CallOption) (*ledgerpb.SimulateBusinessDateResp, error) {
	if s.err != nil {
		return nil, s.err
	}
	return &ledgerpb.SimulateBusinessDateResp{CountryCode: in.CountryCode, BaseDate: in.BaseDate, Days: in.Days, SettleDate: "2026-12-15"}, nil
}

// buildFinanceTestRouter 挂载全量 admin_api 路由及 AuthPerm 权限中间件，真实复现路由匹配与鉴权拦截。
func buildFinanceTestRouter(t *testing.T, stub *stubLedgerRPC) http.Handler {
	t.Helper()
	svcCtx := &svc.ServiceContext{
		HealthProbe: health.NewProbe("trade-admin-api-test", time.Second),
		LedgerRpc:   stub,
	}
	r := router.NewRouter()
	specs := handler.BuildRouteSpecs(svcCtx)
	for _, sp := range specs {
		h := sp.Handler
		if sp.Auth == handler.AuthPerm {
			h = adminauth.RequireAnyPermission(sp.Perms...)(h)
		}
		if err := r.Handle(sp.Method, sp.Path, h); err != nil {
			t.Fatalf("register route %s %s failed: %v", sp.Method, sp.Path, err)
		}
	}
	return r
}

// performFinanceReq 以指定管理员上下文发起 HTTP 请求并捕获响应。
func performFinanceReq(rt http.Handler, ac *adminauth.AdminContext, method, target, body string) *httptest.ResponseRecorder {
	var req *http.Request
	if body == "" {
		req = httptest.NewRequest(method, target, nil)
	} else {
		req = httptest.NewRequest(method, target, bytes.NewBufferString(body))
	}
	rec := httptest.NewRecorder()
	rt.ServeHTTP(rec, req.WithContext(adminauth.WithAdminContext(req.Context(), ac)))
	return rec
}

func superFinanceAdmin(accountID uint64) *adminauth.AdminContext {
	return &adminauth.AdminContext{
		BizDomain: "acquiring",
		AccountID: accountID,
		LoginName: "super_fin",
		IsSuper:   true,
	}
}

func permFinanceAdmin(accountID uint64, perms ...string) *adminauth.AdminContext {
	set := make(map[string]struct{}, len(perms))
	for _, p := range perms {
		set[p] = struct{}{}
	}
	return &adminauth.AdminContext{
		BizDomain:   "acquiring",
		AccountID:   accountID,
		LoginName:   "scoped_fin",
		IsSuper:     false,
		Permissions: set,
	}
}

// TestFinanceRouteSpecsAndPermissions 校验全部 26 条财务域路由均已在路由表注册、通过安全校验且权限码声明精确。
func TestFinanceRouteSpecsAndPermissions(t *testing.T) {
	svcCtx := &svc.ServiceContext{
		HealthProbe: health.NewProbe("trade-admin-api-test", time.Second),
	}
	specs := handler.BuildRouteSpecs(svcCtx)
	if err := handler.ValidateRouteSpecs(specs); err != nil {
		t.Fatalf("ValidateRouteSpecs failed: %v", err)
	}

	got := make(map[string][]string)
	for _, sp := range specs {
		got[sp.Method+" "+sp.Path] = sp.Perms
	}

	want := map[string][]string{
		"GET /v1/finance/accounts":                                    {perm.FinanceView},
		"POST /v1/finance/accounts":                                   {perm.FinancePolicyEdit},
		"POST /v1/finance/accounts/:id/status":                        {perm.FinancePolicyEdit},
		"GET /v1/finance/accounts/:id/policy":                         {perm.FinanceView},
		"PUT /v1/finance/accounts/:id/policy":                         {perm.FinancePolicyEdit},
		"GET /v1/finance/entries":                                     {perm.FinanceView},
		"GET /v1/finance/commission-statements":                       {perm.FinanceView},
		"GET /v1/finance/freezes":                                     {perm.FinanceView},
		"GET /v1/finance/pending-items":                               {perm.FinanceView},
		"GET /v1/finance/reserves":                                    {perm.FinanceView},
		"GET /v1/finance/advances":                                    {perm.FinanceView},
		"GET /v1/finance/pending-deducts":                             {perm.FinanceView},
		"GET /v1/finance/deposits":                                    {perm.FinanceView},
		"POST /v1/finance/deposits":                                   {perm.FinanceDepositApprove},
		"POST /v1/finance/deposits/:deposit_no/review":                {perm.FinanceDepositApprove},
		"GET /v1/finance/withdraws":                                   {perm.FinanceView},
		"POST /v1/finance/withdraws":                                  {perm.FinanceWithdrawApprove},
		"POST /v1/finance/withdraws/:withdraw_no/review":              {perm.FinanceWithdrawApprove},
		"POST /v1/finance/withdraws/:withdraw_no/complete":            {perm.FinanceWithdrawApprove},
		"GET /v1/finance/adjusts":                                     {perm.FinanceView},
		"POST /v1/finance/adjusts":                                    {perm.FinanceAdjustCreate},
		"POST /v1/finance/adjusts/:adjust_no/review":                  {perm.FinanceAdjustApprove, perm.FinanceAdjustCreate},
		"POST /v1/finance/reserves/operate":                           {perm.FinanceReserveManage},
		"POST /v1/finance/advances/grant":                             {perm.FinanceReserveManage},
		"POST /v1/finance/freezes/operate":                            {perm.FinanceAdjustCreate},
		"POST /v1/finance/transfers":                                  {perm.FinanceReserveManage},
		"GET /v1/finance/holidays":                                    {perm.FinanceView},
		"POST /v1/finance/holidays":                                   {perm.FinancePolicyEdit},
		"POST /v1/finance/holidays/sync":                              {perm.FinancePolicyEdit},
		"DELETE /v1/finance/holidays/:id":                             {perm.FinancePolicyEdit},
		"GET /v1/finance/commission-rules":                            {perm.FinanceView},
		"POST /v1/finance/commission-rules":                           {perm.FinanceCommissionManage},
		"GET /v1/finance/commission-plans":                            {perm.FinanceView},
		"POST /v1/finance/commission-plans":                           {perm.FinanceCommissionManage},
		"GET /v1/finance/commissions":                                 {perm.FinanceView},
		"POST /v1/finance/commission-statements/generate":             {perm.FinanceCommissionManage},
		"POST /v1/finance/commission-statements/:statement_no/review": {perm.FinanceCommissionApprove},
		"POST /v1/finance/commission-statements/:statement_no/pay":    {perm.FinanceCommissionApprove},
		"GET /v1/finance/reconcile/batches":                           {perm.FinanceView},
		"POST /v1/finance/reconcile/batches":                          {perm.FinanceReconcileHandle},
		"GET /v1/finance/reconcile/diffs":                             {perm.FinanceView},
		"POST /v1/finance/reconcile/diffs/:diff_no/handle":            {perm.FinanceReconcileHandle},
	}

	for key, wantPerms := range want {
		gotPerms, ok := got[key]
		if !ok {
			t.Fatalf("missing expected finance route %s", key)
		}
		if !reflect.DeepEqual(gotPerms, wantPerms) {
			t.Fatalf("route %s perms = %v, want %v", key, gotPerms, wantPerms)
		}
	}
}

// TestFinance3AAccountsPolicyAndSubTables 验证 3A 账户开户、状态更新、策略读写及五类子台账查询的路由与参数透传。
func TestFinance3AAccountsPolicyAndSubTables(t *testing.T) {
	stub := &stubLedgerRPC{}
	rt := buildFinanceTestRouter(t, stub)
	admin := superFinanceAdmin(9001)

	recEnsure := performFinanceReq(rt, admin, http.MethodPost, "/v1/finance/accounts",
		`{"owner_type":1,"owner_id":42,"currency":"BRL","account_sub_type":"MERCHANT_MAIN"}`)
	if recEnsure.Code != http.StatusOK {
		t.Fatalf("ensure account code = %d, body=%s", recEnsure.Code, recEnsure.Body.String())
	}
	if stub.lastEnsureAccountReq == nil || stub.lastEnsureAccountReq.OwnerId != 42 || stub.lastEnsureAccountReq.Currency != "BRL" {
		t.Fatalf("unexpected EnsureAccountReq: %+v", stub.lastEnsureAccountReq)
	}

	recStatus := performFinanceReq(rt, admin, http.MethodPost, "/v1/finance/accounts/55/status",
		`{"status":2,"remark":"freeze payout","operator_id":1}`)
	if recStatus.Code != http.StatusOK {
		t.Fatalf("update status code = %d, body=%s", recStatus.Code, recStatus.Body.String())
	}
	if stub.lastUpdateStatusReq == nil || stub.lastUpdateStatusReq.AccountId != 55 || stub.lastUpdateStatusReq.Status != 2 || stub.lastUpdateStatusReq.OperatorId != 9001 {
		t.Fatalf("unexpected UpdateAccountStatusReq: %+v", stub.lastUpdateStatusReq)
	}

	recGetPol := performFinanceReq(rt, admin, http.MethodGet, "/v1/finance/accounts/55/policy", "")
	if recGetPol.Code != http.StatusOK || stub.lastGetPolicyReq == nil || stub.lastGetPolicyReq.AccountId != 55 {
		t.Fatalf("get policy code=%d req=%+v", recGetPol.Code, stub.lastGetPolicyReq)
	}

	recPutPol := performFinanceReq(rt, admin, http.MethodPut, "/v1/finance/accounts/55/policy",
		`{"settle_cycle_type":2,"settle_days":3,"settle_time":"09:00","settle_timezone":"America/Sao_Paulo","rolling_reserve_enabled":true,"rolling_reserve_rate":"0.1000","rolling_reserve_days":180,"rolling_reserve_cap":"5000.000000","fixed_reserve_target":"1000.000000","fixed_reserve_auto_fill":true,"advance_enabled":true,"advance_limit":"2000.000000","advance_auto_repay":true,"warn_balance":"300.000000","withdraw_fee_type":3,"withdraw_fee_rate":"0.0150","withdraw_fee_fixed":"5.000000","withdraw_fx_markup":"0.0050","remark":"vip"}`)
	if recPutPol.Code != http.StatusOK {
		t.Fatalf("put policy code = %d, body=%s", recPutPol.Code, recPutPol.Body.String())
	}
	if stub.lastUpsertPolicyReq == nil || stub.lastUpsertPolicyReq.AccountId != 55 || stub.lastUpsertPolicyReq.OperatorId != 9001 || stub.lastUpsertPolicyReq.RollingReserveRate != "0.1000" {
		t.Fatalf("unexpected UpsertAccountPolicyReq: %+v", stub.lastUpsertPolicyReq)
	}

	if rec := performFinanceReq(rt, admin, http.MethodGet, "/v1/finance/freezes?account_id=55&owner_type=1&owner_id=42&currency=BRL&freeze_type=4&status=1&biz_no=FRZ1", ""); rec.Code != http.StatusOK || stub.lastListFreezesReq.FreezeType != 4 || stub.lastListFreezesReq.BizNo != "FRZ1" {
		t.Fatalf("list freezes failed: code=%d req=%+v", rec.Code, stub.lastListFreezesReq)
	}
	if rec := performFinanceReq(rt, admin, http.MethodGet, "/v1/finance/pending-items?account_id=55&merchant_id=42&currency=BRL&status=1&biz_no=PI1", ""); rec.Code != http.StatusOK || stub.lastListPendingItemsReq.MerchantId != 42 || stub.lastListPendingItemsReq.BizNo != "PI1" {
		t.Fatalf("list pending items failed: code=%d req=%+v", rec.Code, stub.lastListPendingItemsReq)
	}
	if rec := performFinanceReq(rt, admin, http.MethodGet, "/v1/finance/reserves?account_id=55&merchant_id=42&currency=BRL&reserve_type=2&status=1&biz_no=RES1", ""); rec.Code != http.StatusOK || stub.lastListReservesReq.ReserveType != 2 || stub.lastListReservesReq.BizNo != "RES1" {
		t.Fatalf("list reserves failed: code=%d req=%+v", rec.Code, stub.lastListReservesReq)
	}
	if rec := performFinanceReq(rt, admin, http.MethodGet, "/v1/finance/advances?account_id=55&owner_type=1&owner_id=42&currency=BRL&status=1&biz_no=ADV1", ""); rec.Code != http.StatusOK || stub.lastListAdvancesReq.OwnerId != 42 || stub.lastListAdvancesReq.BizNo != "ADV1" {
		t.Fatalf("list advances failed: code=%d req=%+v", rec.Code, stub.lastListAdvancesReq)
	}
	if rec := performFinanceReq(rt, admin, http.MethodGet, "/v1/finance/pending-deducts?account_id=55&merchant_id=42&currency=BRL&source_type=4&status=1&biz_no=PD1", ""); rec.Code != http.StatusOK || stub.lastListPendingDeductsReq.SourceType != 4 || stub.lastListPendingDeductsReq.BizNo != "PD1" {
		t.Fatalf("list pending deducts failed: code=%d req=%+v", rec.Code, stub.lastListPendingDeductsReq)
	}
}

// TestFinance3BDepositWithdrawAndSpecialOps 验证 3B 内充、提现及四类专项运营接口的字段透传与操作人身份强制注入。
func TestFinance3BDepositWithdrawAndSpecialOps(t *testing.T) {
	stub := &stubLedgerRPC{}
	rt := buildFinanceTestRouter(t, stub)
	admin := superFinanceAdmin(777)

	// 1. 内充查询、创建、审核
	if rec := performFinanceReq(rt, admin, http.MethodGet, "/v1/finance/deposits?merchant_id=42&target_currency=BRL&status=1&deposit_no=DEP001", ""); rec.Code != http.StatusOK || stub.lastListDepositsReq.DepositNo != "DEP001" {
		t.Fatalf("list deposits failed: code=%d req=%+v", rec.Code, stub.lastListDepositsReq)
	}
	recDepCreate := performFinanceReq(rt, admin, http.MethodPost, "/v1/finance/deposits",
		`{"merchant_id":42,"merchant_no":"M42","origin_currency":"USDT","origin_amount":"100","target_currency":"BRL","fx_rate":"5.5","applicant_id":1,"remark":"topup"}`)
	if recDepCreate.Code != http.StatusCreated || stub.lastCreateDepositReq.ApplicantId != 777 || stub.lastCreateDepositReq.FxRate != "5.5" {
		t.Fatalf("create deposit failed: code=%d req=%+v body=%s", recDepCreate.Code, stub.lastCreateDepositReq, recDepCreate.Body.String())
	}
	recDepRev := performFinanceReq(rt, admin, http.MethodPost, "/v1/finance/deposits/DEP001/review",
		`{"action":1,"platform_voucher":"https://v/1","remark":"ok"}`)
	if recDepRev.Code != http.StatusOK || stub.lastReviewDepositReq.DepositNo != "DEP001" || stub.lastReviewDepositReq.ReviewerId != 777 {
		t.Fatalf("review deposit failed: code=%d req=%+v", recDepRev.Code, stub.lastReviewDepositReq)
	}

	// 2. 提现查询、创建、审核、打款核销
	if rec := performFinanceReq(rt, admin, http.MethodGet, "/v1/finance/withdraws?merchant_id=42&currency=BRL&status=2&withdraw_no=WDR001", ""); rec.Code != http.StatusOK || stub.lastListWithdrawsReq.WithdrawNo != "WDR001" {
		t.Fatalf("list withdraws failed: code=%d req=%+v", rec.Code, stub.lastListWithdrawsReq)
	}
	recWdrCreate := performFinanceReq(rt, admin, http.MethodPost, "/v1/finance/withdraws",
		`{"merchant_id":42,"currency":"BRL","apply_amount":"1000","payout_currency":"USDT","wallet_address":"TXYZ","wallet_network":"TRC20","applicant_id":1}`)
	if recWdrCreate.Code != http.StatusCreated || stub.lastCreateWithdrawReq.ApplicantId != 777 || stub.lastCreateWithdrawReq.WalletAddress != "TXYZ" {
		t.Fatalf("create withdraw failed: code=%d req=%+v", recWdrCreate.Code, stub.lastCreateWithdrawReq)
	}
	recWdrRev := performFinanceReq(rt, admin, http.MethodPost, "/v1/finance/withdraws/WDR001/review",
		`{"approved":true,"fx_rate":"0.18","fee_amount":"10","remark":"approved"}`)
	if recWdrRev.Code != http.StatusOK || stub.lastReviewWithdrawReq.WithdrawNo != "WDR001" || !stub.lastReviewWithdrawReq.Approved || stub.lastReviewWithdrawReq.ReviewerId != 777 {
		t.Fatalf("review withdraw failed: code=%d req=%+v", recWdrRev.Code, stub.lastReviewWithdrawReq)
	}
	recWdrComp := performFinanceReq(rt, admin, http.MethodPost, "/v1/finance/withdraws/WDR001/complete",
		`{"transfer_voucher":"https://tx/1","tx_hash":"0xabc","remark":"paid"}`)
	if recWdrComp.Code != http.StatusOK || stub.lastCompleteWithdrawReq.WithdrawNo != "WDR001" || stub.lastCompleteWithdrawReq.PayerId != 777 || stub.lastCompleteWithdrawReq.TxHash != "0xabc" {
		t.Fatalf("complete withdraw failed: code=%d req=%+v", recWdrComp.Code, stub.lastCompleteWithdrawReq)
	}

	// 3. 四类专项运营操作
	recRes := performFinanceReq(rt, admin, http.MethodPost, "/v1/finance/reserves/operate",
		`{"idempotency_key":"k1","account_id":55,"action":1,"amount":"200","remark":"lock"}`)
	if recRes.Code != http.StatusOK || stub.lastFixedReserveReq.OperatorId != 777 || stub.lastFixedReserveReq.Action != 1 {
		t.Fatalf("operate reserve failed: code=%d req=%+v", recRes.Code, stub.lastFixedReserveReq)
	}
	recAdv := performFinanceReq(rt, admin, http.MethodPost, "/v1/finance/advances/grant",
		`{"idempotency_key":"k2","account_id":55,"amount":"500","due_at":"2026-12-31T00:00:00Z","remark":"bridge"}`)
	if recAdv.Code != http.StatusOK || stub.lastGrantAdvanceReq.OperatorId != 777 || stub.lastGrantAdvanceReq.Amount != "500" {
		t.Fatalf("grant advance failed: code=%d req=%+v", recAdv.Code, stub.lastGrantAdvanceReq)
	}
	recFrz := performFinanceReq(rt, admin, http.MethodPost, "/v1/finance/freezes/operate",
		`{"idempotency_key":"k3","account_id":55,"action":1,"amount":"120","reason":"risk hold"}`)
	if recFrz.Code != http.StatusOK || stub.lastManualFreezeReq.OperatorId != 777 || stub.lastManualFreezeReq.Reason != "risk hold" {
		t.Fatalf("manual freeze failed: code=%d req=%+v", recFrz.Code, stub.lastManualFreezeReq)
	}
	recTrf := performFinanceReq(rt, admin, http.MethodPost, "/v1/finance/transfers",
		`{"idempotency_key":"k4","from_merchant_id":1,"to_merchant_id":2,"currency":"BRL","amount":"300","remark":"rebalance"}`)
	if recTrf.Code != http.StatusOK || stub.lastTransferReq.OperatorId != 777 || stub.lastTransferReq.FromMerchantId != 1 || stub.lastTransferReq.ToMerchantId != 2 {
		t.Fatalf("merchant transfer failed: code=%d req=%+v", recTrf.Code, stub.lastTransferReq)
	}
}

// TestFinanceAdjustReviewActionPermissionGuard 验证人工调账复核的动作级越权防护与只读账号写入拦截。
func TestFinanceAdjustReviewActionPermissionGuard(t *testing.T) {
	stub := &stubLedgerRPC{}
	rt := buildFinanceTestRouter(t, stub)

	creatorOnly := permFinanceAdmin(101, perm.FinanceAdjustCreate)
	approverOnly := permFinanceAdmin(202, perm.FinanceAdjustApprove)
	viewOnly := permFinanceAdmin(303, perm.FinanceView)

	// 1. 仅持有 adjust_create 的人允许发起调账与查询（若加上 view）并撤回（action=3），严禁通过（action=1）或驳回（action=2）
	recCreate := performFinanceReq(rt, creatorOnly, http.MethodPost, "/v1/finance/adjusts",
		`{"account_id":55,"pool_type":1,"direction":1,"adjust_type":2,"amount":"50","reason":"fix"}`)
	if recCreate.Code != http.StatusCreated || stub.lastCreateAdjustReq.ApplicantId != 101 {
		t.Fatalf("creator create adjust failed: code=%d req=%+v", recCreate.Code, stub.lastCreateAdjustReq)
	}

	recApproveDenied := performFinanceReq(rt, creatorOnly, http.MethodPost, "/v1/finance/adjusts/ADJ001/review", `{"action":1}`)
	if recApproveDenied.Code != http.StatusForbidden {
		t.Fatalf("creator approve adjust code = %d, want 403", recApproveDenied.Code)
	}
	if stub.lastReviewAdjustReq != nil {
		t.Fatalf("creator approve should be blocked before RPC, got req=%+v", stub.lastReviewAdjustReq)
	}

	recRejectDenied := performFinanceReq(rt, creatorOnly, http.MethodPost, "/v1/finance/adjusts/ADJ001/review", `{"action":2,"reject_reason":"nope"}`)
	if recRejectDenied.Code != http.StatusForbidden || stub.lastReviewAdjustReq != nil {
		t.Fatalf("creator reject adjust should return 403 before RPC, got code=%d", recRejectDenied.Code)
	}

	// 2. action=3（撤回）允许 adjust_create 放行并注入当前 ReviewerId
	recWithdrawOK := performFinanceReq(rt, creatorOnly, http.MethodPost, "/v1/finance/adjusts/ADJ001/review", `{"action":3}`)
	if recWithdrawOK.Code != http.StatusOK || stub.lastReviewAdjustReq == nil || stub.lastReviewAdjustReq.Action != 3 || stub.lastReviewAdjustReq.ReviewerId != 101 {
		t.Fatalf("creator withdraw adjust failed: code=%d req=%+v", recWithdrawOK.Code, stub.lastReviewAdjustReq)
	}

	// 3. 持有 adjust_approve 允许通过与驳回
	recApproveOK := performFinanceReq(rt, approverOnly, http.MethodPost, "/v1/finance/adjusts/ADJ001/review", `{"action":1}`)
	if recApproveOK.Code != http.StatusOK || stub.lastReviewAdjustReq.ReviewerId != 202 || stub.lastReviewAdjustReq.Action != 1 {
		t.Fatalf("approver approve adjust failed: code=%d req=%+v", recApproveOK.Code, stub.lastReviewAdjustReq)
	}

	// 4. 仅持有 finance.view 被拦截在所有写接口之外
	if rec := performFinanceReq(rt, viewOnly, http.MethodPost, "/v1/finance/accounts", `{"owner_type":1,"owner_id":42,"currency":"BRL"}`); rec.Code != http.StatusForbidden {
		t.Fatalf("viewOnly POST /v1/finance/accounts code = %d, want 403", rec.Code)
	}
	if rec := performFinanceReq(rt, viewOnly, http.MethodPost, "/v1/finance/transfers", `{"from_merchant_id":1,"to_merchant_id":2,"currency":"BRL","amount":"1"}`); rec.Code != http.StatusForbidden {
		t.Fatalf("viewOnly POST /v1/finance/transfers code = %d, want 403", rec.Code)
	}
}

// TestFinanceValidationAndGRPCErrorMapping 验证路径参数/请求体校验及 gRPC 状态码到 HTTP 状态码的精确映射。
func TestFinanceValidationAndGRPCErrorMapping(t *testing.T) {
	stub := &stubLedgerRPC{}
	rt := buildFinanceTestRouter(t, stub)
	admin := superFinanceAdmin(888)

	// 非法路径 ID 与非法 JSON 返回 400
	if rec := performFinanceReq(rt, admin, http.MethodGet, "/v1/finance/accounts/abc/policy", ""); rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid account id policy code = %d, want 400", rec.Code)
	}
	if rec := performFinanceReq(rt, admin, http.MethodPost, "/v1/finance/accounts/0/status", `{"status":2}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("zero account id status code = %d, want 400", rec.Code)
	}
	if rec := performFinanceReq(rt, admin, http.MethodPost, "/v1/finance/deposits", `{bad-json`); rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid json body code = %d, want 400", rec.Code)
	}

	cases := []struct {
		name     string
		grpcErr  error
		wantHTTP int
		wantCode string
	}{
		{name: "InvalidArgument", grpcErr: status.Error(codes.InvalidArgument, "bad amount"), wantHTTP: http.StatusBadRequest, wantCode: "BAD_REQUEST"},
		{name: "PermissionDenied", grpcErr: status.Error(codes.PermissionDenied, "maker checker denied"), wantHTTP: http.StatusForbidden, wantCode: "FORBIDDEN"},
		{name: "NotFound", grpcErr: status.Error(codes.NotFound, "account not found"), wantHTTP: http.StatusNotFound, wantCode: "NOT_FOUND"},
		{name: "FailedPrecondition", grpcErr: status.Error(codes.FailedPrecondition, "insufficient balance"), wantHTTP: http.StatusConflict, wantCode: "CONFLICT"},
		{name: "AlreadyExists", grpcErr: status.Error(codes.AlreadyExists, "duplicate key"), wantHTTP: http.StatusConflict, wantCode: "CONFLICT"},
		{name: "Aborted", grpcErr: status.Error(codes.Aborted, "concurrent retry"), wantHTTP: http.StatusConflict, wantCode: "CONFLICT"},
		{name: "Internal", grpcErr: status.Error(codes.Internal, "db down"), wantHTTP: http.StatusInternalServerError, wantCode: "INTERNAL_ERROR"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			stub.err = tc.grpcErr
			rec := performFinanceReq(rt, admin, http.MethodPost, "/v1/finance/adjusts/ADJ001/review", `{"action":1}`)
			if rec.Code != tc.wantHTTP {
				t.Fatalf("%s HTTP status = %d, want %d, body=%s", tc.name, rec.Code, tc.wantHTTP, rec.Body.String())
			}
			var payload map[string]string
			if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
				t.Fatalf("decode error body: %v", err)
			}
			if payload["code"] != tc.wantCode {
				t.Fatalf("%s error code = %q, want %q", tc.name, payload["code"], tc.wantCode)
			}
		})
	}
}

// TestFinance3CSettlementCommissionAndReconcile 验证 3C 节假日日历、返佣规则/方案/结算单与三方对账路由、参数透传及权限隔离。
func TestFinance3CSettlementCommissionAndReconcile(t *testing.T) {
	stub := &stubLedgerRPC{}
	rt := buildFinanceTestRouter(t, stub)
	admin := superFinanceAdmin(5001)

	// 1. 节假日日历（查询 / 写入 / 删除）
	if rec := performFinanceReq(rt, admin, http.MethodGet, "/v1/finance/holidays?country_code=US&start_date=2026-01-01&end_date=2026-12-31&day_type=1", ""); rec.Code != http.StatusOK || stub.lastListHolidaysReq.CountryCode != "US" || stub.lastListHolidaysReq.DayType != 1 {
		t.Fatalf("list holidays failed: code=%d req=%+v", rec.Code, stub.lastListHolidaysReq)
	}
	if rec := performFinanceReq(rt, admin, http.MethodPost, "/v1/finance/holidays", `{"country_code":"US","calendar_date":"2026-12-25","day_type":1,"name":"Christmas"}`); rec.Code != http.StatusOK || stub.lastUpsertHolidayReq.Name != "Christmas" {
		t.Fatalf("upsert holiday failed: code=%d req=%+v", rec.Code, stub.lastUpsertHolidayReq)
	}
	if rec := performFinanceReq(rt, admin, http.MethodDelete, "/v1/finance/holidays/18", ""); rec.Code != http.StatusOK || stub.lastDeleteHolidayReq.Id != 18 {
		t.Fatalf("delete holiday failed: code=%d req=%+v", rec.Code, stub.lastDeleteHolidayReq)
	}
	if rec := performFinanceReq(rt, admin, http.MethodDelete, "/v1/finance/holidays/bad", ""); rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid holiday delete id code = %d, want 400", rec.Code)
	}

	// 2. 返佣规则与定时结算方案
	if rec := performFinanceReq(rt, admin, http.MethodGet, "/v1/finance/commission-rules?beneficiary_type=1&beneficiary_id=10&currency=BRL&status=1", ""); rec.Code != http.StatusOK || stub.lastListRulesReq.BeneficiaryId != 10 {
		t.Fatalf("list commission rules failed: code=%d req=%+v", rec.Code, stub.lastListRulesReq)
	}
	if rec := performFinanceReq(rt, admin, http.MethodPost, "/v1/finance/commission-rules", `{"beneficiary_type":1,"beneficiary_id":10,"biz_type":1,"currency":"BRL","calc_mode":1,"base_fee_rate":"0.025"}`); rec.Code != http.StatusOK || stub.lastUpsertRuleReq.OperatorId != 5001 || stub.lastUpsertRuleReq.BaseFeeRate != "0.025" {
		t.Fatalf("upsert commission rule failed: code=%d req=%+v", rec.Code, stub.lastUpsertRuleReq)
	}
	if rec := performFinanceReq(rt, admin, http.MethodGet, "/v1/finance/commission-plans?beneficiary_type=1&beneficiary_id=10&currency=BRL&settle_cycle=3", ""); rec.Code != http.StatusOK || stub.lastListPlansReq.SettleCycle != 3 {
		t.Fatalf("list commission plans failed: code=%d req=%+v", rec.Code, stub.lastListPlansReq)
	}
	if rec := performFinanceReq(rt, admin, http.MethodPost, "/v1/finance/commission-plans", `{"beneficiary_type":1,"beneficiary_id":10,"currency":"BRL","settle_cycle":3,"settle_day":1,"settle_time":"02:00","settle_timezone":"UTC","payout_mode":1}`); rec.Code != http.StatusOK || stub.lastUpsertPlanReq.OperatorId != 5001 || stub.lastUpsertPlanReq.SettleDay != 1 {
		t.Fatalf("upsert commission plan failed: code=%d req=%+v", rec.Code, stub.lastUpsertPlanReq)
	}

	// 3. 分润明细与结算单生成/查询/审核/发放（验证 /generate 与 /:statement_no/* 路由共存）
	if rec := performFinanceReq(rt, admin, http.MethodGet, "/v1/finance/commissions?beneficiary_type=1&beneficiary_id=10&currency=BRL&biz_no=ORD1", ""); rec.Code != http.StatusOK || stub.lastListCommissionsReq.BizNo != "ORD1" {
		t.Fatalf("list commissions failed: code=%d req=%+v", rec.Code, stub.lastListCommissionsReq)
	}
	if rec := performFinanceReq(rt, admin, http.MethodGet, "/v1/finance/commission-statements?currency=BRL&statement_no=CS001&period_key=2026-W49", ""); rec.Code != http.StatusOK || stub.lastListStatementsReq.Currency != "BRL" || stub.lastListStatementsReq.StatementNo != "CS001" {
		t.Fatalf("list statements failed: code=%d req=%+v", rec.Code, stub.lastListStatementsReq)
	}
	if rec := performFinanceReq(rt, admin, http.MethodPost, "/v1/finance/commission-statements/generate", `{"beneficiary_type":1,"beneficiary_id":10,"currency":"BRL","period_key":"2026-W49","period_start_at":"2026-12-01T00:00:00Z","period_end_at":"2026-12-08T00:00:00Z"}`); rec.Code != http.StatusCreated || stub.lastGenerateStatementReq.OperatorId != 5001 || stub.lastGenerateStatementReq.PeriodKey != "2026-W49" {
		t.Fatalf("generate statement failed: code=%d req=%+v body=%s", rec.Code, stub.lastGenerateStatementReq, rec.Body.String())
	}
	if rec := performFinanceReq(rt, admin, http.MethodPost, "/v1/finance/commission-statements/CS001/review", `{"action":1,"manual_adjust_amount":"10.00","remark":"approved"}`); rec.Code != http.StatusOK || stub.lastReviewStatementReq.StatementNo != "CS001" || stub.lastReviewStatementReq.ReviewerId != 5001 {
		t.Fatalf("review statement failed: code=%d req=%+v", rec.Code, stub.lastReviewStatementReq)
	}
	if rec := performFinanceReq(rt, admin, http.MethodPost, "/v1/finance/commission-statements/CS001/pay", `{"payout_currency":"USDT","fx_rate":"0.18","voucher_url":"https://tx/1"}`); rec.Code != http.StatusOK || stub.lastPayStatementReq.StatementNo != "CS001" || stub.lastPayStatementReq.PaidBy != 5001 {
		t.Fatalf("pay statement failed: code=%d req=%+v", rec.Code, stub.lastPayStatementReq)
	}

	// 4. 三方对账批次与差错处置
	if rec := performFinanceReq(rt, admin, http.MethodGet, "/v1/finance/reconcile/batches?channel_code=PAYBR&reconcile_date=2026-12-07&biz_type=PAYIN&status=3", ""); rec.Code != http.StatusOK || stub.lastListBatchesReq.ChannelCode != "PAYBR" {
		t.Fatalf("list reconcile batches failed: code=%d req=%+v", rec.Code, stub.lastListBatchesReq)
	}
	if rec := performFinanceReq(rt, admin, http.MethodPost, "/v1/finance/reconcile/batches", `{"channel_code":"PAYBR","reconcile_date":"2026-12-07","biz_type":"PAYIN","currency":"BRL","local_count":10,"local_amount":"1000","channel_count":11,"channel_amount":"1100","diffs":[{"order_no":"O1","diff_type":1,"channel_amount":"100"}]}`); rec.Code != http.StatusCreated || len(stub.lastCreateBatchReq.Diffs) != 1 {
		t.Fatalf("create reconcile batch failed: code=%d req=%+v", rec.Code, stub.lastCreateBatchReq)
	}
	if rec := performFinanceReq(rt, admin, http.MethodGet, "/v1/finance/reconcile/diffs?batch_no=RB001&diff_type=1&handle_status=1", ""); rec.Code != http.StatusOK || stub.lastListDiffsReq.BatchNo != "RB001" {
		t.Fatalf("list reconcile diffs failed: code=%d req=%+v", rec.Code, stub.lastListDiffsReq)
	}
	if rec := performFinanceReq(rt, admin, http.MethodPost, "/v1/finance/reconcile/diffs/RD001/handle", `{"handle_status":3,"adjust_no":"ADJ1","remark":"matched"}`); rec.Code != http.StatusOK || stub.lastHandleDiffReq.DiffNo != "RD001" || stub.lastHandleDiffReq.HandlerId != 5001 {
		t.Fatalf("handle reconcile diff failed: code=%d req=%+v", rec.Code, stub.lastHandleDiffReq)
	}

	// 5. RBAC 权限隔离验证
	commManager := permFinanceAdmin(6001, perm.FinanceCommissionManage)
	commApprover := permFinanceAdmin(6002, perm.FinanceCommissionApprove)
	viewOnly := permFinanceAdmin(6003, perm.FinanceView)

	if rec := performFinanceReq(rt, commManager, http.MethodPost, "/v1/finance/commission-statements/CS001/review", `{"action":1}`); rec.Code != http.StatusForbidden {
		t.Fatalf("commission_manage should get 403 on review, got %d", rec.Code)
	}
	if rec := performFinanceReq(rt, commManager, http.MethodPost, "/v1/finance/commission-statements/CS001/pay", `{}`); rec.Code != http.StatusForbidden {
		t.Fatalf("commission_manage should get 403 on pay, got %d", rec.Code)
	}
	if rec := performFinanceReq(rt, commApprover, http.MethodPost, "/v1/finance/commission-rules", `{"beneficiary_type":1}`); rec.Code != http.StatusForbidden {
		t.Fatalf("commission_approve should get 403 on commission-rules, got %d", rec.Code)
	}
	if rec := performFinanceReq(rt, viewOnly, http.MethodPost, "/v1/finance/holidays", `{"calendar_date":"2026-12-25","day_type":1}`); rec.Code != http.StatusForbidden {
		t.Fatalf("viewOnly should get 403 on POST holidays, got %d", rec.Code)
	}
	if rec := performFinanceReq(rt, admin, http.MethodPost, "/v1/finance/holidays/sync", `{"country_code":"BR","year":2026,"overwrite":true,"include_regional":false}`); rec.Code != http.StatusOK || stub.lastSyncHolidaysReq.CountryCode != "BR" || stub.lastSyncHolidaysReq.Year != 2026 || !stub.lastSyncHolidaysReq.Overwrite {
		t.Fatalf("sync holidays failed: code=%d req=%+v", rec.Code, stub.lastSyncHolidaysReq)
	}
	if rec := performFinanceReq(rt, admin, http.MethodPost, "/v1/finance/holidays/import", `{"country_code":"BR","year":2026,"overwrite":true,"items":[{"calendar_date":"2026-01-01","day_type":1,"name":"New Year"}]}`); rec.Code != http.StatusOK || stub.lastImportHolidaysReq == nil || stub.lastImportHolidaysReq.CountryCode != "BR" || stub.lastImportHolidaysReq.OperatorId != 5001 || len(stub.lastImportHolidaysReq.Items) != 1 {
		t.Fatalf("import holidays failed: code=%d req=%+v", rec.Code, stub.lastImportHolidaysReq)
	}
	if rec := performFinanceReq(rt, viewOnly, http.MethodPost, "/v1/finance/holidays/import", `{"country_code":"BR","items":[{"calendar_date":"2026-01-01","day_type":1}]}`); rec.Code != http.StatusForbidden {
		t.Fatalf("viewOnly should get 403 on POST holidays/import, got %d", rec.Code)
	}
	if rec := performFinanceReq(rt, admin, http.MethodPost, "/v1/finance/withdraws", `{"merchant_id":101,"currency":"BRL","apply_amount":"100","wallet_address":"T123","ext_request_id":"WDR-IDEM-001"}`); rec.Code != http.StatusCreated || stub.lastCreateWithdrawReq == nil || stub.lastCreateWithdrawReq.ExtRequestId != "WDR-IDEM-001" {
		t.Fatalf("create withdraw ext_request_id forwarding failed: code=%d req=%+v", rec.Code, stub.lastCreateWithdrawReq)
	}
	if rec := performFinanceReq(rt, viewOnly, http.MethodPost, "/v1/finance/holidays/sync", `{"country_code":"BR","year":2026}`); rec.Code != http.StatusForbidden {
		t.Fatalf("viewOnly should get 403 on POST holidays/sync, got %d", rec.Code)
	}
	stub.err = status.Error(codes.Unavailable, "Nager.Date timeout")
	if rec := performFinanceReq(rt, admin, http.MethodPost, "/v1/finance/holidays/sync", `{"country_code":"BR","year":2026}`); rec.Code != http.StatusBadGateway {
		t.Fatalf("unavailable upstream should map to 502, got %d", rec.Code)
	}
	stub.err = nil
	if rec := performFinanceReq(rt, viewOnly, http.MethodPost, "/v1/finance/reconcile/batches", `{"channel_code":"PAYBR"}`); rec.Code != http.StatusForbidden {
		t.Fatalf("viewOnly should get 403 on POST reconcile batches, got %d", rec.Code)
	}
}

// TestFinanceP1BRoutesAndPermissions 验证 P1-B 新增 8 个财务路由的鉴权与参数透传。
func TestFinanceP1BRoutesAndPermissions(t *testing.T) {
	stub := &stubLedgerRPC{}
	rt := buildFinanceTestRouter(t, stub)
	admin := superFinanceAdmin(6001)
	viewOnly := permFinanceAdmin(6003, perm.FinanceView)

	if rec := performFinanceReq(rt, viewOnly, http.MethodGet, "/v1/finance/journals/JN001", ""); rec.Code != http.StatusOK {
		t.Fatalf("GET journal failed: code=%d body=%s", rec.Code, rec.Body.String())
	}
	if rec := performFinanceReq(rt, viewOnly, http.MethodGet, "/v1/finance/trial-balance?currency=USD", ""); rec.Code != http.StatusOK {
		t.Fatalf("GET trial-balance failed: code=%d body=%s", rec.Code, rec.Body.String())
	}
	if rec := performFinanceReq(rt, viewOnly, http.MethodGet, "/v1/finance/holidays/simulate?country_code=BR&base_date=2026-12-12&days=2", ""); rec.Code != http.StatusOK {
		t.Fatalf("GET holidays/simulate failed: code=%d body=%s", rec.Code, rec.Body.String())
	}
	if rec := performFinanceReq(rt, viewOnly, http.MethodPost, "/v1/finance/pending-items/PI001/operate", `{"action":"release_now"}`); rec.Code != http.StatusForbidden {
		t.Fatalf("viewOnly should get 403 on pending-items operate, got %d", rec.Code)
	}
	if rec := performFinanceReq(rt, admin, http.MethodPost, "/v1/finance/pending-items/PI001/operate", `{"action":"release_now"}`); rec.Code != http.StatusOK {
		t.Fatalf("POST pending-items operate failed: code=%d body=%s", rec.Code, rec.Body.String())
	}
	if rec := performFinanceReq(rt, admin, http.MethodPost, "/v1/finance/reserves/RR001/operate", `{"action":"pause"}`); rec.Code != http.StatusOK {
		t.Fatalf("POST reserves operate failed: code=%d body=%s", rec.Code, rec.Body.String())
	}
	if rec := performFinanceReq(rt, admin, http.MethodPost, "/v1/finance/pending-deducts/PD001/operate", `{"action":"collect_now"}`); rec.Code != http.StatusOK {
		t.Fatalf("POST pending-deducts operate failed: code=%d body=%s", rec.Code, rec.Body.String())
	}
	if rec := performFinanceReq(rt, admin, http.MethodPost, "/v1/finance/pending-deducts/sweep", `{"limit":50}`); rec.Code != http.StatusOK {
		t.Fatalf("POST pending-deducts sweep failed: code=%d body=%s", rec.Code, rec.Body.String())
	}
	if rec := performFinanceReq(rt, admin, http.MethodPost, "/v1/finance/commission-statements/run-due", `{"as_of_date":"2026-12-12"}`); rec.Code != http.StatusOK {
		t.Fatalf("POST commission-statements run-due failed: code=%d body=%s", rec.Code, rec.Body.String())
	}
}
