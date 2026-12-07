// Package svc 组装 risk-rpc 所需的风控评分策略、黑白灰名单、卡指纹画像及运营预警 Model。
package svc

import (
	"github.com/zeromicro/go-zero/core/stores/sqlx"

	"github.com/charliswen/trade_go/app/risk/model"
	"github.com/charliswen/trade_go/app/risk/rpc/internal/config"
	"github.com/charliswen/trade_go/pkg/idgen"
)

// ServiceContext 保存 risk-rpc 全局共享依赖。
type ServiceContext struct {
	Config           config.Config
	DB               sqlx.SqlConn
	IDGen            *idgen.Generator               // 评估流水与预警事件单号生成器（节点 ID=6）
	PolicyModel      model.TRiskMerchantPolicyModel // 商户风控策略（含影子模式与三方降级）Model
	RuleModel        model.TRiskRuleModel           // 事前风控评分规则 Model
	NameListModel    model.TRiskNameListModel       // 统一黑白灰名单 Model
	CardProfileModel model.TRiskCardProfileModel    // PCI 合规卡指纹风险画像 Model
	EvalLogModel     model.TRiskEvalLogModel        // 实时风控评估流水 Model
	AlertRuleModel   model.TRiskAlertRuleModel      // 运营监控预警规则 Model
	AlertEventModel  model.TRiskAlertEventModel     // 运营监控预警事件 Model
}

// NewServiceContext 初始化 trade_risk 数据库连接与风控域依赖。
func NewServiceContext(c config.Config) *ServiceContext {
	conn := sqlx.NewMysql(c.DB.DataSource)
	gen, err := idgen.NewGenerator(6)
	if err != nil {
		panic(err)
	}
	return &ServiceContext{
		Config:           c,
		DB:               conn,
		IDGen:            gen,
		PolicyModel:      model.NewTRiskMerchantPolicyModel(conn, c.Cache),
		RuleModel:        model.NewTRiskRuleModel(conn, c.Cache),
		NameListModel:    model.NewTRiskNameListModel(conn, c.Cache),
		CardProfileModel: model.NewTRiskCardProfileModel(conn, c.Cache),
		EvalLogModel:     model.NewTRiskEvalLogModel(conn, c.Cache),
		AlertRuleModel:   model.NewTRiskAlertRuleModel(conn, c.Cache),
		AlertEventModel:  model.NewTRiskAlertEventModel(conn, c.Cache),
	}
}
