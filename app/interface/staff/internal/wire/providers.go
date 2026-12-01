package wire

import "github.com/dxinli/xianke/app/interface/staff/internal/conf"

// 把 Bootstrap 拆成各层要的窄结构，避免把整棵配置树传下去。

func provideServerHTTP(b *conf.Bootstrap) *conf.ServerHTTP { return b.Server.GetHttp() }
