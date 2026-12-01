// Package service 是传输层：只做校验与协议转换，业务在 biz。
package service

import (
	"context"

	v1 "github.com/dxinli/xianke/api/trade/v1"
	"github.com/dxinli/xianke/app/service/trade/internal/biz"
)

// TradeService 实现生成的传输接口。
type TradeService struct {
	v1.UnimplementedTradeServer
	uc *biz.TradeUsecase
}

// NewTradeService 装配服务实现。
func NewTradeService(uc *biz.TradeUsecase) *TradeService {
	return &TradeService{uc: uc}
}

// Ping 是骨架期的连通性检查。
func (s *TradeService) Ping(_ context.Context, req *v1.PingRequest) (*v1.PingResponse, error) {
	return &v1.PingResponse{Msg: s.uc.Ping(context.Background(), req.GetMsg())}, nil
}
