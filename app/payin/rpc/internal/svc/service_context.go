// Package svc 组装 payin-rpc 所需的代收订单/日志/退款 Model 以及渠道和风控 RPC 客户端。
package svc

import (
	"github.com/zeromicro/go-zero/core/stores/sqlx"
	"github.com/zeromicro/go-zero/zrpc"

	"github.com/charliswen/trade_go/app/channel/rpc/channel"
	"github.com/charliswen/trade_go/app/payin/model"
	"github.com/charliswen/trade_go/app/payin/rpc/internal/config"
	"github.com/charliswen/trade_go/app/risk/rpc/risk"
	"github.com/charliswen/trade_go/pkg/idgen"
)

// ServiceContext 保存 payin-rpc 全局共享依赖。
type ServiceContext struct {
	Config        config.Config
	DB            sqlx.SqlConn
	IDGen         *idgen.Generator       // 代收单号生成器（节点 ID=4）
	OrderModel    model.TPayinOrderModel // 代收主订单 Model
	OrderLogModel model.TPayinOrderLogModel // 代收状态机操作流水 Model
	RefundModel   model.TPayinRefundModel   // 代收退款单 Model
	ChannelRpc    channel.Channel        // 渠道域 RPC 客户端
	RiskRpc       risk.Risk              // 风控域 RPC 客户端
}

// NewServiceContext 初始化 trade_payin 数据库连接与代收域依赖。
func NewServiceContext(c config.Config) *ServiceContext {
	conn := sqlx.NewMysql(c.DB.DataSource)
	gen, err := idgen.NewGenerator(4)
	if err != nil {
		panic(err)
	}
	return &ServiceContext{
		Config:        c,
		DB:            conn,
		IDGen:         gen,
		OrderModel:    model.NewTPayinOrderModel(conn, c.Cache),
		OrderLogModel: model.NewTPayinOrderLogModel(conn, c.Cache),
		RefundModel:   model.NewTPayinRefundModel(conn, c.Cache),
		ChannelRpc:    channel.NewChannel(zrpc.MustNewClient(c.ChannelRpc)),
		RiskRpc:       risk.NewRisk(zrpc.MustNewClient(c.RiskRpc)),
	}
}
