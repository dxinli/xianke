//go:build wireinject
// +build wireinject

// Package wire 只放注入图；生成物 wire_gen.go 入库（ADR-0002）。
package wire

import (
	"log/slog"

	"github.com/google/wire"

	"github.com/dxinli/xianke/app/service/fulfillment/internal/biz"
	"github.com/dxinli/xianke/app/service/fulfillment/internal/conf"
	"github.com/dxinli/xianke/app/service/fulfillment/internal/data"
	"github.com/dxinli/xianke/app/service/fulfillment/internal/server"
	"github.com/dxinli/xianke/app/service/fulfillment/internal/service"

	"github.com/go-kratos/kratos/v3"
)

func InitializeApp(c *conf.Bootstrap, logger *slog.Logger) (*kratos.App, func(), error) {
	panic(wire.Build(
		provideServerHTTP,
		provideServerGRPC,
		provideData,
		data.NewData,
		data.NewStoreRepo,
		wire.Bind(new(biz.StoreRepo), new(*data.StoreRepo)),
		biz.NewFulfillmentUsecase,
		biz.NewStoreUsecase,
		service.NewFulfillmentService,
		service.NewStoreService,
		server.NewHTTPServer,
		server.NewGRPCServer,
		newApp,
	))
}
