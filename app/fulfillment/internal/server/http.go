// Package server 把生成的 RPC 绑到传输上，不做业务判断。
package server

import (
	v1 "github.com/dxinli/xianke/api/fulfillment/v1"
	"github.com/dxinli/xianke/app/fulfillment/internal/conf"
	"github.com/dxinli/xianke/app/fulfillment/internal/service"

	"github.com/go-kratos/kratos/v3/transport/http"
)

// NewHTTPServer 注册生成的 HTTP handler。
func NewHTTPServer(c *conf.ServerHTTP, svc *service.FulfillmentService) *http.Server {
	timeout, err := c.HTTPTimeout()
	if err != nil {
		panic(err) // 配置错误在 main 的 Validate 阶段已暴露；这里只是兜底。
	}
	srv := http.NewServer(
		http.Address(c.Address),
		http.Network(c.Network),
		http.Timeout(timeout),
	)
	v1.RegisterFulfillmentHTTPServer(srv, svc)
	return srv
}
