// Package svc 组装 channel-rpc 所需的数据库连接、上游适配器注册表及核心数据表 Model。
package svc

import (
	"github.com/zeromicro/go-zero/core/stores/sqlx"

	"github.com/charliswen/trade_go/app/channel/adapter"
	"github.com/charliswen/trade_go/app/channel/adapter/mock"
	"github.com/charliswen/trade_go/app/channel/model"
	"github.com/charliswen/trade_go/app/channel/rpc/internal/config"
)

// ServiceContext 保存 channel-rpc 全局共享依赖。
type ServiceContext struct {
	Config         config.Config
	DB             sqlx.SqlConn
	Adapters       *adapter.Registry          // 上游 PSP 适配器注册表
	ChannelModel   model.TChannelModel        // 通道主表 Model
	AccountModel   model.TChannelAccountModel // 通道子商户 MID Model
	CurrencyModel  model.TCurrencyModel       // 币种字典 Model
	MethodModel    model.TPaymentMethodModel  // 支付方式字典 Model
	PayinLogModel  model.TChannelPayinLogModel  // 代收通道报文与耗时日志 Model
	PayoutLogModel model.TChannelPayoutLogModel // 代付通道报文与耗时日志 Model
}

// NewServiceContext 初始化 trade_channel 数据库连接并注册所有可用的上游渠道适配器。
func NewServiceContext(c config.Config) *ServiceContext {
	conn := sqlx.NewMysql(c.DB.DataSource)
	reg := adapter.NewRegistry()
	// 注册默认模拟适配器，新接入真实 PSP 适配器时在此统一注册
	if err := reg.Register(mock.New()); err != nil {
		panic(err)
	}

	return &ServiceContext{
		Config:         c,
		DB:             conn,
		Adapters:       reg,
		ChannelModel:   model.NewTChannelModel(conn, c.Cache),
		AccountModel:   model.NewTChannelAccountModel(conn, c.Cache),
		CurrencyModel:  model.NewTCurrencyModel(conn, c.Cache),
		MethodModel:    model.NewTPaymentMethodModel(conn, c.Cache),
		PayinLogModel:  model.NewTChannelPayinLogModel(conn, c.Cache),
		PayoutLogModel: model.NewTChannelPayoutLogModel(conn, c.Cache),
	}
}
