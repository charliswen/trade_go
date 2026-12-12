// Command notify 启动商户回调通知域 RPC 服务（notify-rpc）及内置的阶梯重试扫描协程。
package main

import (
	"context"
	"flag"
	"fmt"
	"time"

	"github.com/zeromicro/go-zero/core/conf"
	"github.com/zeromicro/go-zero/core/service"
	"github.com/zeromicro/go-zero/zrpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"

	"trade_go/app/notify/rpc/internal/config"
	"trade_go/app/notify/rpc/internal/logic"
	"trade_go/app/notify/rpc/internal/server"
	"trade_go/app/notify/rpc/internal/svc"
	"trade_go/app/notify/rpc/pb"
	"trade_go/pkg/outbox"
)

var configFile = flag.String("f", "etc/notify.yaml", "the config file")

func main() {
	flag.Parse()

	var c config.Config
	conf.MustLoad(*configFile, &c)
	svcCtx := svc.NewServiceContext(c)

	retryCtx, cancelRetry := context.WithCancel(context.Background())
	defer cancelRetry()
	if c.Webhook.RetryIntervalSeconds > 0 {
		interval := time.Duration(c.Webhook.RetryIntervalSeconds) * time.Second
		batchSize := c.Webhook.RetryBatchSize
		// 分别调度商户投递和订单回写，原订单服务故障时不会阻塞回调投递。
		for _, run := range []func(context.Context){
			func(ctx context.Context) { logic.RunPayinRetryBatch(ctx, svcCtx, batchSize) },
			func(ctx context.Context) { logic.RunPayoutRetryBatch(ctx, svcCtx, batchSize) },
			func(ctx context.Context) { logic.RunNotifyStatusSyncBatch(ctx, svcCtx, 1, batchSize) },
			func(ctx context.Context) { logic.RunNotifyStatusSyncBatch(ctx, svcCtx, 2, batchSize) },
		} {
			go func() {
				ticker := time.NewTicker(interval)
				defer ticker.Stop()
				for {
					select {
					case <-retryCtx.Done():
						return
					case <-ticker.C:
						run(retryCtx)
					}
				}
			}()
		}
	}

	stopOutbox := outbox.StartServiceRelay(retryCtx, "notify_rpc", svcCtx.DB, c.Cache, outbox.ServiceRelayOptions{
		Enabled:      c.OutboxRelay.Enabled,
		PollInterval: time.Duration(c.OutboxRelay.PollIntervalSeconds) * time.Second,
		BatchSize:    c.OutboxRelay.BatchSize,
		StreamPrefix: c.OutboxRelay.StreamPrefix,
	})
	defer stopOutbox()
	// 停机前等待在途异步首推协程优雅完成
	defer svcCtx.AsyncWG.Wait()

	s := zrpc.MustNewServer(c.RpcServerConf, func(grpcServer *grpc.Server) {
		pb.RegisterNotifyServer(grpcServer, server.NewNotifyServer(svcCtx))

		if c.Mode == service.DevMode || c.Mode == service.TestMode {
			reflection.Register(grpcServer)
		}
	})
	defer s.Stop()

	fmt.Printf("Starting rpc server at %s...\n", c.ListenOn)
	s.Start()
}
