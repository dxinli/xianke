package data

import (
	"github.com/dxinli/xianke/app/service/fulfillment/internal/biz"
	"github.com/dxinli/xianke/app/service/fulfillment/internal/data/sqlcgen"
)

// storeFromRow 把 sqlc 行映射成 biz 实体；只做字段搬运与类型收窄。
func storeFromRow(row sqlcgen.GetStoreRow) *biz.Store {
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
	return out
}
