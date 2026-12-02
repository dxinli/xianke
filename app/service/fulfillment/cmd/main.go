// fulfillment 服务入口（S0 骨架：可起可停 + /healthz，业务尚未接入）。
package main

import (
	"flag"
	"log/slog"
	"os"

	"github.com/dxinli/xianke/app/service/fulfillment/internal/conf"
	"github.com/dxinli/xianke/app/service/fulfillment/internal/wire"

	"github.com/go-kratos/kratos/v3/config"
	"github.com/go-kratos/kratos/v3/config/env"
	"github.com/go-kratos/kratos/v3/config/file"
)

func main() {
	var confPath string
	flag.StringVar(&confPath, "conf", "configs/config.yaml", "启动配置文件路径")
	flag.Parse()

	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	logger = logger.With("service", "fulfillment")
	slog.SetDefault(logger)

	// 启动配置一次读完：文件提供结构与不敏感默认值，环境变量经 env source
	// 进入合并树，再由 config.yaml 的 ${KEY:default} 占位符落进嵌套字段。
	c := config.New(config.WithSource(
		file.NewSource(confPath),
		env.NewSource("XIANKE_"),
	))
	defer func() { _ = c.Close() }()

	if err := c.Load(); err != nil {
		logger.Error("读取配置失败", "err", err)
		os.Exit(1)
	}
	var bc conf.Bootstrap
	if err := c.Scan(&bc); err != nil {
		logger.Error("解析配置失败", "err", err)
		os.Exit(1)
	}
	if err := bc.Validate(); err != nil {
		logger.Error("配置校验失败", "err", err)
		os.Exit(1)
	}

	// 组合根只接收各层要的窄配置结构，配置树不进业务层。
	app, cleanup, err := wire.InitializeApp(bc.Server.GetHttp(), bc.Server.GetGrpc(), bc.GetData(), logger)
	if err != nil {
		logger.Error("装配失败", "err", err)
		os.Exit(1)
	}
	defer cleanup()

	if err := app.Run(); err != nil {
		logger.Error("运行退出", "err", err)
		os.Exit(1)
	}
}
