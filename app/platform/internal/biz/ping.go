// Package biz 是用例与纯逻辑层：不 import transport，也不 import data 的实现。
package biz

import "context"

// PingRepo 由 data 实现；biz 只声明需要什么。
type PingRepo interface {
	Insert(ctx context.Context, msg string) error
	Count(ctx context.Context) (int64, error)
}

// TxManager 让用例可以把多次仓储调用放进一个事务。
type TxManager interface {
	Tx(ctx context.Context, fn func(context.Context) error) error
}

// PingUsecase 是 ping 的业务用例：同事务写入后读回计数。
type PingUsecase struct {
	repo PingRepo
	tx   TxManager
}

// NewPingUsecase 装配用例。
func NewPingUsecase(repo PingRepo, tx TxManager) *PingUsecase {
	return &PingUsecase{repo: repo, tx: tx}
}

// Ping 写一条记录并在同一事务里读回累计条数。
func (uc *PingUsecase) Ping(ctx context.Context, msg string) (int64, error) {
	var n int64
	err := uc.tx.Tx(ctx, func(ctx context.Context) error {
		if err := uc.repo.Insert(ctx, msg); err != nil {
			return err
		}
		var err error
		n, err = uc.repo.Count(ctx)
		return err
	})
	if err != nil {
		return 0, err
	}
	return n, nil
}
