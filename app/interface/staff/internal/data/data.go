package data

import (
	"github.com/google/wire"

	"github.com/dxinli/xianke/app/interface/staff/internal/biz"
)

// ProviderSet 登记下游 client 与 biz 端口绑定；出站依赖只经 data。
var ProviderSet = wire.NewSet(
	NewClients,
	wire.Bind(new(biz.StoreReader), new(*Clients)),
)
