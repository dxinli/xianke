// Package server 里的下游 clients：接入层不做业务判断，只聚合调用。
//
// 骨架期为空壳；首个业务切片按需加 `<svc> *v1.<Svc>Client` 并用
// `grpc.DialInsecure`/服务发现装配（ADR-0019）。
package server

// Clients 汇总接入层依赖的下游 gRPC client。
type Clients struct{}
