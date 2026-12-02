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

// InitializeApp 是组合根：只聚合各层 ProviderSet，新增构造器不用改这里。
// 配置由 main 按窄结构传入，避免把整棵 Bootstrap 传进各层。
func InitializeApp(httpCfg *conf.ServerHTTP, grpcCfg *conf.ServerGRPC, dataCfg *conf.Data, logger *slog.Logger) (*kratos.App, func(), error) {
	panic(wire.Build(
		biz.ProviderSet,
		data.ProviderSet,
		service.ProviderSet,
		server.ProviderSet,
		newApp,
	))
}
