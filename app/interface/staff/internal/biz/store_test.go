package biz

import (
	"context"
	"errors"
	"testing"

	"github.com/dxinli/xianke/pkg/scope"
)

type fakeReader struct {
	store *Store
	err   error
}

func (f *fakeReader) GetStore(context.Context, scope.Scope, string) (*Store, error) {
	return f.store, f.err
}

func TestStoreUsecase_PassesDownstreamError(t *testing.T) {
	want := errors.New("downstream failure")
	uc := NewStoreUsecase(&fakeReader{err: want})
	_, err := uc.GetStore(context.Background(), scope.Scope{StoreIDs: []string{"S001"}}, "S001")
	if !errors.Is(err, want) {
		t.Fatalf("下游错误未原样返回: %v", err)
	}
}

func TestStoreUsecase_ReturnsStore(t *testing.T) {
	want := &Store{StoreID: "S001", Status: "open"}
	uc := NewStoreUsecase(&fakeReader{store: want})
	got, err := uc.GetStore(context.Background(), scope.Scope{StoreIDs: []string{"S001"}}, "S001")
	if err != nil || got != want {
		t.Fatalf("GetStore = %v, %v；want %v, nil", got, err, want)
	}
}
