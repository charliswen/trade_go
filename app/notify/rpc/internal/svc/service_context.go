// Package svc 组装 notify-rpc 所需的商户正式 Webhook 投递任务、投递日志、授权模拟回调审计 Model 与 HTTP 投递器。
package svc

import (
	"time"

	"github.com/zeromicro/go-zero/core/stores/sqlx"

	"trade_go/app/notify/dispatcher"
	"trade_go/app/notify/model"
	"trade_go/app/notify/rpc/internal/config"
	"trade_go/pkg/idgen"
)

// ServiceContext 保存 notify-rpc 全局共享依赖。
type ServiceContext struct {
	Config           config.Config
	DB               sqlx.SqlConn
	IDGen            *idgen.Generator              // 通知任务与模拟回调单号生成器（节点 ID=7）
	Dispatcher       *dispatcher.HTTPDispatcher    // 商户异步回调 HTTP 签名投递器
	WebhookTaskModel model.TNotifyWebhookTaskModel // 商户 Webhook 异步重试任务 Model
	WebhookLogModel  model.TNotifyWebhookLogModel  // 每次投递的 HTTP 响应流水 Model
	MockLogModel     model.TNotifyMockLogModel     // 授权测试模拟回调审计日志 Model
}

// NewServiceContext 初始化 trade_notify 数据库连接、HTTP 投递器与通知域依赖。
func NewServiceContext(c config.Config) *ServiceContext {
	conn := sqlx.NewMysql(c.DB.DataSource)
	gen, err := idgen.NewGenerator(7)
	if err != nil {
		panic(err)
	}
	timeout := time.Duration(c.Webhook.HTTPTimeoutMs) * time.Millisecond
	if timeout <= 0 {
		timeout = 8 * time.Second
	}
	return &ServiceContext{
		Config:           c,
		DB:               conn,
		IDGen:            gen,
		Dispatcher:       dispatcher.NewHTTPDispatcher(timeout),
		WebhookTaskModel: model.NewTNotifyWebhookTaskModel(conn, c.Cache),
		WebhookLogModel:  model.NewTNotifyWebhookLogModel(conn, c.Cache),
		MockLogModel:     model.NewTNotifyMockLogModel(conn, c.Cache),
	}
}
