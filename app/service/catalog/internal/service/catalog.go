// Package service 是传输层：只做校验与协议转换，业务在 biz。
package service

import (
	"context"

	v1 "github.com/dxinli/xianke/api/catalog/v1"
	"github.com/dxinli/xianke/app/service/catalog/internal/biz"
)

// CatalogService 实现生成的传输接口。
type CatalogService struct {
	v1.UnimplementedCatalogServer
	uc *biz.CatalogUsecase
}

// NewCatalogService 装配服务实现。
func NewCatalogService(uc *biz.CatalogUsecase) *CatalogService {
	return &CatalogService{uc: uc}
}

// Ping 是骨架期的连通性检查。
func (s *CatalogService) Ping(_ context.Context, req *v1.PingRequest) (*v1.PingResponse, error) {
	return &v1.PingResponse{Msg: s.uc.Ping(context.Background(), req.GetMsg())}, nil
}
