// Package svc 组装 notify-rpc 所需的商户正式 Webhook 投递任务、投递日志与授权模拟回调审计 Model。
package svc

import (
	"github.com/zeromicro/go-zero/core/stores/sqlx"

	"github.com/charliswen/trade_go/app/notify/model"
	"github.com/charliswen/trade_go/app/notify/rpc/internal/config"
	"github.com/charliswen/trade_go/pkg/idgen"
)

// ServiceContext 保存 notify-rpc 全局共享依赖。
type ServiceContext struct {
	Config           config.Config
	DB               sqlx.SqlConn
	IDGen            *idgen.Generator              // 通知任务与模拟回调单号生成器（节点 ID=7）
	WebhookTaskModel model.TNotifyWebhookTaskModel // 商户 Webhook 异步重试任务 Model
	WebhookLogModel  model.TNotifyWebhookLogModel  // 每次投递的 HTTP 响应流水 Model
	MockLogModel     model.TNotifyMockLogModel     // 授权测试模拟回调审计日志 Model
}

// NewServiceContext 初始化 trade_notify 数据库连接与通知域依赖。
func NewServiceContext(c config.Config) *ServiceContext {
	conn := sqlx.NewMysql(c.DB.DataSource)
	gen, err := idgen.NewGenerator(7)
	if err != nil {
		panic(err)
	}
	return &ServiceContext{
		Config:           c,
		DB:               conn,
		IDGen:            gen,
		WebhookTaskModel: model.NewTNotifyWebhookTaskModel(conn, c.Cache),
		WebhookLogModel:  model.NewTNotifyWebhookLogModel(conn, c.Cache),
		MockLogModel:     model.NewTNotifyMockLogModel(conn, c.Cache),
	}
}
