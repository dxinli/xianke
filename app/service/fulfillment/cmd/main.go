// fulfillment 服务入口（S0 骨架：可起可停 + /healthz，业务尚未接入）。
package main

import (
	"flag"
	"log/slog"
	"os"

	"github.com/dxinli/xianke/app/service/fulfillment/internal/conf"
	"github.com/dxinli/xianke/app/service/fulfillment/internal/wire"

	"github.com/go-kratos/kratos/v3/config"
	"github.com/go-kratos/kratos/v3/config/file"
)

func main() {
	var confPath string
	flag.StringVar(&confPath, "conf", "configs/config.yaml", "启动配置文件路径")
	flag.Parse()

	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	logger = logger.With("service", "fulfillment")
	slog.SetDefault(logger)

	// 只从文件读结构；密钥类值必须由环境变量注入（见 applyEnv）。
	c := config.New(config.WithSource(file.NewSource(confPath)))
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
	applyEnv(&bc)
	if err := bc.Validate(); err != nil {
		logger.Error("配置校验失败", "err", err)
		os.Exit(1)
	}

	app, cleanup, err := wire.InitializeApp(&bc, logger)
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

// applyEnv 注入只能来自环境的启动配置。
// 为什么不用 kratos 的 env source：它把环境变量名当作扁平 key（按 "." 切分），
// 无法映射到嵌套配置；所以秘密项在这里显式覆盖，其余仍由文件决定。
func applyEnv(bc *conf.Bootstrap) {
	if v, ok := os.LookupEnv("XIANKE_DATA_DATABASE_SOURCE"); ok && v != "" && bc.Data != nil && bc.Data.Database != nil {
		bc.Data.Database.Source = v
	}
	_ = bc
}
