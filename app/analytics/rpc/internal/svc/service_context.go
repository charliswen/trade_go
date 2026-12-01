// Package svc 组装 analytics-rpc 所需的多维趋势、日利润、代理统计、六池余额快照及异步导出任务 Model。
package svc

import (
	"github.com/zeromicro/go-zero/core/stores/sqlx"

	"github.com/charliswen/trade_go/app/analytics/model"
	"github.com/charliswen/trade_go/app/analytics/rpc/internal/config"
	"github.com/charliswen/trade_go/pkg/idgen"
)

// ServiceContext 保存 analytics-rpc 全局共享依赖。
type ServiceContext struct {
	Config              config.Config
	DB                  sqlx.SqlConn
	IDGen               *idgen.Generator                      // 报表导出任务单号生成器（节点 ID=9）
	TradeHourlyModel    model.TStatsTradeHourlyModel          // 小时级 5 维交易趋势 Model
	TradeDailyModel     model.TStatsTradeDailyModel           // 日级交易与平台毛利统计 Model
	AgentDailyModel     model.TStatsAgentDailyModel           // 代理/介绍人日维度统计 Model
	BalanceDailyModel   model.TStatsMerchantBalanceDailyModel // 商户六池日终余额快照与试算平衡 Model
	DisputeMonthlyModel model.TStatsDisputeMonthlyModel       // 月度拒付率合规统计 Model
	RiskDailyModel      model.TStatsRiskDailyModel            // 日级风控拦截与预警统计 Model
	ExportTaskModel     model.TReportExportTaskModel          // 异步大报表导出任务 Model
}

// NewServiceContext 初始化 trade_analytics 数据库连接与统计报表域依赖。
func NewServiceContext(c config.Config) *ServiceContext {
	conn := sqlx.NewMysql(c.DB.DataSource)
	gen, err := idgen.NewGenerator(9)
	if err != nil {
		panic(err)
	}
	return &ServiceContext{
		Config:              c,
		DB:                  conn,
		IDGen:               gen,
		TradeHourlyModel:    model.NewTStatsTradeHourlyModel(conn, c.Cache),
		TradeDailyModel:     model.NewTStatsTradeDailyModel(conn, c.Cache),
		AgentDailyModel:     model.NewTStatsAgentDailyModel(conn, c.Cache),
		BalanceDailyModel:   model.NewTStatsMerchantBalanceDailyModel(conn, c.Cache),
		DisputeMonthlyModel: model.NewTStatsDisputeMonthlyModel(conn, c.Cache),
		RiskDailyModel:      model.NewTStatsRiskDailyModel(conn, c.Cache),
		ExportTaskModel:     model.NewTReportExportTaskModel(conn, c.Cache),
	}
}
