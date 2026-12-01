package wire

import "github.com/dxinli/xianke/app/service/platform/internal/conf"

// 把 Bootstrap 拆成各层要的窄结构，避免把整棵配置树传下去。

func provideData(b *conf.Bootstrap) *conf.Data { return b.Data }

func provideServerHTTP(b *conf.Bootstrap) *conf.ServerHTTP { return b.Server.HTTP }

func provideServerGRPC(b *conf.Bootstrap) *conf.ServerGRPC { return b.Server.GRPC }
