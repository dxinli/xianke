// 全量骨架：保留 kratos-kit 前身 kratos-gen 的“新服务/接入单元”能力，并作为 --check-all 的模板守卫。
package main

import (
	"embed"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"text/template"
)

//go:embed templates/*.tmpl
var templates embed.FS

type params struct {
	Name         string // 目录名与 proto 包名（小写）
	Title        string // proto service 名（首字母大写）
	Module       string
	Layer        string // service | interface（app/ 下的第一层）
	Type         string // service | storefront | staff
	HTTPPort     string
	GRPCPort     string
	MainComment  string
	ProtoComment string
	Access       bool // 接入层（storefront/staff）：不生成 data 层与 gRPC
}

type file struct {
	Path string
	Tmpl string
}

func accessType(name string) (string, bool) {
	switch name {
	case "storefront", "staff":
		return name, true
	}
	return "", false
}

// layerFor 把类型映射到 app/ 下的分类目录：领域服务在 service，BFF/接入层在 interface。
func layerFor(typ string) string {
	if _, isAccess := accessType(typ); isAccess {
		return "interface"
	}
	return "service"
}

func paramsFor(name, typ, module, httpPort, grpcPort string) params {
	title := strings.ToUpper(name[:1]) + name[1:]
	_, isAccess := accessType(typ)
	p := params{Name: name, Title: title, Module: module, Layer: layerFor(typ), Type: typ, HTTPPort: httpPort, GRPCPort: grpcPort, Access: isAccess}
	if isAccess {
		p.MainComment = "// " + name + " 接入层入口（S0 骨架：可起可停 + /healthz，聚合逻辑尚未接入）。"
	} else {
		p.MainComment = "// " + name + " 服务入口（S0 骨架：可起可停 + /healthz，业务尚未接入）。"
	}
	switch typ {
	case "storefront":
		p.ProtoComment = "// Storefront 是 C 端接入层的契约占位：S0 只提供一条 Ping。\n// 令牌校验、view model 裁剪拼装与聚合按 ADR-0019 补齐。"
	case "staff":
		p.ProtoComment = "// Staff 是运营后台、门店端与骑手端的接入层契约占位：S0 只提供一条 Ping。\n// 三个端共用这一层，差异放在 proto 文件与路由前缀里（ADR-0019、ADR-0074）。"
	default:
		p.ProtoComment = "// " + title + " 是 " + name + " 服务的契约占位：S0 只提供一条 Ping。\n// 正式契约按 ARCH-flow-01 与各切片补齐。"
	}
	return p
}

func filesFor(p params) []file {
	files := []file{
		{filepath.Join("api", p.Name, "v1", p.Name+".proto"), "templates/proto.tmpl"},
		{filepath.Join("app", p.Layer, p.Name, "Makefile"), "templates/makefile.tmpl"},
		{filepath.Join("app", p.Layer, p.Name, "cmd", "main.go"), "templates/main.tmpl"},
		{filepath.Join("app", p.Layer, p.Name, "internal", "conf", "conf.go"), "templates/conf.tmpl"},
		{filepath.Join("app", p.Layer, p.Name, "internal", "biz", p.Name+".go"), "templates/biz.tmpl"},
		{filepath.Join("app", p.Layer, p.Name, "internal", "service", p.Name+".go"), "templates/service.tmpl"},
		{filepath.Join("app", p.Layer, p.Name, "internal", "server", "http.go"), "templates/server-http.tmpl"},
		{filepath.Join("app", p.Layer, p.Name, "internal", "wire", "app.go"), "templates/wire-app.tmpl"},
		{filepath.Join("app", p.Layer, p.Name, "internal", "wire", "providers.go"), "templates/wire-providers.tmpl"},
		{filepath.Join("app", p.Layer, p.Name, "internal", "wire", "wire.go"), "templates/wire-inject.tmpl"},
		{filepath.Join("deploy", "compose", "services", p.Name+".yml"), "templates/compose.tmpl"},
	}
	if p.Access {
		return append(files,
			file{filepath.Join("app", p.Layer, p.Name, "configs", "config.yaml"), "templates/config-access.tmpl"},
			file{filepath.Join("app", p.Layer, p.Name, "internal", "data", "client.go"), "templates/client.tmpl"},
		)
	}
	return append(files,
		file{filepath.Join("app", p.Layer, p.Name, "configs", "config.yaml"), "templates/config-service.tmpl"},
		file{filepath.Join("app", p.Layer, p.Name, "internal", "server", "grpc.go"), "templates/server-grpc.tmpl"},
		file{filepath.Join("app", p.Layer, p.Name, "internal", "data", "data.go"), "templates/data.tmpl"},
	)
}

func render(tmplPath string, p params) ([]byte, error) {
	b, err := templates.ReadFile(tmplPath)
	if err != nil {
		return nil, err
	}
	t, err := template.New(tmplPath).Parse(string(b))
	if err != nil {
		return nil, err
	}
	var sb strings.Builder
	if err := t.Execute(&sb, p); err != nil {
		return nil, err
	}
	return []byte(sb.String()), nil
}

func grown(root string) map[string]bool {
	out := map[string]bool{}
	b, err := os.ReadFile(filepath.Join(root, "tools", "kratos-kit", "grown.txt")) //nolint:gosec // 固定路径
	if err != nil {
		return out
	}
	for line := range strings.SplitSeq(string(b), "\n") {
		line = strings.TrimSpace(line)
		if line != "" && !strings.HasPrefix(line, "#") {
			out[line] = true
		}
	}
	return out
}

var (
	addrRe = regexp.MustCompile(`0\.0\.0\.0:(\d+)`)
	nameRe = regexp.MustCompile(`^[a-z][a-z0-9-]{1,40}$`)
)

// validateName 限制服务名只能是小写字母、数字与连字符：名称直接参与路径拼接，
// 不做白名单就等于把 --name 变成目录穿越入口。
func validateName(name string) error {
	if !nameRe.MatchString(name) {
		return fmt.Errorf("--name 只允许小写字母、数字、连字符（2–41 字符），收到 %q", name)
	}
	return nil
}

func portsFromConfig(root, layer, name string) (string, string, bool) {
	b, err := os.ReadFile(filepath.Join(root, "app", layer, name, "configs", "config.yaml")) //nolint:gosec // name 经 validateName
	if err != nil {
		return "", "", false
	}
	m := addrRe.FindAllStringSubmatch(string(b), -1)
	if len(m) == 0 {
		return "", "", false
	}
	httpPort := m[0][1]
	grpcPort := ""
	if len(m) > 1 {
		grpcPort = m[1][1]
	}
	return httpPort, grpcPort, true
}

func generateScaffold(o genOptions) error {
	if err := validateName(o.Name); err != nil {
		return err
	}
	t := o.Type
	if at, isAccess := accessType(o.Name); isAccess && t == "service" {
		t = at
	}
	if _, isAccess := accessType(t); !isAccess && t != "service" {
		return fmt.Errorf("--type 只能是 service|storefront|staff，收到 %q", t)
	}
	if err := generateScaffoldFiles(o.Root, o.Name, t, o.Module, o.HTTPPort, o.GRPCPort); err != nil {
		return err
	}
	return nil
}

func generateScaffoldFiles(root, name, typ, module, httpPort, grpcPort string) error {
	p := paramsFor(name, typ, module, httpPort, grpcPort)
	for _, f := range filesFor(p) {
		abs := filepath.Join(root, f.Path)
		if _, err := os.Stat(abs); err == nil {
			fmt.Printf("skip    %s (exists)\n", f.Path)
			continue
		}
		body, err := render(f.Tmpl, p)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(abs), 0o750); err != nil {
			return err
		}
		if err := os.WriteFile(abs, body, 0o644); err != nil {
			return err
		}
		fmt.Printf("create  %s\n", f.Path)
	}
	fmt.Printf("\n下一步：make gen && make build\n")
	return nil
}

func checkScaffold(o genOptions) error {
	if o.Name == "" && o.Proto != "" {
		t, err := loadProtoTarget(o.Root, o.Proto, o.Module)
		if err != nil {
			return err
		}
		o.Name = t.App
	}
	if o.Name == "" {
		return fmt.Errorf("%w: --check 需要 --name 或 --proto", errUsage)
	}
	if err := validateName(o.Name); err != nil {
		return err
	}
	t := o.Type
	if at, isAccess := accessType(o.Name); isAccess && t == "service" {
		t = at
	}
	httpPort, grpcPort, ok := portsFromConfig(o.Root, layerFor(t), o.Name)
	if !ok {
		httpPort, grpcPort = o.HTTPPort, o.GRPCPort
	}
	if n := check(o.Root, o.Name, t, o.Module, httpPort, grpcPort, grown(o.Root)[o.Name]); n > 0 {
		return fmt.Errorf("%s: %d 处不一致", o.Name, n)
	}
	fmt.Printf("kratos-kit: %s OK\n", o.Name)
	return nil
}

func checkAll(o genOptions) error {
	grownSet := grown(o.Root)
	bad := 0
	for _, layer := range []string{"service", "interface"} {
		entries, err := os.ReadDir(filepath.Join(o.Root, "app", layer))
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			return fmt.Errorf("读取 app/%s/ 失败: %w", layer, err)
		}
		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			n := e.Name()
			t, isAccess := accessType(n)
			if !isAccess {
				if layer == "interface" {
					fmt.Printf("UNKNOWN app/%s/%s（interface 层类型未注册）\n", layer, n)
					bad++
					continue
				}
				t = "service"
			}
			httpPort, grpcPort, ok := portsFromConfig(o.Root, layer, n)
			if !ok {
				fmt.Printf("MISSING app/%s/%s/configs/config.yaml\n", layer, n)
				bad++
				continue
			}
			bad += check(o.Root, n, t, o.Module, httpPort, grpcPort, grownSet[n])
		}
	}
	if bad > 0 {
		return fmt.Errorf("kratos-kit: %d 处不一致", bad)
	}
	fmt.Println("kratos-kit: OK（app/{service,interface} 骨架与模板一致）")
	return nil
}

func check(root, name, typ, module, httpPort, grpcPort string, isGrown bool) int {
	p := paramsFor(name, typ, module, httpPort, grpcPort)
	if isGrown {
		fmt.Printf("grown   app/%s/%s（已生长，跳过模板校验）\n", p.Layer, name)
		return 0
	}
	bad := 0
	for _, f := range filesFor(p) {
		abs := filepath.Join(root, f.Path)
		actual, err := os.ReadFile(abs) //nolint:gosec // 路径由仓库布局推出
		if err != nil {
			fmt.Printf("MISSING %s\n", f.Path)
			bad++
			continue
		}
		want, err := render(f.Tmpl, p)
		if err != nil {
			fmt.Printf("TEMPLATE %s: %v\n", f.Tmpl, err)
			bad++
			continue
		}
		if string(actual) != string(want) {
			fmt.Printf("DRIFT   %s（与模板不一致；如为有意生长，请加入 tools/kratos-kit/grown.txt）\n", f.Path)
			bad++
		}
	}
	return bad
}

func appDirs(root string) ([]string, error) {
	var out []string
	for _, layer := range []string{"service", "interface"} {
		entries, err := os.ReadDir(filepath.Join(root, "app", layer))
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			return nil, err
		}
		for _, e := range entries {
			if e.IsDir() {
				out = append(out, filepath.Join(root, "app", layer, e.Name()))
			}
		}
	}
	return out, nil
}

func runSQLC(root string) error {
	dirs, err := appDirs(root)
	if err != nil {
		return err
	}
	for _, d := range dirs {
		if _, err := os.Stat(filepath.Join(d, "sqlc.yaml")); err != nil {
			continue
		}
		rel, _ := filepath.Rel(root, d)
		fmt.Printf("===========> sqlc generate %s\n", rel)
		if err := runCommand(d, "sqlc", "generate"); err != nil {
			return err
		}
	}
	return nil
}

func runWire(root string) error {
	dirs, err := appDirs(root)
	if err != nil {
		return err
	}
	for _, d := range dirs {
		if _, err := os.Stat(filepath.Join(d, "internal", "wire", "wire.go")); err != nil {
			continue
		}
		rel, _ := filepath.Rel(root, d)
		fmt.Printf("===========> wire %s\n", rel)
		if err := runCommand(d, "wire", "./internal/wire"); err != nil {
			return err
		}
	}
	return nil
}
