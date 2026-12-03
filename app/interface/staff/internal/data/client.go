// Package data 是 staff 的出站依赖层：一个下游一个 client 文件。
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
	"github.com/dxinli/xianke/app/interface/staff/internal/conf"

	kgrpc "github.com/go-kratos/kratos/v3/transport/grpc"
	"google.golang.org/grpc"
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
