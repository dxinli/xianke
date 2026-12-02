// Package data 里的下游 clients：接入层不做业务判断，只聚合调用。
// client 是出站依赖（调下游 gRPC），所以放 data；server 只放入站传输。
package data

import (
	"context"
	"errors"
	"fmt"
	"time"

	v1 "github.com/dxinli/xianke/api/fulfillment/v1"
	"github.com/dxinli/xianke/app/interface/staff/internal/biz"
	"github.com/dxinli/xianke/app/interface/staff/internal/conf"
	"github.com/dxinli/xianke/pkg/scope"

	kerrors "github.com/go-kratos/kratos/v3/errors"
	kgrpc "github.com/go-kratos/kratos/v3/transport/grpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
)

// Clients 汇总接入层依赖的下游 gRPC client。
type Clients struct {
	fulfillment v1.StoreServiceClient
	conn        *grpc.ClientConn
}

// NewClients 建立到 fulfillment 的连接；endpoint 缺失直接启动失败（CFG）。
func NewClients(cfg *conf.Clients) (*Clients, func(), error) {
	if cfg == nil || cfg.Fulfillment == nil || cfg.Fulfillment.GetEndpoint() == "" {
		return nil, nil, errors.New("data: clients.fulfillment.endpoint 未配置")
	}
	conn, err := kgrpc.NewClient(context.Background(),
		kgrpc.WithEndpoint(cfg.Fulfillment.GetEndpoint()),
		kgrpc.WithTimeout(2*time.Second),
	)
	if err != nil {
		return nil, nil, fmt.Errorf("data: 连接 fulfillment: %w", err)
	}
	return &Clients{fulfillment: v1.NewStoreServiceClient(conn), conn: conn}, func() { _ = conn.Close() }, nil
}

// GetStore 调 fulfillment 查询门店；scope 通过 metadata 下推（ADR-0027）。
func (c *Clients) GetStore(ctx context.Context, sc scope.Scope, storeID string) (*biz.Store, error) {
	raw, err := sc.Marshal()
	if err != nil {
		return nil, fmt.Errorf("data: 序列化 scope: %w", err)
	}
	ctx = metadata.AppendToOutgoingContext(ctx,
		"x-scope", raw,
		"x-caller-service", "staff",
	)
	resp, err := c.fulfillment.GetStore(ctx, &v1.GetStoreRequest{StoreId: storeID})
	if err != nil {
		// 把 gRPC status 还原成 Kratos 错误，保证 reason/code 不被改写（API-err-05）。
		return nil, kerrors.FromError(err)
	}
	out := &biz.Store{
		StoreID:      resp.GetStore().GetStoreId(),
		CityID:       resp.GetStore().GetCityId(),
		Name:         resp.GetStore().GetName(),
		Status:       statusKey(resp.GetStore().GetStatus()),
		StatusReason: resp.GetStore().GetStatusReason(),
	}
	if ts := resp.GetStore().GetExpectedResumeAt(); ts != nil {
		t := ts.AsTime()
		out.ExpectedResumeAt = &t
	}
	return out, nil
}

func statusKey(s v1.StoreBusinessStatus) string {
	switch s {
	case v1.StoreBusinessStatus_STORE_BUSINESS_STATUS_OPEN:
		return "open"
	case v1.StoreBusinessStatus_STORE_BUSINESS_STATUS_RESTING:
		return "resting"
	case v1.StoreBusinessStatus_STORE_BUSINESS_STATUS_PAUSED:
		return "paused"
	case v1.StoreBusinessStatus_STORE_BUSINESS_STATUS_CLOSED:
		return "closed"
	default:
		return ""
	}
}
