package service

import (
	"context"
	"strings"

	v1 "github.com/dxinli/xianke/api/staff/v1"
	"github.com/dxinli/xianke/app/interface/staff/internal/biz"
	"github.com/dxinli/xianke/pkg/scope"

	kerrors "github.com/go-kratos/kratos/v3/errors"
	"github.com/go-kratos/kratos/v3/transport"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// StoreService 实现后台门店视图的 HTTP 契约。
type StoreService struct {
	v1.UnimplementedStoreServiceServer
	uc *biz.StoreUsecase
}

// NewStoreService 装配传输实现。
func NewStoreService(uc *biz.StoreUsecase) *StoreService {
	return &StoreService{uc: uc}
}

// GetStore 查询门店详情；权限点来自 proto 注释 perm: store.detail。
func (s *StoreService) GetStore(ctx context.Context, req *v1.GetStoreRequest) (*v1.GetStoreResponse, error) {
	if err := req.Validate(); err != nil {
		return nil, kerrors.BadRequest(reasonInvalidArgument, err.Error())
	}
	// 骨架期的权限假件：真实 token/权限位图由 ADR-0027/0073 的鉴权组件提供。
	if !hasPerm(ctx, "store.detail") {
		return nil, kerrors.Forbidden(v1.ErrorReason_PERMISSION_DENIED.String(), "缺少 store.detail 权限")
	}
	sc, _ := scope.FromContext(ctx)
	st, err := s.uc.GetStore(ctx, sc, req.GetStoreId())
	if err != nil {
		return nil, err // 下游错误原样透传（API-err-05）。
	}
	out := &v1.GetStoreResponse_Store{
		StoreId:      st.StoreID,
		CityId:       st.CityID,
		Name:         st.Name,
		Status:       st.Status,
		StatusReason: st.StatusReason,
	}
	if st.ExpectedResumeAt != nil {
		out.ExpectedResumeAt = timestamppb.New(*st.ExpectedResumeAt)
	}
	return &v1.GetStoreResponse{Store: out}, nil
}

// reasonInvalidArgument 是传输层参数错误的 reason；业务拒绝 reason 必须来自 enum（ADR-0094）。
const reasonInvalidArgument = "INVALID_ARGUMENT"

// hasPerm 读骨架期假件 X-Dev-Perms（逗号分隔）。
// TODO(ADR-0027/0073): 换成 platform 签发的权限位图。
func hasPerm(ctx context.Context, perm string) bool {
	tr, ok := transport.FromServerContext(ctx)
	if !ok {
		return false
	}
	for _, p := range strings.Split(tr.RequestHeader().Get("X-Dev-Perms"), ",") {
		if strings.TrimSpace(p) == perm {
			return true
		}
	}
	return false
}
