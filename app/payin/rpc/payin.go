package main

import (
	"context"
	"flag"
	"fmt"
	"time"

	"trade_go/app/payin/rpc/internal/config"
	"trade_go/app/payin/rpc/internal/logic"
	"trade_go/app/payin/rpc/internal/server"
	"trade_go/app/payin/rpc/internal/svc"
	"trade_go/app/payin/rpc/pb"
	"trade_go/pkg/outbox"

	"github.com/zeromicro/go-zero/core/conf"
	"github.com/zeromicro/go-zero/core/service"
	"github.com/zeromicro/go-zero/zrpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"
)

var configFile = flag.String("f", "etc/payin.yaml", "the config file")

func main() {
	flag.Parse()

	var c config.Config
	conf.MustLoad(*configFile, &c)
	svcCtx := svc.NewServiceContext(c)

	bgCtx, bgCancel := context.WithCancel(context.Background())
	defer bgCancel()

	stopMaint := logic.StartPayinMaintenanceLoop(
		bgCtx, svcCtx,
		time.Duration(c.Maintenance.IntervalSeconds)*time.Second,
		c.Maintenance.BatchSize,
	)
	defer stopMaint()

	stopOutbox := outbox.StartServiceRelay(bgCtx, "payin_rpc", svcCtx.DB, c.Cache, outbox.ServiceRelayOptions{
		Enabled:      c.OutboxRelay.Enabled,
		PollInterval: time.Duration(c.OutboxRelay.PollIntervalSeconds) * time.Second,
		BatchSize:    c.OutboxRelay.BatchSize,
		StreamPrefix: c.OutboxRelay.StreamPrefix,
	})
	defer stopOutbox()

	s := zrpc.MustNewServer(c.RpcServerConf, func(grpcServer *grpc.Server) {
		pb.RegisterPayinServer(grpcServer, server.NewPayinServer(svcCtx))

		if c.Mode == service.DevMode || c.Mode == service.TestMode {
			reflection.Register(grpcServer)
		}
	})
	defer s.Stop()

	fmt.Printf("Starting rpc server at %s...\n", c.ListenOn)
	s.Start()
}
