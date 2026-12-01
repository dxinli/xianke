//go:build wireinject
// +build wireinject

// Package wire 只放注入图；生成物 wire_gen.go 入库（ADR-0002）。
package wire

import (
	"log/slog"

	"github.com/google/wire"

	"github.com/dxinli/xianke/app/interface/staff/internal/biz"
	"github.com/dxinli/xianke/app/interface/staff/internal/conf"
	"github.com/dxinli/xianke/app/interface/staff/internal/data"
	"github.com/dxinli/xianke/app/interface/staff/internal/server"
	"github.com/dxinli/xianke/app/interface/staff/internal/service"

	"github.com/go-kratos/kratos/v3"
)

func InitializeApp(c *conf.Bootstrap, logger *slog.Logger) (*kratos.App, func(), error) {
	panic(wire.Build(
		provideServerHTTP,
		provideClients,
		data.NewClients,
		wire.Bind(new(biz.StoreReader), new(*data.Clients)),
		biz.NewStaffUsecase,
		biz.NewStoreUsecase,
		service.NewStaffService,
		service.NewStoreService,
		server.NewHTTPServer,
		newApp,
	))
}
