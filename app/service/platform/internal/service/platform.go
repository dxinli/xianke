// Package service 是传输层：只做校验与协议转换，业务在 biz。
package service

import (
	"context"

	v1 "github.com/dxinli/xianke/api/platform/v1"
	"github.com/dxinli/xianke/app/service/platform/internal/biz"
)

// PlatformService 同时实现 HTTP 与 gRPC 两套生成接口。
type PlatformService struct {
	v1.UnimplementedPlatformServer
	uc *biz.PingUsecase
}

// NewPlatformService 装配服务实现。
func NewPlatformService(uc *biz.PingUsecase) *PlatformService {
	return &PlatformService{uc: uc}
}

// Ping 是骨架期的连通性检查。
func (s *PlatformService) Ping(ctx context.Context, req *v1.PingRequest) (*v1.PingResponse, error) {
	n, err := s.uc.Ping(ctx, req.GetMsg())
	if err != nil {
		return nil, err
	}
	return &v1.PingResponse{Msg: req.GetMsg(), PingCount: n}, nil
}
