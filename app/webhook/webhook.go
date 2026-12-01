// Package main 是公网回调接收边缘服务（webhook）的入口程序。
// 统一承接上游支付渠道（PSP）的异步通知以及 Telegram/Lark/Slack 机器人入站事件，
// 仅负责安全透传与回执返回，严禁在边缘层直接改写订单状态或账务余额。
package main

import (
	"flag"
	"fmt"

	"github.com/zeromicro/go-zero/core/conf"
	"github.com/zeromicro/go-zero/rest"

	"github.com/charliswen/trade_go/app/webhook/internal/config"
	"github.com/charliswen/trade_go/app/webhook/internal/handler"
	"github.com/charliswen/trade_go/app/webhook/internal/svc"
)

var configFile = flag.String("f", "app/webhook/etc/webhook.yaml", "the config file")

func main() {
	flag.Parse()

	var c config.Config
	conf.MustLoad(*configFile, &c)

	server := rest.MustNewServer(c.RestConf)
	defer server.Stop()

	ctx := svc.NewServiceContext(c)
	handler.RegisterHandlers(server, ctx)

	fmt.Printf("Starting %s at %s:%d...\n", c.Name, c.Host, c.Port)
	server.Start()
}
