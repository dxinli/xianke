package data

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/dxinli/xianke/app/service/fulfillment/internal/biz"
	"github.com/dxinli/xianke/app/service/fulfillment/internal/data/sqlcgen"
	"github.com/dxinli/xianke/pkg/scope"
)

// StoreRepo 用 sqlc 生成的查询读门店。
type StoreRepo struct {
	q *sqlcgen.Queries
}

// NewStoreRepo 绑定连接池；DSN 为空时 q 为 nil，查询会返回明确错误。
func NewStoreRepo(d *Data) *StoreRepo {
	if d == nil || d.db == nil {
		return &StoreRepo{}
	}
	return &StoreRepo{q: sqlcgen.New(d.db)}
}

// GetStore 实现 biz.StoreRepo；scope 外与不存在都返回 biz.ErrStoreNotFound。
func (r *StoreRepo) GetStore(ctx context.Context, sc scope.Scope, storeID string) (*biz.Store, error) {
	if r.q == nil {
		return nil, errors.New("data: 未配置数据库（data.database.source 为空）")
	}
	row, err := r.q.GetStore(ctx, sqlcgen.GetStoreParams{
		ScopeStoreIds: sc.StoreIDs,
		StoreID:       storeID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, biz.ErrStoreNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("data: 查询门店 %q: %w", storeID, err)
	}
	out := &biz.Store{
		StoreID:      row.StoreID,
		CityID:       row.CityID,
		Name:         row.Name,
		Status:       biz.StoreStatus(row.Status),
		StatusReason: row.StatusReason,
	}
	if row.ExpectedResumeAt.Valid {
		t := row.ExpectedResumeAt.Time
		out.ExpectedResumeAt = &t
	}
	return out, nil
}
