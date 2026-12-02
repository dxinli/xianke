// kratos-kit 是仓库的生成入口：buf / 脚手架 / sqlc / wire 都由 `gen` 统一编排。
//
// 用法：
//
//	kratos-kit gen --repo                         # make gen：校验 + buf + sqlc + wire
//	kratos-kit gen --name trade --type service    # 新服务全量骨架
//	kratos-kit gen --proto api/platform/v1/platform.proto --all
//	kratos-kit gen --proto api/platform/v1/platform.proto --service --biz --data --sqlc --wire
//	kratos-kit gen --check-all                    # 只校验既有骨架
//
// 生成物入库；CI 用 `make gen && git diff --exit-code` 守漂移（ADR-0002 / ADR-0023）。
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

var (
	errUsage       = errors.New("usage")
	errUnsupported = errors.New("unsupported")
)

type genOptions struct {
	Root     string
	Module   string
	Name     string
	Type     string
	Proto    string
	HTTPPort string
	GRPCPort string

	Service bool
	Biz     bool
	Data    bool
	Wire    bool
	All     bool

	Check    bool
	CheckAll bool
	Repo     bool
	NoBuf    bool
	NoSQLC   bool
	NoWire   bool

	GRPC bool
	SQLC bool
	ENT  bool
}

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}

	var err error
	switch os.Args[1] {
	case "gen":
		err = runGen(os.Args[2:])
	case "version", "-v", "--version":
		fmt.Println("kratos-kit dev")
		return
	case "help", "-h", "--help":
		usage()
		return
	default:
		fmt.Fprintf(os.Stderr, "kratos-kit: 未知子命令 %q\n\n", os.Args[1])
		usage()
		os.Exit(2)
	}

	if err == nil {
		return
	}
	if errors.Is(err, errUsage) || errors.Is(err, errUnsupported) {
		fmt.Fprintln(os.Stderr, "kratos-kit:", err)
		os.Exit(2)
	}
	fmt.Fprintln(os.Stderr, "kratos-kit:", err)
	os.Exit(1)
}

func usage() {
	fmt.Fprint(os.Stderr, `kratos-kit - 仓库生成入口

用法:
  kratos-kit gen [flags]
  kratos-kit version

gen 的三种模式:
  --repo                         校验仓库骨架，然后跑 buf / sqlc / wire（make gen）
  --name <app> [--type <t>]      新服务/接入单元全量骨架，不跑 buf（后续 make gen）
  --proto <path>                 从 proto 补层；不给层 flag 时默认 service+biz+data+wire

层开关（用于已有 app）:
  --service                      生成 transport service 骨架
  --biz                          生成 biz usecase 骨架
  --data                         生成 data 骨架
  --wire                         生成/补齐 wire provider
  --all                          等价于 --service --biz --data --wire

data 实现:
  --sqlc                         service 用 sqlc（默认）
  --grpc                         BFF 用 gRPC client 出站（interface 层默认）
  --ent                          service 用 ent（占位，暂未实现）

其他:
  --check                        只校验，不写
  --check-all                    校验 app/{service,interface}/* 全部骨架
  --no-buf                       跳过 buf generate
  --no-sqlc                      跳过 sqlc generate
  --no-wire                      跳过 wire
  --root <dir>                   仓库根（默认 .）
  --module <path>                Go module（默认读 go.mod）
`)
}

func runGen(args []string) error {
	var o genOptions
	fs := flag.NewFlagSet("gen", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)

	fs.StringVar(&o.Root, "root", ".", "仓库根目录")
	fs.StringVar(&o.Module, "module", "", "Go module 路径（默认读 go.mod）")
	fs.StringVar(&o.Name, "name", "", "服务或接入单元名")
	fs.StringVar(&o.Name, "app", "", "同 --name")
	fs.StringVar(&o.Type, "type", "service", "service | storefront | staff")
	fs.StringVar(&o.Proto, "proto", "", "proto 路径，例如 api/platform/v1/platform.proto")
	fs.StringVar(&o.HTTPPort, "http-port", "8000", "HTTP 端口（仅新服务骨架使用）")
	fs.StringVar(&o.GRPCPort, "grpc-port", "9000", "gRPC 端口（接入层忽略）")

	fs.BoolVar(&o.Service, "service", false, "生成 service 骨架")
	fs.BoolVar(&o.Biz, "biz", false, "生成 biz 骨架")
	fs.BoolVar(&o.Data, "data", false, "生成 data 骨架")
	fs.BoolVar(&o.Wire, "wire", false, "生成/补齐 wire provider")
	fs.BoolVar(&o.All, "all", false, "等价于 --service --biz --data --wire")

	fs.BoolVar(&o.Check, "check", false, "只校验，不写文件")
	fs.BoolVar(&o.CheckAll, "check-all", false, "校验 app/{service,interface}/* 全部骨架")
	fs.BoolVar(&o.Repo, "repo", false, "仓库级生成：check + buf + sqlc + wire")
	fs.BoolVar(&o.NoBuf, "no-buf", false, "跳过 buf generate")
	fs.BoolVar(&o.NoSQLC, "no-sqlc", false, "跳过 sqlc generate")
	fs.BoolVar(&o.NoWire, "no-wire", false, "跳过 wire")

	fs.BoolVar(&o.GRPC, "grpc", false, "BFF data 使用 gRPC client 出站")
	fs.BoolVar(&o.SQLC, "sqlc", false, "service data 使用 sqlc")
	fs.BoolVar(&o.ENT, "ent", false, "service data 使用 ent（占位，暂未实现）")

	if err := fs.Parse(args); err != nil {
		return errUsage
	}
	if fs.NArg() > 0 {
		return fmt.Errorf("%w: 未识别的参数 %v", errUsage, fs.Args())
	}

	// --all 先展开，再用显式 flag 覆盖，保证与参数顺序无关。
	values := map[string]bool{
		"service": o.Service,
		"biz":     o.Biz,
		"data":    o.Data,
		"wire":    o.Wire,
	}
	set := map[string]bool{}
	fs.Visit(func(f *flag.Flag) { set[f.Name] = true })

	if o.All {
		o.Service, o.Biz, o.Data, o.Wire = true, true, true, true
	}
	override := func(name string, dst *bool) {
		if set[name] {
			*dst = values[name]
		}
	}
	override("service", &o.Service)
	override("biz", &o.Biz)
	override("data", &o.Data)
	override("wire", &o.Wire)

	if o.GRPC || o.SQLC || o.ENT {
		if set["data"] && !values["data"] {
			return fmt.Errorf("%w: --data=false 与 --grpc/--sqlc/--ent 冲突", errUsage)
		}
		o.Data = true
	}

	if o.Root == "" {
		o.Root = "."
	}
	if o.Module == "" {
		o.Module = moduleFromGoMod(o.Root)
	}

	if o.CheckAll {
		return checkAll(o)
	}
	if o.Repo {
		return runRepo(o)
	}

	protoGiven := o.Proto != ""
	anyLayer := o.Service || o.Biz || o.Data || o.Wire

	if o.Name != "" && !protoGiven && (o.All || !anyLayer) {
		if o.Check {
			return checkScaffold(o)
		}
		return generateScaffold(o)
	}

	if o.Name == "" && !protoGiven {
		return fmt.Errorf("%w: 需要 --name 或 --proto；仓库级生成用 --repo", errUsage)
	}
	if protoGiven && !anyLayer {
		o.Service, o.Biz, o.Data, o.Wire = true, true, true, true
	}
	if !(o.Service || o.Biz || o.Data || o.Wire) {
		return fmt.Errorf("%w: 至少给一个层开关（--service/--biz/--data/--wire）", errUsage)
	}

	if o.Proto == "" {
		o.Proto = filepath.Join("api", o.Name, "v1", o.Name+".proto")
	}

	t, err := loadProtoTarget(o.Root, o.Proto, o.Module)
	if err != nil {
		return err
	}
	if o.Name != "" && o.Name != t.App {
		return fmt.Errorf("--name=%s 与 proto 所属 app=%s 不一致", o.Name, t.App)
	}
	if o.ENT {
		return fmt.Errorf("%w: --ent 暂未实现（ADR-0022 规定 goose 是唯一 schema 源；启用 ent 前先改 ADR）", errUnsupported)
	}
	if o.GRPC && o.SQLC {
		return fmt.Errorf("%w: --grpc 与 --sqlc 只能选一个", errUsage)
	}
	if o.Data && !o.GRPC && !o.SQLC {
		if t.Layer == "interface" {
			o.GRPC = true
		} else {
			o.SQLC = true
		}
	}
	if o.GRPC && t.Layer != "interface" {
		return fmt.Errorf("%w: --grpc 只用于 BFF/interface 层", errUsage)
	}
	if o.SQLC && t.Layer != "service" {
		return fmt.Errorf("%w: --sqlc 只用于 service 层", errUsage)
	}

	if o.Check {
		return checkScaffold(o)
	}
	if !o.NoBuf {
		if err := runBuf(o.Root); err != nil {
			return err
		}
	}
	return generateLayers(o, t)
}

func runRepo(o genOptions) error {
	if err := checkAll(o); err != nil {
		return err
	}
	if o.Check {
		return nil
	}
	if !o.NoBuf {
		if err := runBuf(o.Root); err != nil {
			return err
		}
	}
	if !o.NoSQLC {
		if err := runSQLC(o.Root); err != nil {
			return err
		}
	}
	if !o.NoWire {
		if err := runWire(o.Root); err != nil {
			return err
		}
	}
	return nil
}

func moduleFromGoMod(root string) string {
	b, err := os.ReadFile(filepath.Join(root, "go.mod"))
	if err != nil {
		return "github.com/dxinli/xianke"
	}
	for line := range strings.SplitSeq(string(b), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "module ") {
			return strings.TrimSpace(strings.TrimPrefix(line, "module "))
		}
	}
	return "github.com/dxinli/xianke"
}
