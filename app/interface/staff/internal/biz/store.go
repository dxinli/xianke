package biz

import (
	"context"
	"time"

	"github.com/dxinli/xianke/pkg/scope"
)

// Store 是后台门店视图；营业状态用字符串，新增状态不逼客户端升级。
type Store struct {
	StoreID          string
	CityID           string
	Name             string
	Status           string
	StatusReason     string
	ExpectedResumeAt *time.Time
}

// StoreReader 是门店读端口，由 data 的下游 client 实现。
type StoreReader interface {
	GetStore(ctx context.Context, sc scope.Scope, storeID string) (*Store, error)
}

// StoreUsecase 是后台门店查询用例。
type StoreUsecase struct {
	reader StoreReader
}

// NewStoreUsecase 装配用例。
func NewStoreUsecase(reader StoreReader) *StoreUsecase {
	return &StoreUsecase{reader: reader}
}

// GetStore 查询门店详情；下游错误原样返回（API-err-05）。
func (uc *StoreUsecase) GetStore(ctx context.Context, sc scope.Scope, storeID string) (*Store, error) {
	return uc.reader.GetStore(ctx, sc, storeID)
}
