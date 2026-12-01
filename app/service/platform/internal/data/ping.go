package data

import (
	"context"
	"fmt"

	"github.com/dxinli/xianke/app/service/platform/internal/data/sqlcgen"
)

// PingRepo 读走 sqlc、写走手写 pgx（写路径白名单，检查受影响行数）。
// PingRepo 的注释应当是「PingRepo 做了什么事」。
type PingRepo struct{ d *Data }

// NewPingRepo 构造仓储。
func NewPingRepo(d *Data) *PingRepo { return &PingRepo{d: d} }

const insertPingSQL = `INSERT INTO ping_log (msg) VALUES ($1)`

// Insert 写一条 ping 记录；写路径手写 SQL 并检查受影响行数。
func (r *PingRepo) Insert(ctx context.Context, msg string) error {
	tag, err := r.d.conn(ctx).Exec(ctx, insertPingSQL, msg)
	if err != nil {
		return fmt.Errorf("ping: insert: %w", err)
	}
	if tag.RowsAffected() != 1 {
		return fmt.Errorf("ping: insert 影响 %d 行，期望 1", tag.RowsAffected())
	}
	return nil
}

// Count 返回 ping 记录总数。
func (r *PingRepo) Count(ctx context.Context) (int64, error) {
	n, err := sqlcgen.New(r.d.conn(ctx)).CountPings(ctx)
	if err != nil {
		return 0, fmt.Errorf("ping: count: %w", err)
	}
	return n, nil
}
