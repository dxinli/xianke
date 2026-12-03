package data

import (
	v1 "github.com/dxinli/xianke/api/fulfillment/v1"
	"github.com/dxinli/xianke/app/interface/staff/internal/biz"
)

// storeFromProto 把下游契约映射成 staff 的 biz 视图。
func storeFromProto(s *v1.Store) *biz.Store {
	if s == nil {
		return &biz.Store{}
	}
	out := &biz.Store{
		StoreID:      s.GetStoreId(),
		CityID:       s.GetCityId(),
		Name:         s.GetName(),
		Status:       statusKey(s.GetStatus()),
		StatusReason: s.GetStatusReason(),
	}
	if ts := s.GetExpectedResumeAt(); ts != nil {
		t := ts.AsTime()
		out.ExpectedResumeAt = &t
	}
	return out
}

// statusKey 把下游营业状态映射成后台视图的字符串（新增状态不逼客户端升级）。
func statusKey(s v1.StoreBusinessStatus) string {
	switch s {
	case v1.StoreBusinessStatus_STORE_BUSINESS_STATUS_OPEN:
		return "open"
	case v1.StoreBusinessStatus_STORE_BUSINESS_STATUS_RESTING:
		return "resting"
	case v1.StoreBusinessStatus_STORE_BUSINESS_STATUS_PAUSED:
		return "paused"
	case v1.StoreBusinessStatus_STORE_BUSINESS_STATUS_CLOSED:
		return "closed"
	default:
		return ""
	}
}
