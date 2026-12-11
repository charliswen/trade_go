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
	"github.com/zeromicro/go-zero/rest"

	"trade_go/app/admin_api/config"
	"trade_go/app/admin_api/handler"
	"trade_go/app/admin_api/menu"
	"trade_go/app/admin_api/perm"
	"trade_go/app/admin_api/svc"
)

var (
	configFile      = flag.String("f", "app/admin_api/etc/admin_api.yaml", "the config file")
	syncPermissions = flag.Bool("sync-permissions", false, "sync acquiring.* permission catalog to platform_admin and exit")
	syncMenus       = flag.Bool("sync-menus", false, "sync acquiring.menu.* sidebar menu catalog to platform_admin and exit")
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
			err := ctx.PlatformClient.SyncPermissions(reqCtx, idemKey, perm.Catalog)
			cancel()
			if err != nil {
				fmt.Fprintf(os.Stderr, "sync permissions failed: %v\n", err)
				os.Exit(1)
			}
			fmt.Printf("Synced %d acquiring.* permissions to platform_admin successfully.\n", len(perm.Catalog))
		}
		if *syncMenus {
			if err := menu.Validate(menu.Catalog); err != nil {
				fmt.Fprintf(os.Stderr, "validate menu catalog failed: %v\n", err)
				os.Exit(1)
			}
			reqCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			idemKey := fmt.Sprintf("menu-sync-acquiring-%d", time.Now().UTC().Unix())
			err := ctx.PlatformClient.SyncMenus(reqCtx, idemKey, menu.Catalog)
			cancel()
			if err != nil {
				fmt.Fprintf(os.Stderr, "sync menus failed: %v\n", err)
				os.Exit(1)
			}
			fmt.Printf("Synced %d acquiring.menu.* entries to platform_admin successfully.\n", len(menu.Catalog))
		}
		return
	}

	server := rest.MustNewServer(c.RestConf)
	defer server.Stop()

	// 注册并强校验所有声明式路由与权限绑定
	handler.RegisterHandlers(server, ctx)

	fmt.Printf("Starting %s at %s:%d...\n", c.Name, c.Host, c.Port)
	server.Start()
}
