// Package server 把生成的 RPC 绑到 HTTP/gRPC 传输上，不做业务判断。
package server

import (
	v1 "github.com/dxinli/xianke/api/platform/v1"
	"github.com/dxinli/xianke/app/service/platform/internal/conf"
	"github.com/dxinli/xianke/app/service/platform/internal/service"

	"github.com/dxinli/xianke/pkg/validation"
	"github.com/go-kratos/kratos/v3/transport/grpc"
)

// NewGRPCServer 注册生成的 gRPC 实现。
func NewGRPCServer(c *conf.ServerGRPC, svc *service.PlatformService) *grpc.Server {
	timeout, err := c.GRPCTimeout()
	if err != nil {
		panic(err)
	}
	srv := grpc.NewServer(
		grpc.Address(c.Address),
		grpc.Network(c.Network),
		grpc.Timeout(timeout),
		grpc.Middleware(
			validation.Middleware(),
		),
	)
	v1.RegisterPlatformServer(srv, svc)
	return srv
}
