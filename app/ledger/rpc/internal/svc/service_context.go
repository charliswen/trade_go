// Package svc 组装 ledger-rpc 所需的六池托管账务、复式分录与返佣周期结算 Model。
package svc

import (
	"strings"

	"github.com/zeromicro/go-zero/core/stores/sqlx"
	"github.com/zeromicro/go-zero/zrpc"

	"trade_go/app/ledger/model"
	"trade_go/app/ledger/rpc/internal/config"
	"trade_go/app/merchant/rpc/merchant"
	"trade_go/pkg/idgen"
)

// ServiceContext 保存 ledger-rpc 全局共享依赖。
type ServiceContext struct {
	Config              config.Config
	DB                  sqlx.SqlConn
	IDGen               *idgen.Generator                      // 凭证与结算单号生成器（节点 ID=3）
	MerchantRpc         merchant.Merchant                     // 可选：商户域 RPC 客户端（提现准入与介绍人查询）
	AccountModel        model.TAccountModel                   // 商户六池资金账户 Model
	AccountPolicyModel  model.TAccountPolicyModel             // 结算/保证金/预支策略 Model
	JournalModel        model.TLedgerJournalModel             // 复式记账凭证主表 Model
	EntryModel          model.TLedgerEntryModel               // 复式记账分录明细 Model
	FreezeModel         model.TLedgerFreezeRecordModel        // 资金冻结/解冻记录 Model
	PendingItemModel    model.TLedgerPendingItemModel         // 待结算在途台账 Model
	ReserveModel        model.TLedgerReserveRecordModel       // 滚动/定额保证金台账 Model
	AdvanceModel        model.TLedgerAdvanceRecordModel       // 预支资金台账 Model
	PendingDeductModel  model.TLedgerPendingDeductModel       // 余额不足待补扣队列 Model
	DepositOrderModel   model.TLedgerDepositOrderModel        // 商户内充审批单 Model
	WithdrawOrderModel  model.TLedgerWithdrawOrderModel       // 商户提现审批单 Model
	AdjustOrderModel    model.TLedgerAdjustOrderModel         // 人工调账审批单 Model
	HolidayModel        model.THolidayCalendarModel           // 结算节假日日历 Model
	ReconcileBatchModel model.TLedgerReconcileBatchModel      // 日终三方对账批次 Model
	ReconcileDiffModel  model.TLedgerReconcileDiffModel       // 对账差错明细 Model
	CommissionModel     model.TLedgerCommissionModel          // 返佣计提明细 Model
	CommissionPlanModel model.TLedgerCommissionPlanModel      // 返佣周期结算方案 Model
	CommissionRuleModel model.TLedgerCommissionRuleModel      // 返佣费率规则 Model
	StatementModel      model.TLedgerCommissionStatementModel // 返佣周期结算单 Model
	OutboxModel         model.TOutboxEventModel               // 本地事务消息表 Model
}

// NewServiceContext 初始化 trade_ledger 数据库连接与账务域依赖，并在生产模式启动前执行 PCI 配置强校验。
func NewServiceContext(c config.Config) *ServiceContext {
	if err := config.ValidateConfig(c); err != nil {
		panic(err)
	}
	conn := sqlx.NewMysql(c.DB.DataSource)
	gen, err := idgen.NewServiceGenerator(3, c.Mode)
	if err != nil {
		panic(err)
	}
	var merchantCli merchant.Merchant
	if len(c.MerchantRpc.Endpoints) > 0 || strings.TrimSpace(c.MerchantRpc.Target) != "" {
		if zcli, zErr := zrpc.NewClient(c.MerchantRpc); zErr == nil {
			merchantCli = merchant.NewMerchant(zcli)
		}
	}
	return &ServiceContext{
		Config:              c,
		DB:                  conn,
		IDGen:               gen,
		MerchantRpc:         merchantCli,
		AccountModel:        model.NewTAccountModel(conn, c.Cache),
		AccountPolicyModel:  model.NewTAccountPolicyModel(conn, c.Cache),
		JournalModel:        model.NewTLedgerJournalModel(conn, c.Cache),
		EntryModel:          model.NewTLedgerEntryModel(conn, c.Cache),
		FreezeModel:         model.NewTLedgerFreezeRecordModel(conn, c.Cache),
		PendingItemModel:    model.NewTLedgerPendingItemModel(conn, c.Cache),
		ReserveModel:        model.NewTLedgerReserveRecordModel(conn, c.Cache),
		AdvanceModel:        model.NewTLedgerAdvanceRecordModel(conn, c.Cache),
		PendingDeductModel:  model.NewTLedgerPendingDeductModel(conn, c.Cache),
		DepositOrderModel:   model.NewTLedgerDepositOrderModel(conn, c.Cache),
		WithdrawOrderModel:  model.NewTLedgerWithdrawOrderModel(conn, c.Cache),
		AdjustOrderModel:    model.NewTLedgerAdjustOrderModel(conn, c.Cache),
		HolidayModel:        model.NewTHolidayCalendarModel(conn, c.Cache),
		ReconcileBatchModel: model.NewTLedgerReconcileBatchModel(conn, c.Cache),
		ReconcileDiffModel:  model.NewTLedgerReconcileDiffModel(conn, c.Cache),
		CommissionModel:     model.NewTLedgerCommissionModel(conn, c.Cache),
		CommissionPlanModel: model.NewTLedgerCommissionPlanModel(conn, c.Cache),
		CommissionRuleModel: model.NewTLedgerCommissionRuleModel(conn, c.Cache),
		StatementModel:      model.NewTLedgerCommissionStatementModel(conn, c.Cache),
		OutboxModel:         model.NewTOutboxEventModel(conn, c.Cache),
	}
}
