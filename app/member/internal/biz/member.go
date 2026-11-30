// Package biz 是用例与纯逻辑层：不 import transport，也不 import data 的实现。
package biz

import "context"

// MemberUsecase 是骨架期的连通性用例；业务用例随首个业务切片加入。
type MemberUsecase struct{}

// NewMemberUsecase 装配用例。
func NewMemberUsecase() *MemberUsecase { return &MemberUsecase{} }

// Ping 回显入参，只验证「传输 → 用例」链路通。
func (uc *MemberUsecase) Ping(_ context.Context, msg string) string { return msg }
