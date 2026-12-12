// Package svc 组装 merchant-rpc 所需的数据库连接、单号生成器与商户域核心 Model。
package svc

import (
	"github.com/zeromicro/go-zero/core/stores/sqlx"

	"trade_go/app/merchant/model"
	"trade_go/app/merchant/rpc/internal/config"
	"trade_go/pkg/idgen"
)

// ServiceContext 保存 merchant-rpc 全局共享依赖。
type ServiceContext struct {
	Config         config.Config
	DB             sqlx.SqlConn
	IDGen          *idgen.Generator              // 分布式事件与业务单号生成器
	MerchantModel  model.TMerchantModel          // 商户主表 Model
	AppModel       model.TMerchantAppModel       // 商户应用/站点 Model
	ReferrerModel  model.TMerchantReferrerModel  // 商户介绍人绑定关系 Model
	CurrencyModel  model.TMerchantCurrencyModel  // 商户开通币种 Model
	GroupModel     model.TMerchantGroupModel     // 商户分组 Model
	GroupRelModel  model.TMerchantGroupRelModel  // 商户-分组关联 Model
	UserModel          model.TMerchantUserModel           // 商户后台子账号 Model
	KybModel           model.TMerchantKybModel            // 商户 KYB 合规资质 Model
	TemplateModel      model.TMerchantConfigTemplateModel // 商户配置模板 Model
	BatchTaskModel     model.TMerchantBatchTaskModel      // 商户批量修改任务主表 Model
	BatchTaskItemModel model.TMerchantBatchTaskItemModel  // 商户批量修改任务明细 Model
	LoginLogModel      model.TLogMerchantLoginModel       // 商户门户登录审计日志 Model
	StatusLogModel     model.TMerchantStatusLogModel      // 商户状态变更审计日志 Model
	OutboxModel        model.TOutboxEventModel            // 本地事务消息表 Model
	EndUserModel       model.TMerchantEndUserModel        // 商户终端用户主档案 Model（商户用户号 -> 平台统一号 EU）
}

// NewServiceContext 初始化 trade_merchant 数据库连接及商户域全部依赖。
func NewServiceContext(c config.Config) *ServiceContext {
	conn := sqlx.NewMysql(c.DB.DataSource)
	gen, err := idgen.NewServiceGenerator(1, c.Mode)
	if err != nil {
		panic(err)
	}
	return &ServiceContext{
		Config:             c,
		DB:                 conn,
		IDGen:              gen,
		MerchantModel:      model.NewTMerchantModel(conn, c.Cache),
		AppModel:           model.NewTMerchantAppModel(conn, c.Cache),
		ReferrerModel:      model.NewTMerchantReferrerModel(conn, c.Cache),
		CurrencyModel:      model.NewTMerchantCurrencyModel(conn, c.Cache),
		GroupModel:         model.NewTMerchantGroupModel(conn, c.Cache),
		GroupRelModel:      model.NewTMerchantGroupRelModel(conn, c.Cache),
		UserModel:          model.NewTMerchantUserModel(conn, c.Cache),
		KybModel:           model.NewTMerchantKybModel(conn, c.Cache),
		TemplateModel:      model.NewTMerchantConfigTemplateModel(conn, c.Cache),
		BatchTaskModel:     model.NewTMerchantBatchTaskModel(conn, c.Cache),
		BatchTaskItemModel: model.NewTMerchantBatchTaskItemModel(conn, c.Cache),
		LoginLogModel:      model.NewTLogMerchantLoginModel(conn, c.Cache),
		StatusLogModel:     model.NewTMerchantStatusLogModel(conn, c.Cache),
		OutboxModel:        model.NewTOutboxEventModel(conn, c.Cache),
		EndUserModel:       model.NewTMerchantEndUserModel(conn, c.Cache),
	}
}
