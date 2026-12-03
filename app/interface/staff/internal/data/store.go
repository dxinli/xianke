package data

import (
	"context"

	v1 "github.com/dxinli/xianke/api/fulfillment/v1"
	"github.com/dxinli/xianke/app/interface/staff/internal/biz"
	"github.com/dxinli/xianke/pkg/scope"

	"github.com/go-kratos/kratos/v3/errors"
	"google.golang.org/grpc/metadata"
)

// ErrScopeEncode 是本地序列化 scope 失败时的对外错误；根因留在 cause。
var ErrScopeEncode = errors.InternalServer("INTERNAL", "服务内部错误")

// GetStore 调 fulfillment 查询门店；scope 通过 metadata 下推（ADR-0027）。
//
// 下游错误用 errors.FromError 还原成 Kratos 错误，reason/code/message 不改写
// （API-err-05）；本层不新增业务错误。
func (s *Store) GetStore(ctx context.Context, sc scope.Scope, storeID string) (*biz.Store, error) {
	raw, err := sc.Marshal()
	if err != nil {
		return nil, ErrScopeEncode.WithCause(err)
	}
	ctx = metadata.AppendToOutgoingContext(ctx,
		"x-scope", raw,
		"x-caller-service", "staff",
	)
	resp, err := s.client.GetStore(ctx, &v1.GetStoreRequest{StoreId: storeID})
	if err != nil {
		return nil, errors.FromError(err)
	}
	return storeFromProto(resp.GetStore()), nil
}
