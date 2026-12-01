//go:build wireinject
// +build wireinject

// Package wire 只放注入图；生成物 wire_gen.go 入库（ADR-0002）。
package wire

import (
	"log/slog"

	"github.com/google/wire"

	"github.com/dxinli/xianke/app/service/fulfillment/internal/biz"
	"github.com/dxinli/xianke/app/service/fulfillment/internal/conf"
	"github.com/dxinli/xianke/app/service/fulfillment/internal/server"
	"github.com/dxinli/xianke/app/service/fulfillment/internal/service"

	"github.com/go-kratos/kratos/v3"
)

func InitializeApp(c *conf.Bootstrap, logger *slog.Logger) (*kratos.App, func(), error) {
	// data.NewData 不在图里：骨架期 biz 还没有仓储端口，wire 会因「未使用 provider」失败。
	// 首个业务切片接入仓储时，在这里加 data.NewData 与 biz 的端口绑定。
	panic(wire.Build(
		provideServerHTTP,
		provideServerGRPC,
		biz.NewFulfillmentUsecase,
		service.NewFulfillmentService,
		server.NewHTTPServer,
		server.NewGRPCServer,
		newApp,
	))
}
