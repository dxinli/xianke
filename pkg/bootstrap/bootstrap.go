// Package bootstrap 是骨架期的通用启动机制：读 server 段配置、起 HTTP/gRPC、暴露 /healthz。
// 只做机制，不含业务；各服务的业务装配在 app/<svc>/internal 里。
package bootstrap

import (
	"log/slog"
	nethttp "net/http"

	"github.com/go-kratos/kratos/v3"
	"github.com/go-kratos/kratos/v3/config"
	"github.com/go-kratos/kratos/v3/config/file"
	"github.com/go-kratos/kratos/v3/transport"
	"github.com/go-kratos/kratos/v3/transport/grpc"
	"github.com/go-kratos/kratos/v3/transport/http"
)

// ServerConfig 只承载骨架期需要的 server 段；业务配置由各服务自己扩。
type ServerConfig struct {
	Server struct {
		HTTP struct {
			Network string `json:"network"`
			Addr    string `json:"addr"`
		} `json:"http"`
		GRPC struct {
			Network string `json:"network"`
			Addr    string `json:"addr"`
		} `json:"grpc"`
	} `json:"server"`
}

// LoadServerConfig 从配置文件读 server 段。
func LoadServerConfig(path string) (*ServerConfig, error) {
	c := config.New(config.WithSource(file.NewSource(path)))
	defer func() { _ = c.Close() }()
	if err := c.Load(); err != nil {
		return nil, err
	}
	var sc ServerConfig
	if err := c.Scan(&sc); err != nil {
		return nil, err
	}
	return &sc, nil
}

// Run 起一个只有健康检查的服务骨架，阻塞到收到退出信号。
// grpcAddr 为空时只起 HTTP（接入层就是这种形态）。
func Run(name string, sc *ServerConfig, logger *slog.Logger) error {
	httpSrv := http.NewServer(
		http.Address(sc.Server.HTTP.Addr),
		http.Network(sc.Server.HTTP.Network),
	)
	// Kratos v3 的 HTTP 传输直接吃标准库 Handler，不再有 Router 类型。
	httpSrv.HandleFunc("/healthz", func(w nethttp.ResponseWriter, _ *nethttp.Request) {
		w.WriteHeader(nethttp.StatusOK)
		_, _ = w.Write([]byte(name + " ok"))
	})

	servers := []transport.Server{httpSrv}
	if sc.Server.GRPC.Addr != "" {
		grpcSrv := grpc.NewServer(
			grpc.Address(sc.Server.GRPC.Addr),
			grpc.Network(sc.Server.GRPC.Network),
		)
		servers = append(servers, grpcSrv)
	}

	app := kratos.New(
		kratos.Name(name),
		kratos.Logger(logger),
		kratos.Server(servers...),
	)
	return app.Run()
}
