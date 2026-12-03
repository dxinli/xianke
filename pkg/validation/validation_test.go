package validation_test

import (
	"context"
	"testing"

	v1 "github.com/dxinli/xianke/api/staff/v1"
	"github.com/dxinli/xianke/pkg/validation"
)

func TestMiddlewareRunsBufValidateRules(t *testing.T) {
	mw := validation.Middleware()
	handler := mw(func(context.Context, any) (any, error) {
		return "ok", nil
	})

	t.Run("empty store_id 被拒绝", func(t *testing.T) {
		if _, err := handler(context.Background(), &v1.GetStoreRequest{}); err == nil {
			t.Fatal("空 store_id 应被 buf.validate.field 规则拒绝")
		}
	})

	t.Run("合法 store_id 通过", func(t *testing.T) {
		if _, err := handler(context.Background(), &v1.GetStoreRequest{StoreId: "store-1"}); err != nil {
			t.Fatalf("合法请求不应被拒绝: %v", err)
		}
	})
}
