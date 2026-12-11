// Command ops 启动平台运维与全局配置域 RPC 服务（ops-rpc）。
package main

import (
	"flag"
	"fmt"

	"github.com/zeromicro/go-zero/core/conf"
	"github.com/zeromicro/go-zero/core/service"
	"github.com/zeromicro/go-zero/zrpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"

	"trade_go/app/ops/rpc/internal/config"
	"trade_go/app/ops/rpc/internal/server"
	"trade_go/app/ops/rpc/internal/svc"
	"trade_go/app/ops/rpc/pb"
)

var configFile = flag.String("f", "etc/ops.yaml", "the config file")

func main() {
	flag.Parse()

	var c config.Config
	conf.MustLoad(*configFile, &c)
	ctx := svc.NewServiceContext(c)
	defer ctx.Close()

	s := zrpc.MustNewServer(c.RpcServerConf, func(grpcServer *grpc.Server) {
		pb.RegisterOpsServer(grpcServer, server.NewOpsServer(ctx))

		if c.Mode == service.DevMode || c.Mode == service.TestMode {
			reflection.Register(grpcServer)
		}
	})
	defer s.Stop()

	fmt.Printf("Starting rpc server at %s...\n", c.ListenOn)
	s.Start()
}
