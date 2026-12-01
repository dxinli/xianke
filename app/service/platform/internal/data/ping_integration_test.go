//go:build integration

package data_test

import (
	"context"
	"os"
	"testing"

	"github.com/dxinli/xianke/app/service/platform/internal/conf"
	"github.com/dxinli/xianke/app/service/platform/internal/data"
)

// 集成测试连真 PG（TEST-* 门禁）：先由 `make test-it` 起 compose 并跑迁移。
func TestPingRepo_InsertThenCount(t *testing.T) {
	dsn := os.Getenv("XIANKE_TEST_DATABASE_SOURCE")
	if dsn == "" {
		t.Fatal("XIANKE_TEST_DATABASE_SOURCE 未设置；用 make test-it 跑")
	}
	d, cleanup, err := data.NewData(&conf.Data{Database: &conf.Database{
		Driver: "pgx", Source: dsn, MaxOpenConns: 4, MaxIdleConns: 1,
	}})
	if err != nil {
		t.Fatalf("连库失败: %v", err)
	}
	defer cleanup()

	repo := data.NewPingRepo(d)
	before, err := repo.Count(context.Background())
	if err != nil {
		t.Fatalf("初始 count: %v", err)
	}
	if err := d.Tx(context.Background(), func(ctx context.Context) error {
		if err := repo.Insert(ctx, "hello"); err != nil {
			return err
		}
		after, err := repo.Count(ctx)
		if err != nil {
			return err
		}
		if after != before+1 {
			t.Fatalf("事务内 count = %d，期望 %d", after, before+1)
		}
		return nil
	}); err != nil {
		t.Fatalf("事务失败: %v", err)
	}
}
