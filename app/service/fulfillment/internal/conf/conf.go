// Package conf 声明本服务的配置结构。
//
// 结构由同目录 conf.proto 生成（conf.pb.go），校验规则走 protovalidate（ADR-0098），默认值留在
// configs/config.yaml；本文件只放生成器表达不了的解析辅助。约定见 ADR-0016 /
// delivery-and-repo 的「配置」条：启动配置由 Kratos 一次读完，业务配置走
// platform 配置中心；secret 一律来自环境变量，不进 yaml。
package conf

import (
	"fmt"
	"time"

	"buf.build/go/protovalidate"
)

// Validate 执行 conf.proto 里声明的 buf.validate CEL 规则；启动时缺项直接失败（CFG-split-01）。
func (b *Bootstrap) Validate() error {
	return protovalidate.Validate(b)
}

// HTTPTimeout 解析 server.http.timeout。
func (s *ServerHTTP) HTTPTimeout() (time.Duration, error) {
	return parseDur(s.GetTimeout(), "server.http.timeout")
}

// GRPCTimeout 解析 server.grpc.timeout。
func (s *ServerGRPC) GRPCTimeout() (time.Duration, error) {
	return parseDur(s.GetTimeout(), "server.grpc.timeout")
}

// ConnLifetime 解析 data.database.conn_max_lifetime，空值表示用驱动默认。
func (d *Database) ConnLifetime() (time.Duration, error) {
	return parseDur(d.GetConnMaxLifetime(), "data.database.conn_max_lifetime")
}

func parseDur(s, field string) (time.Duration, error) {
	if s == "" {
		return 0, nil // 空值表示用驱动默认。
	}
	d, err := time.ParseDuration(s)
	if err != nil {
		return 0, fmt.Errorf("conf: %s = %q 不是合法时长: %w", field, s, err)
	}
	if d < 0 {
		return 0, fmt.Errorf("conf: %s 不能为负", field)
	}
	return d, nil
}
