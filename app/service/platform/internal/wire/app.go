// Package wire 只放装配，不放逻辑。
package wire

import (
	"fmt"
	"log/slog"
	"os"

	"github.com/dxinli/xianke/app/service/platform/internal/conf"

	"github.com/go-kratos/kratos/v3"
	kgrpc "github.com/go-kratos/kratos/v3/transport/grpc"
	khttp "github.com/go-kratos/kratos/v3/transport/http"
)

// Version 由构建时注入（-ldflags），本地默认 dev。
var Version = "dev"

// newApp 组装进程：HTTP + gRPC 两个 server 同生共死。
func newApp(_ *conf.Bootstrap, logger *slog.Logger, hs *khttp.Server, gs *kgrpc.Server) *kratos.App {
	host, _ := os.Hostname()
	return kratos.New(
		kratos.ID(fmt.Sprintf("%s-%d", host, os.Getpid())),
		kratos.Name("platform"),
		kratos.Version(Version),
		kratos.Logger(logger),
		kratos.Server(hs, gs),
	)
}
