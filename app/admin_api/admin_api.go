// Package main 是收单运营管理后台聚合服务（admin_api）的入口程序。
// 本服务部署在内网，接收 platform_admin 统一入口网关签名转发的 /acquisition-api/* 请求，
// 完成鉴权与权限码校验后聚合调用后端 10 个领域 gRPC 微服务；
// 同时支持通过 --sync-permissions / --sync-menus 标志将收单权限码与侧边栏菜单幂等同步至 platform_admin。
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/zeromicro/go-zero/core/conf"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/rest"

	"trade_go/app/admin_api/config"
	"trade_go/app/admin_api/handler"
	"trade_go/app/admin_api/menu"
	"trade_go/app/admin_api/perm"
	"trade_go/app/admin_api/svc"
	"trade_go/pkg/platformclient"
)

var (
	configFile       = flag.String("f", "app/admin_api/etc/admin_api.yaml", "the config file")
	syncPermissions  = flag.Bool("sync-permissions", false, "sync acquiring.* permission catalog to platform_admin and exit")
	prunePermissions = flag.Bool("prune-permissions", false, "prune stale acquiring.* permissions missing from catalog when syncing")
	syncMenus        = flag.Bool("sync-menus", false, "sync acquiring.* sidebar menu groups to platform_admin and exit")
)

func main() {
	flag.Parse()

	var c config.Config
	conf.MustLoad(*configFile, &c)

	ctx := svc.NewServiceContext(c)

	// 命令行模式：支持单独或组合将收单权限码与侧边栏菜单目录同步至 platform_admin 后直接退出，适用于发版流水线或手动初始化
	if *syncPermissions || *syncMenus {
		if ctx.PlatformClient == nil {
			fmt.Fprintln(os.Stderr, "PlatformInternal is disabled; enable PlatformInternal.Enabled and BaseURL to sync metadata")
			os.Exit(1)
		}
		if *syncPermissions {
			reqCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			idemKey := fmt.Sprintf("perm-sync-acquiring-%d", time.Now().UTC().Unix())
			res, err := ctx.PlatformClient.SyncPermissionsWithOptions(reqCtx, idemKey, perm.Catalog, *prunePermissions)
			cancel()
			if err != nil {
				fmt.Fprintf(os.Stderr, "sync permissions failed: %v\n", err)
				os.Exit(1)
			}
			fmt.Printf("Synced %d acquiring.* permissions (pruned=%d) to platform_admin successfully.\n", res.Synced, res.Pruned)
		}
		if *syncMenus {
			if err := menu.Validate(menu.Catalog); err != nil {
				fmt.Fprintf(os.Stderr, "validate menu catalog failed: %v\n", err)
				os.Exit(1)
			}
			reqCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			idemKey := fmt.Sprintf("menu-sync-acquiring-%d", time.Now().UTC().Unix())
			res, err := ctx.PlatformClient.SyncMenus(reqCtx, idemKey, menu.Catalog)
			cancel()
			if err != nil {
				fmt.Fprintf(os.Stderr, "sync menus failed: %v\n", err)
				os.Exit(1)
			}
			fmt.Printf("Synced %d acquiring menu groups (%d items) to platform_admin successfully.\n", res.SyncedGroups, res.SyncedItems)
		}
		return
	}

	server := rest.MustNewServer(c.RestConf)
	defer server.Stop()

	// 注册并强校验所有声明式路由与菜单目录
	handler.RegisterHandlers(server, ctx)

	// 服务启动后后台带指数退避自动同步权限与菜单目录（不阻塞 HTTP 监听，遇到 4xx 配置错误立即告警）
	bootstrapCtx, bootstrapCancel := context.WithCancel(context.Background())
	defer bootstrapCancel()
	if ctx.PlatformClient != nil {
		go func() {
			err := ctx.PlatformClient.SyncBootstrap(bootstrapCtx, platformclient.BootstrapSyncOptions{
				Permissions:             perm.Catalog,
				PruneMissingPermissions: false,
				Menus:                   menu.Catalog,
				SyncMenus:               true,
				OnRetry: func(step string, attempt int, retryErr error, nextWait time.Duration) {
					logx.Errorf("[bootstrap-sync] step=%s attempt=%d failed, retry in %s: %v", step, attempt, nextWait, retryErr)
				},
			})
			if err != nil {
				if bootstrapCtx.Err() == nil {
					logx.Errorf("[bootstrap-sync] aborted: %v", err)
				}
				return
			}
			logx.Infof("[bootstrap-sync] synced %d acquiring.* permissions and %d menu groups (%d items) to platform_admin",
				len(perm.Catalog), len(menu.Catalog), menu.CountItems(menu.Catalog))
		}()
	}

	fmt.Printf("Starting %s at %s:%d...\n", c.Name, c.Host, c.Port)
	server.Start()
}
