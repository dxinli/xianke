package biz

import (
	"context"
	"errors"
	"testing"

	"github.com/dxinli/xianke/pkg/scope"
)

type fakeStoreRepo struct {
	got  *Store
	err  error
	call int
	sc   scope.Scope
}

func (f *fakeStoreRepo) GetStore(_ context.Context, sc scope.Scope, _ string) (*Store, error) {
	f.call++
	f.sc = sc
	return f.got, f.err
}

func TestStoreUsecase_EmptyScopeDenies(t *testing.T) {
	repo := &fakeStoreRepo{got: &Store{StoreID: "S001"}}
	uc := NewStoreUsecase(repo)

	if _, err := uc.GetStore(context.Background(), scope.Scope{}, "S001"); !errors.Is(err, ErrStoreNotFound) {
		t.Fatalf("空 scope 应返回 ErrStoreNotFound，得到 %v", err)
	}
	if repo.call != 0 {
		t.Fatalf("空 scope 不应查库，repo 被调用 %d 次", repo.call)
	}
}

func TestStoreUsecase_DelegatesWithScope(t *testing.T) {
	want := &Store{StoreID: "S001", Status: StoreStatusOpen}
	repo := &fakeStoreRepo{got: want}
	uc := NewStoreUsecase(repo)
	sc := scope.Scope{StoreIDs: []string{"S001"}}

	got, err := uc.GetStore(context.Background(), sc, "S001")
	if err != nil || got != want {
		t.Fatalf("GetStore = %v, %v；want %v, nil", got, err, want)
	}
	if len(repo.sc.StoreIDs) != 1 || repo.sc.StoreIDs[0] != "S001" {
		t.Fatalf("scope 未原样下传: %+v", repo.sc)
	}
}
