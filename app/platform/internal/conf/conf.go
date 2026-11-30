// Package conf 声明本服务的配置结构。
//
// 约定（ADR-0016 / delivery-and-repo 的「配置」条）：启动配置由 Kratos 一次读完；
// 业务配置走 platform 配置中心，不在这里。secret 一律来自环境变量，不进 yaml。
package conf

import (
	"errors"
	"fmt"
	"time"
)

// Bootstrap 是 configs/config.yaml 的根。
type Bootstrap struct {
	Server *Server `json:"server" yaml:"server"`
	Data   *Data   `json:"data" yaml:"data"`
}

// Server 是传输层配置。
type Server struct {
	HTTP *ServerHTTP `json:"http" yaml:"http"`
	GRPC *ServerGRPC `json:"grpc" yaml:"grpc"`
}

// ServerHTTP 是 HTTP 传输配置。
type ServerHTTP struct {
	Network string `json:"network" yaml:"network"`
	Address string `json:"address" yaml:"address"`
	// 用字符串承载时长（"1s"/"30m"），在 *Dur() 里解析：Kratos 的默认解码器不认 durationpb 的字符串形式。
	Timeout string `json:"timeout" yaml:"timeout"`
}

// ServerGRPC 是 gRPC 传输配置。
type ServerGRPC struct {
	Network string `json:"network" yaml:"network"`
	Address string `json:"address" yaml:"address"`
	// 用字符串承载时长（"1s"/"30m"），在 *Dur() 里解析：Kratos 的默认解码器不认 durationpb 的字符串形式。
	Timeout string `json:"timeout" yaml:"timeout"`
}

// Data 是数据层配置。
type Data struct {
	Database *Database `json:"database" yaml:"database"`
}

// Database 是单个数据库连接的配置。
type Database struct {
	Driver          string `json:"driver" yaml:"driver"`
	Source          string `json:"source" yaml:"source"`
	MaxOpenConns    int32  `json:"max_open_conns" yaml:"max_open_conns"`
	MaxIdleConns    int32  `json:"max_idle_conns" yaml:"max_idle_conns"`
	ConnMaxLifetime string `json:"conn_max_lifetime" yaml:"conn_max_lifetime"`
}

// HTTPTimeout 解析 server.http.timeout。
func (s *ServerHTTP) HTTPTimeout() (time.Duration, error) {
	return parseDur(s.Timeout, "server.http.timeout")
}

// GRPCTimeout 解析 server.grpc.timeout。
func (s *ServerGRPC) GRPCTimeout() (time.Duration, error) {
	return parseDur(s.Timeout, "server.grpc.timeout")
}

// ConnLifetime 解析 data.database.conn_max_lifetime，空值表示用驱动默认。
func (d *Database) ConnLifetime() (time.Duration, error) {
	return parseDur(d.ConnMaxLifetime, "data.database.conn_max_lifetime")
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

// Validate 是配置的门禁：缺项或非法值直接启动失败，不带病运行。
func (b *Bootstrap) Validate() error {
	if b.Server == nil || b.Server.HTTP == nil || b.Server.GRPC == nil {
		return errors.New("conf: server.http / server.grpc 必填")
	}
	if b.Server.HTTP.Address == "" || b.Server.GRPC.Address == "" {
		return errors.New("conf: server 地址不能为空")
	}
	if b.Data == nil || b.Data.Database == nil {
		return errors.New("conf: data.database 必填")
	}
	db := b.Data.Database
	if db.Source == "" {
		return errors.New("conf: 数据库 DSN 为空——DSN 必须由环境变量注入（见 configs/config.yaml 注释）")
	}
	if db.MaxOpenConns <= 0 || db.MaxIdleConns < 0 || db.MaxIdleConns > db.MaxOpenConns {
		return fmt.Errorf("conf: 连接池参数非法 open=%d idle=%d", db.MaxOpenConns, db.MaxIdleConns)
	}
	return nil
}
