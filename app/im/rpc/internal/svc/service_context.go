// Package svc 组装 im-rpc 所需的机器人/群配置/模板/投递任务/指令审计 Model 及业务 RPC 客户端。
package svc

import (
	"github.com/zeromicro/go-zero/core/stores/sqlx"
	"github.com/zeromicro/go-zero/zrpc"

	"github.com/charliswen/trade_go/app/im/model"
	"github.com/charliswen/trade_go/app/im/rpc/internal/config"
	"github.com/charliswen/trade_go/app/ledger/rpc/ledger"
	"github.com/charliswen/trade_go/app/payin/rpc/payin"
	"github.com/charliswen/trade_go/app/payout/rpc/payout"
	"github.com/charliswen/trade_go/pkg/idgen"
)

// ServiceContext 保存 im-rpc 全局共享依赖。
type ServiceContext struct {
	Config           config.Config
	DB               sqlx.SqlConn
	IDGen            *idgen.Generator          // IM 消息与指令单号生成器（节点 ID=8）
	BotModel         model.TImBotModel         // Telegram/Lark/Slack 机器人凭证 Model
	GroupModel       model.TImGroupModel       // 运营告警群/商户服务群配置 Model
	TemplateModel    model.TImTemplateModel    // 多语言消息与卡片模板 Model
	MessageTaskModel model.TImMessageTaskModel // 异步消息发送任务 Model
	CommandLogModel  model.TImCommandLogModel  // 群指令与审批审计日志 Model
	LedgerRpc        ledger.Ledger
	PayinRpc         payin.Payin
	PayoutRpc        payout.Payout
}

// NewServiceContext 初始化 trade_im 数据库连接与 IM 域依赖。
func NewServiceContext(c config.Config) *ServiceContext {
	conn := sqlx.NewMysql(c.DB.DataSource)
	gen, err := idgen.NewGenerator(8)
	if err != nil {
		panic(err)
	}
	return &ServiceContext{
		Config:           c,
		DB:               conn,
		IDGen:            gen,
		BotModel:         model.NewTImBotModel(conn, c.Cache),
		GroupModel:       model.NewTImGroupModel(conn, c.Cache),
		TemplateModel:    model.NewTImTemplateModel(conn, c.Cache),
		MessageTaskModel: model.NewTImMessageTaskModel(conn, c.Cache),
		CommandLogModel:  model.NewTImCommandLogModel(conn, c.Cache),
		LedgerRpc:        ledger.NewLedger(zrpc.MustNewClient(c.LedgerRpc)),
		PayinRpc:         payin.NewPayin(zrpc.MustNewClient(c.PayinRpc)),
		PayoutRpc:        payout.NewPayout(zrpc.MustNewClient(c.PayoutRpc)),
	}
}
