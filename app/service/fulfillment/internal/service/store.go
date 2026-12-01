package service

import (
	"context"
	"errors"

	v1 "github.com/dxinli/xianke/api/fulfillment/v1"
	"github.com/dxinli/xianke/app/service/fulfillment/internal/biz"
	"github.com/dxinli/xianke/pkg/scope"

	kerrors "github.com/go-kratos/kratos/v3/errors"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// StoreService 实现门店查询的 gRPC 契约。
type StoreService struct {
	v1.UnimplementedStoreServiceServer
	uc *biz.StoreUsecase
}

// NewStoreService 装配传输实现。
func NewStoreService(uc *biz.StoreUsecase) *StoreService {
	return &StoreService{uc: uc}
}

// GetStore 查询门店详情；scope 从 ctx（gRPC metadata）取。
func (s *StoreService) GetStore(ctx context.Context, req *v1.GetStoreRequest) (*v1.GetStoreResponse, error) {
	if err := req.Validate(); err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	sc, _ := scope.FromContext(ctx)
	store, err := s.uc.GetStore(ctx, sc, req.GetStoreId())
	if errors.Is(err, biz.ErrStoreNotFound) {
		return nil, kerrors.NotFound(v1.ErrorReason_STORE_NOT_FOUND.String(), "门店不存在或不在数据范围内")
	}
	if err != nil {
		return nil, status.Error(codes.Internal, "查询门店失败")
	}
	out := &v1.Store{
		StoreId:      store.StoreID,
		CityId:       store.CityID,
		Name:         store.Name,
		Status:       toProtoStatus(store.Status),
		StatusReason: store.StatusReason,
	}
	if store.ExpectedResumeAt != nil {
		out.ExpectedResumeAt = timestamppb.New(*store.ExpectedResumeAt)
	}
	return &v1.GetStoreResponse{Store: out}, nil
}

// toProtoStatus 把领域状态映射为契约枚举；未知值按 UNSPECIFIED 返回。
func toProtoStatus(s biz.StoreStatus) v1.StoreBusinessStatus {
	switch s {
	case biz.StoreStatusOpen:
		return v1.StoreBusinessStatus_STORE_BUSINESS_STATUS_OPEN
	case biz.StoreStatusResting:
		return v1.StoreBusinessStatus_STORE_BUSINESS_STATUS_RESTING
	case biz.StoreStatusPaused:
		return v1.StoreBusinessStatus_STORE_BUSINESS_STATUS_PAUSED
	case biz.StoreStatusClosed:
		return v1.StoreBusinessStatus_STORE_BUSINESS_STATUS_CLOSED
	default:
		return v1.StoreBusinessStatus_STORE_BUSINESS_STATUS_UNSPECIFIED
	}
}
