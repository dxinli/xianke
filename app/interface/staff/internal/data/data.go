package data

import (
	"errors"

	"github.com/google/wire"

	"github.com/dxinli/xianke/app/interface/staff/internal/biz"
	"github.com/dxinli/xianke/app/interface/staff/internal/conf"
)

// Data 汇总接入层依赖的下游 client。
//
// 一个下游一个文件（store.go、后续的 queue.go…），每个下游各自持有一条
// gRPC 连接；Data 只负责按依赖顺序组装和统一关闭，生命周期跟进程一致。
// 与 service 侧 Data 持有 pgxpool/仓储的形态对齐。
type Data struct {
	Store *Store
}

// NewData 建立全部下游连接；任一下游失败时直接返回错误，
// 由调用方在装配失败时退出进程，不会留下需要回收的半开连接。
func NewData(cfg *conf.Clients) (*Data, func(), error) {
	if cfg == nil {
		return nil, nil, errors.New("data: clients 未配置")
	}

	store, err := newStore(cfg.Fulfillment)
	if err != nil {
		return nil, nil, err
	}

	d := &Data{Store: store}
	return d, d.Close, nil
}

// Close 关闭所有下游连接；新增下游时在这里补一行。
func (d *Data) Close() {
	if d == nil {
		return
	}
	if d.Store != nil {
		_ = d.Store.Close()
	}
}

// ProvideStore 把 Store 暴露给 wire，供 biz.StoreReader 绑定。
func ProvideStore(d *Data) *Store {
	return d.Store
}

// ProviderSet 登记下游 client 与 biz 端口绑定；出站依赖只经 data。
var ProviderSet = wire.NewSet(
	NewData,
	ProvideStore,
	wire.Bind(new(biz.StoreReader), new(*Store)),
)
