// Package main 是收单运营管理后台聚合服务（admin_api）的入口程序。
// 本服务部署在内网，接收 platform_admin 统一入口网关签名转发的 /acquisition-api/* 请求，
// 完成鉴权与权限码校验后聚合调用后端 9 个领域 gRPC 微服务；
// 同时支持通过 --sync-permissions 标志将 48 个 acquiring.* 权限码幂等同步至 platform_admin。
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/zeromicro/go-zero/core/conf"
	"github.com/zeromicro/go-zero/rest"

	"github.com/charliswen/trade_go/app/admin_api/config"
	"github.com/charliswen/trade_go/app/admin_api/handler"
	"github.com/charliswen/trade_go/app/admin_api/perm"
	"github.com/charliswen/trade_go/app/admin_api/svc"
)

var (
	configFile      = flag.String("f", "app/admin_api/etc/admin_api.yaml", "the config file")
	syncPermissions = flag.Bool("sync-permissions", false, "sync acquiring.* permission catalog to platform_admin and exit")
)

func main() {
	flag.Parse()

	var c config.Config
	conf.MustLoad(*configFile, &c)

	ctx := svc.NewServiceContext(c)

	// 命令行模式：将收单权限码清单同步至 platform_admin 后直接退出，适用于发版流水线或手动初始化
	if *syncPermissions {
		if ctx.PlatformClient == nil {
			fmt.Fprintln(os.Stderr, "PlatformInternal is disabled; enable PlatformInternal.Enabled and BaseURL to sync permissions")
			os.Exit(1)
		}
		reqCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		idemKey := fmt.Sprintf("perm-sync-acquiring-%d", time.Now().UTC().Unix())
		if err := ctx.PlatformClient.SyncPermissions(reqCtx, idemKey, perm.Catalog); err != nil {
			fmt.Fprintf(os.Stderr, "sync permissions failed: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("Synced %d acquiring.* permissions to platform_admin successfully.\n", len(perm.Catalog))
		return
	}

	server := rest.MustNewServer(c.RestConf)
	defer server.Stop()

	// 注册并强校验所有声明式路由与权限绑定
	handler.RegisterHandlers(server, ctx)

	fmt.Printf("Starting %s at %s:%d...\n", c.Name, c.Host, c.Port)
	server.Start()
}
