// Package main 是商户自助后台门户聚合服务（portal）的入口程序。
// 面向外部商户及商户子账号，提供自助登录（2FA/登录 IP 白名单）、订单查询、余额账单、提现申请与密钥配置等 BFF 接口。
package main

import (
	"flag"
	"fmt"

	"github.com/zeromicro/go-zero/core/conf"
	"github.com/zeromicro/go-zero/rest"

	"github.com/charliswen/trade_go/app/portal/internal/config"
	"github.com/charliswen/trade_go/app/portal/internal/handler"
	"github.com/charliswen/trade_go/app/portal/internal/svc"
)

var configFile = flag.String("f", "app/portal/etc/portal.yaml", "the config file")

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
