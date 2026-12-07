// Package main 是对外商户 OpenAPI 交易网关（gateway）的入口程序。
// 承接商户侧代收/代付下单与查单请求，完成商户验签、IP 白名单校验与限流后转发至核心交易 RPC 服务。
package main

import (
	"flag"
	"fmt"

	"github.com/zeromicro/go-zero/core/conf"
	"github.com/zeromicro/go-zero/rest"

	"trade_go/app/gateway/internal/config"
	"trade_go/app/gateway/internal/handler"
	"trade_go/app/gateway/internal/svc"
)

var configFile = flag.String("f", "app/gateway/etc/gateway.yaml", "the config file")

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
