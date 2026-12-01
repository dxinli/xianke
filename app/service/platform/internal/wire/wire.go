//go:build wireinject
// +build wireinject

// Package wire 只放注入图；生成物 wire_gen.go 入库（ADR-0002）。
package wire

import (
	"log/slog"

	"github.com/google/wire"

	"github.com/dxinli/xianke/app/service/platform/internal/biz"
	"github.com/dxinli/xianke/app/service/platform/internal/conf"
	"github.com/dxinli/xianke/app/service/platform/internal/data"
	"github.com/dxinli/xianke/app/service/platform/internal/server"
	"github.com/dxinli/xianke/app/service/platform/internal/service"

	"github.com/go-kratos/kratos/v3"
)

func InitializeApp(c *conf.Bootstrap, logger *slog.Logger) (*kratos.App, func(), error) {
	panic(wire.Build(
		provideData,
		provideServerHTTP,
		provideServerGRPC,
		data.NewData,
		data.NewPingRepo,
		wire.Bind(new(biz.PingRepo), new(*data.PingRepo)),
		wire.Bind(new(biz.TxManager), new(*data.Data)),
		biz.NewPingUsecase,
		service.NewPlatformService,
		server.NewHTTPServer,
		server.NewGRPCServer,
		newApp,
	))
}
