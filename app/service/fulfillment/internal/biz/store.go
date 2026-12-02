package biz

import (
	"context"
	"errors"
	"time"

	"github.com/dxinli/xianke/pkg/scope"
)

// ErrStoreNotFound 表示门店不存在，或不在调用方的数据范围内。
// 两种情况在传输层映射为同一个 reason，避免调用方探测门店是否存在。
var ErrStoreNotFound = errors.New("biz: store not found")

// StoreStatus 是营业四态（ADR-0048）；值必须与 PG enum 一致。
type StoreStatus string

const (
	// StoreStatusOpen 营业中。
	StoreStatusOpen StoreStatus = "open"
	// StoreStatusResting 休息中。
	StoreStatusResting StoreStatus = "resting"
	// StoreStatusPaused 暂停营业。
	StoreStatusPaused StoreStatus = "paused"
	// StoreStatusClosed 已打烊。
	StoreStatusClosed StoreStatus = "closed"
)

// Store 是门店主数据。
type Store struct {
	StoreID          string
	CityID           string
	Name             string
	Status           StoreStatus
	StatusReason     string
	ExpectedResumeAt *time.Time
}

// StoreRepo 是门店查询端口；第一个参数永远是 scope（ADR-0027）。
type StoreRepo interface {
	GetStore(ctx context.Context, sc scope.Scope, storeID string) (*Store, error)
}

// StoreUsecase 提供门店查询。
type StoreUsecase struct {
	repo StoreRepo
}

// NewStoreUsecase 装配用例。
func NewStoreUsecase(repo StoreRepo) *StoreUsecase {
	return &StoreUsecase{repo: repo}
}

// GetStore 查询一家门店；scope 为空时直接按不存在处理。
func (uc *StoreUsecase) GetStore(ctx context.Context, sc scope.Scope, storeID string) (*Store, error) {
	if sc.IsEmpty() {
		return nil, ErrStoreNotFound
	}
	return uc.repo.GetStore(ctx, sc, storeID)
}
