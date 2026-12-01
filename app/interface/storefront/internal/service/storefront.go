// Package service 是传输层：只做校验与协议转换，业务在 biz。
package service

import (
	"context"

	v1 "github.com/dxinli/xianke/api/storefront/v1"
	"github.com/dxinli/xianke/app/interface/storefront/internal/biz"
)

// StorefrontService 实现生成的传输接口。
type StorefrontService struct {
	v1.UnimplementedStorefrontServer
	uc *biz.StorefrontUsecase
}

// NewStorefrontService 装配服务实现。
func NewStorefrontService(uc *biz.StorefrontUsecase) *StorefrontService {
	return &StorefrontService{uc: uc}
}

// Ping 是骨架期的连通性检查。
func (s *StorefrontService) Ping(_ context.Context, req *v1.PingRequest) (*v1.PingResponse, error) {
	return &v1.PingResponse{Msg: s.uc.Ping(context.Background(), req.GetMsg())}, nil
}
