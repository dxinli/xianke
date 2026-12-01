// Package data 是仓储实现层：sqlc 生成的读查询 + 手写 pgx 写路径。
//
// 约定（ADR-0022）：`sqlcgen.Queries` 不出本包；事务只有 `Tx(ctx, fn)`，
// 内部用同一个 `pgx.Tx`，两种查询混用不打架。
package data

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/dxinli/xianke/app/service/platform/internal/conf"
	"github.com/dxinli/xianke/app/service/platform/internal/data/sqlcgen"
)

// Data 持有连接池；生命周期跟进程一致。
type Data struct {
	db *pgxpool.Pool
	q  *sqlcgen.Queries
}

// NewData 建连接池并 ping 一次；失败即启动失败（ARCH-deg-01）。
func NewData(cfg *conf.Data) (*Data, func(), error) {
	if cfg == nil || cfg.Database == nil {
		return nil, nil, errors.New("data: 缺 database 配置")
	}
	pc, err := pgxpool.ParseConfig(cfg.Database.Source)
	if err != nil {
		return nil, nil, fmt.Errorf("data: 解析 DSN: %w", err)
	}
	pc.MaxConns = cfg.Database.MaxOpenConns
	pc.MinConns = cfg.Database.MaxIdleConns
	lifetime, err := cfg.Database.ConnLifetime()
	if err != nil {
		return nil, nil, fmt.Errorf("data: %w", err)
	}
	if lifetime > 0 {
		pc.MaxConnLifetime = lifetime
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	pool, err := pgxpool.NewWithConfig(ctx, pc)
	if err != nil {
		return nil, nil, fmt.Errorf("data: 建连接池: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, nil, fmt.Errorf("data: ping 数据库: %w", err)
	}
	d := &Data{db: pool, q: sqlcgen.New(pool)}
	return d, d.Close, nil
}

// Close 由 wire 的 cleanup 调用。
func (d *Data) Close() { d.db.Close() }

type txKey struct{}

// Tx 在同一个事务里执行 fn；fn 拿到的 ctx 里带着 tx，仓储方法据此切换连接。
func (d *Data) Tx(ctx context.Context, fn func(context.Context) error) error {
	return pgx.BeginFunc(ctx, d.db, func(tx pgx.Tx) error {
		return fn(context.WithValue(ctx, txKey{}, tx))
	})
}

// conn 返回当前上下文的连接：事务内是 tx，事务外是池。
func (d *Data) conn(ctx context.Context) sqlcgen.DBTX {
	if tx, ok := ctx.Value(txKey{}).(pgx.Tx); ok {
		return tx
	}
	return d.db
}
