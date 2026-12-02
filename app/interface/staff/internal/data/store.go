// store.go 是 staff 对 fulfillment 门店服务这一个下游的 client。
//
// 接入层不做业务判断，只聚合调用。client 是出站依赖（调下游 gRPC），
// 所以放 data；server 只放入站传输。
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

// Store 是 fulfillment.StoreService 的下游 client，独占一条连接。
type Store struct {
	client v1.StoreServiceClient
	conn   *grpc.ClientConn
}

// newStore 建立到 fulfillment 的连接；endpoint 缺失直接启动失败（CFG）。
func newStore(cfg *conf.Fulfillment) (*Store, error) {
	if cfg == nil || cfg.GetEndpoint() == "" {
		return nil, errors.New("data: clients.fulfillment.endpoint 未配置")
	}
	conn, err := kgrpc.NewClient(context.Background(),
		kgrpc.WithEndpoint(cfg.GetEndpoint()),
		kgrpc.WithTimeout(2*time.Second),
	)
	if err != nil {
		return nil, fmt.Errorf("data: 连接 fulfillment: %w", err)
	}
	return &Store{client: v1.NewStoreServiceClient(conn), conn: conn}, nil
}

// Close 关闭本下游连接。
func (s *Store) Close() error {
	if s == nil || s.conn == nil {
		return nil
	}
	return s.conn.Close()
}

// GetStore 调 fulfillment 查询门店；scope 通过 metadata 下推（ADR-0027）。
func (s *Store) GetStore(ctx context.Context, sc scope.Scope, storeID string) (*biz.Store, error) {
	raw, err := sc.Marshal()
	if err != nil {
		return nil, fmt.Errorf("data: 序列化 scope: %w", err)
	}
	ctx = metadata.AppendToOutgoingContext(ctx,
		"x-scope", raw,
		"x-caller-service", "staff",
	)
	resp, err := s.client.GetStore(ctx, &v1.GetStoreRequest{StoreId: storeID})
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
