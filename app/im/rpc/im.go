package main

import (
	"context"
	"flag"
	"fmt"
	"time"

	"trade_go/app/im/rpc/internal/config"
	"trade_go/app/im/rpc/internal/logic"
	"trade_go/app/im/rpc/internal/server"
	"trade_go/app/im/rpc/internal/svc"
	"trade_go/app/im/rpc/pb"
	"trade_go/pkg/outbox"

	"github.com/zeromicro/go-zero/core/conf"
	"github.com/zeromicro/go-zero/core/service"
	"github.com/zeromicro/go-zero/zrpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"
)

var configFile = flag.String("f", "etc/im.yaml", "the config file")

func main() {
	flag.Parse()

	var c config.Config
	conf.MustLoad(*configFile, &c)
	svcCtx := svc.NewServiceContext(c)

	bgCtx, bgCancel := context.WithCancel(context.Background())
	defer bgCancel()

	stopRetry := logic.StartIMRetryLoop(
		bgCtx, svcCtx,
		time.Duration(c.RetryWorker.IntervalSeconds)*time.Second,
		c.RetryWorker.BatchSize,
		c.RetryWorker.MaxRetryCount,
	)
	defer stopRetry()

	stopOutbox := outbox.StartServiceRelay(bgCtx, "im_rpc", svcCtx.DB, c.Cache, outbox.ServiceRelayOptions{
		Enabled:      c.OutboxRelay.Enabled,
		PollInterval: time.Duration(c.OutboxRelay.PollIntervalSeconds) * time.Second,
		BatchSize:    c.OutboxRelay.BatchSize,
		StreamPrefix: c.OutboxRelay.StreamPrefix,
	})
	defer stopOutbox()

	s := zrpc.MustNewServer(c.RpcServerConf, func(grpcServer *grpc.Server) {
		pb.RegisterImServer(grpcServer, server.NewImServer(svcCtx))

		if c.Mode == service.DevMode || c.Mode == service.TestMode {
			reflection.Register(grpcServer)
		}
	})
	defer s.Stop()

	fmt.Printf("Starting rpc server at %s...\n", c.ListenOn)
	s.Start()
}
