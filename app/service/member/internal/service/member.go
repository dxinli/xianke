// Package service 是传输层：只做校验与协议转换，业务在 biz。
package service

import (
	"context"

	v1 "github.com/dxinli/xianke/api/member/v1"
	"github.com/dxinli/xianke/app/service/member/internal/biz"
)

// MemberService 实现生成的传输接口。
type MemberService struct {
	v1.UnimplementedMemberServer
	uc *biz.MemberUsecase
}

// NewMemberService 装配服务实现。
func NewMemberService(uc *biz.MemberUsecase) *MemberService {
	return &MemberService{uc: uc}
}

// Ping 是骨架期的连通性检查。
func (s *MemberService) Ping(_ context.Context, req *v1.PingRequest) (*v1.PingResponse, error) {
	return &v1.PingResponse{Msg: s.uc.Ping(context.Background(), req.GetMsg())}, nil
}
