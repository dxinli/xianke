// 分层 scaffold：--service/--biz/--data。与“新服务全量骨架”分开，
// 因为这里只补单个 app 缺失的层，不碰已生长的文件。
package main

import (
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
)

func generateLayers(o genOptions, t *appTarget) error {
	if o.Service {
		if err := generateServiceLayer(o, t); err != nil {
			return err
		}
	}
	if o.Biz {
		if err := generateBizLayer(o, t); err != nil {
			return err
		}
	}
	if o.Data {
		if err := generateDataLayer(o, t); err != nil {
			return err
		}
	}
	if o.Wire {
		if err := generateWire(o, t); err != nil {
			return err
		}
	}
	return nil
}

// ---------- service ----------

func serviceTypeName(s serviceInfo) string { return s.GoName + "Service" }

func generateServiceLayer(o genOptions, t *appTarget) error {
	for _, s := range t.Services {
		path := filepath.Join(t.Root, "app", t.Layer, t.App, "internal", "service", snake(s.GoName)+".go")
		if fileExists(path) {
			// 已存在的 service 文件只补缺失 RPC，不重写已有方法。
			have := receiverMethods(path, serviceTypeName(s))
			for _, m := range s.Methods {
				if have[m.Name] {
					continue
				}
				scaffold := filepath.Join(filepath.Dir(path), snake(t.App)+"_"+snake(s.GoName)+"_"+snake(m.Name)+"_scaffold.go")
				if fileExists(scaffold) {
					fmt.Printf("skip    %s (exists)\n", rel(t.Root, scaffold))
					continue
				}
				src := serviceMethodSource(t, s, m)
				if _, err := writeGoFile(scaffold, src); err != nil {
					return err
				}
				fmt.Printf("create  %s\n", rel(t.Root, scaffold))
			}
			continue
		}
		src := serviceFileSource(t, s, o.Biz)
		if _, err := writeGoFile(path, src); err != nil {
			return err
		}
		fmt.Printf("create  %s\n", rel(t.Root, path))
	}
	return nil
}

func serviceFileSource(t *appTarget, s serviceInfo, withBiz bool) string {
	var b strings.Builder
	b.WriteString("package service\n\nimport (\n\t\"context\"\n\n")
	fmt.Fprintf(&b, "\tv1 %q\n", t.ImportPath)
	if withBiz {
		fmt.Fprintf(&b, "\tbiz %q\n", t.Module+"/app/"+t.Layer+"/"+t.App+"/internal/biz")
	}
	b.WriteString(")\n\n")
	fmt.Fprintf(&b, "type %s struct {\n\tv1.Unimplemented%sServer\n", serviceTypeName(s), s.GoName)
	if withBiz {
		fmt.Fprintf(&b, "\tuc *biz.%sUsecase\n", s.GoName)
	}
	b.WriteString("}\n\n")
	if withBiz {
		fmt.Fprintf(&b, "func New%s(uc *biz.%sUsecase) *%s {\n\treturn &%s{uc: uc}\n}\n\n",
			serviceTypeName(s), s.GoName, serviceTypeName(s), serviceTypeName(s))
	} else {
		fmt.Fprintf(&b, "func New%s() *%s {\n\treturn &%s{}\n}\n\n",
			serviceTypeName(s), serviceTypeName(s), serviceTypeName(s))
	}
	fmt.Fprintf(&b, "var _ v1.%sServer = (*%s)(nil)\n", s.GoName, serviceTypeName(s))
	for _, m := range s.Methods {
		b.WriteString("\n")
		fmt.Fprintf(&b, "func (s *%s) %s(ctx context.Context, req *v1.%s) (*v1.%s, error) {\n\treturn &v1.%s{}, nil\n}\n",
			serviceTypeName(s), m.Name, m.Input, m.Output, m.Output)
	}
	return b.String()
}

func serviceMethodSource(t *appTarget, s serviceInfo, m methodInfo) string {
	var b strings.Builder
	b.WriteString("package service\n\nimport (\n\t\"context\"\n\n")
	fmt.Fprintf(&b, "\tv1 %q\n", t.ImportPath)
	b.WriteString(")\n\n")
	fmt.Fprintf(&b, "// %s 是 %s 的占位实现；补业务时把逻辑放进 internal/biz。\n", m.Name, s.GoName)
	fmt.Fprintf(&b, "func (s *%s) %s(ctx context.Context, req *v1.%s) (*v1.%s, error) {\n\treturn &v1.%s{}, nil\n}\n",
		serviceTypeName(s), m.Name, m.Input, m.Output, m.Output)
	return b.String()
}

func receiverMethods(path, recv string) map[string]bool {
	out := map[string]bool{}
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, path, nil, 0)
	if err != nil {
		return out
	}
	for _, d := range f.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok || fn.Recv == nil || len(fn.Recv.List) != 1 {
			continue
		}
		star, ok := fn.Recv.List[0].Type.(*ast.StarExpr)
		if !ok {
			continue
		}
		id, ok := star.X.(*ast.Ident)
		if ok && id.Name == recv {
			out[fn.Name.Name] = true
		}
	}
	return out
}

// ---------- biz ----------

func generateBizLayer(o genOptions, t *appTarget) error {
	dir := filepath.Join(t.Root, "app", t.Layer, t.App, "internal", "biz")
	path := filepath.Join(dir, snake(t.App)+".go")
	if fileExists(path) {
		fmt.Printf("skip    %s (exists)\n", rel(t.Root, path))
		return nil
	}
	// 老 app 的 biz 包可能已经有 TxManager（例如 platform 的 ping.go），不能重复声明。
	withTx := o.SQLC && !packageHasType(dir, "TxManager")
	src := bizSource(t, withTx)
	if _, err := writeGoFile(path, src); err != nil {
		return err
	}
	fmt.Printf("create  %s\n", rel(t.Root, path))
	return nil
}

func packageHasType(dir, name string) bool {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	fset := token.NewFileSet()
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".go") {
			continue
		}
		f, err := parser.ParseFile(fset, filepath.Join(dir, e.Name()), nil, 0)
		if err != nil {
			continue
		}
		for _, d := range f.Decls {
			gd, ok := d.(*ast.GenDecl)
			if !ok || gd.Tok != token.TYPE {
				continue
			}
			for _, spec := range gd.Specs {
				ts, ok := spec.(*ast.TypeSpec)
				if ok && ts.Name.Name == name {
					return true
				}
			}
		}
	}
	return false
}

func bizSource(t *appTarget, withTx bool) string {
	var b strings.Builder
	b.WriteString("package biz\n\n")
	if withTx {
		b.WriteString("import \"context\"\n\n")
		b.WriteString("// TxManager 由 data 层实现；biz 只依赖接口，不依赖 pgx。\n")
		b.WriteString("type TxManager interface {\n\tTx(context.Context, func(context.Context) error) error\n}\n\n")
	}
	for _, s := range t.Services {
		fmt.Fprintf(&b, "type %sUsecase struct {\n", s.GoName)
		if withTx {
			b.WriteString("\ttx TxManager\n")
		}
		b.WriteString("}\n\n")
		if withTx {
			fmt.Fprintf(&b, "func New%sUsecase(tx TxManager) *%sUsecase {\n\treturn &%sUsecase{tx: tx}\n}\n\n",
				s.GoName, s.GoName, s.GoName)
		} else {
			fmt.Fprintf(&b, "func New%sUsecase() *%sUsecase {\n\treturn &%sUsecase{}\n}\n\n",
				s.GoName, s.GoName, s.GoName)
		}
	}
	return b.String()
}

// ---------- data ----------

func generateDataLayer(o genOptions, t *appTarget) error {
	switch {
	case o.GRPC:
		return generateDataGRPC(t)
	case o.SQLC:
		return generateDataSQLC(o, t)
	default:
		return fmt.Errorf("--data 需要 --grpc 或 --sqlc")
	}
}

func generateDataGRPC(t *appTarget) error {
	path := filepath.Join(t.Root, "app", t.Layer, t.App, "internal", "data", "client.go")
	if fileExists(path) {
		fmt.Printf("skip    %s (exists)\n", rel(t.Root, path))
		return nil
	}
	src := `// Package data 里的下游 clients：接入层不做业务判断，只聚合调用。
// 出站依赖放 data，server 只放入站传输。
package data

import (
	"os"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

// Clients 汇总接入层依赖的下游 gRPC client。
type Clients struct {
	conn *grpc.ClientConn
}

// NewClients 建一个到下游的 gRPC 连接。target 先走环境变量，
// 后续接配置中心/服务发现时替换这里即可；保持无参是为了能被 wire 直接编排。
func NewClients() (*Clients, func(), error) {
	target := os.Getenv("XIANKE_GRPC_TARGET")
	if target == "" {
		target = "127.0.0.1:9000"
	}
	conn, err := grpc.NewClient(target, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return nil, nil, err
	}
	return &Clients{conn: conn}, func() { _ = conn.Close() }, nil
}
`
	if _, err := writeGoFile(path, src); err != nil {
		return err
	}
	fmt.Printf("create  %s\n", rel(t.Root, path))
	return nil
}

func generateDataSQLC(o genOptions, t *appTarget) error {
	base := filepath.Join(t.Root, "app", t.Layer, t.App)
	dataPath := filepath.Join(base, "internal", "data", "data.go")
	p := paramsFor(t.App, t.Type, t.Module, o.HTTPPort, o.GRPCPort)
	body, err := render("templates/data.tmpl", p)
	if err != nil {
		return err
	}
	if fileExists(dataPath) {
		fmt.Printf("skip    %s (exists)\n", rel(t.Root, dataPath))
	} else if _, err := writeGoFile(dataPath, string(body)); err != nil {
		return err
	} else {
		fmt.Printf("create  %s\n", rel(t.Root, dataPath))
	}

	sqlcPath := filepath.Join(base, "sqlc.yaml")
	if !fileExists(sqlcPath) {
		sqlc := `version: "2"
sql:
  - schema: "migrations"
    queries: "internal/data/queries"
    engine: "postgresql"
    gen:
      go:
        package: "sqlcgen"
        out: "internal/data/sqlcgen"
        sql_package: "pgx/v5"
`
		if err := writeFile(sqlcPath, []byte(sqlc)); err != nil {
			return err
		}
		fmt.Printf("create  %s\n", rel(t.Root, sqlcPath))
	} else {
		fmt.Printf("skip    %s (exists)\n", rel(t.Root, sqlcPath))
	}

	readme := filepath.Join(base, "internal", "data", "queries", "README.md")
	if !fileExists(readme) {
		txt := "# SQL 查询\n\n放 sqlc 的 `.sql` 文件；命名查询会生成 `internal/data/sqlcgen`。\n\n" +
			"写路径白名单仍手写 pgx（ADR-0022），不要把所有写操作塞进 sqlc。\n"
		if err := writeFile(readme, []byte(txt)); err != nil {
			return err
		}
		fmt.Printf("create  %s\n", rel(t.Root, readme))
	}

	if !hasSQL(filepath.Join(base, "internal", "data", "queries")) {
		fmt.Printf("note    %s 还没有 .sql；补查询后再跑 make gen（sqlc）\n", rel(t.Root, filepath.Join(base, "internal", "data", "queries")))
		return nil
	}
	if err := runCommand(base, "sqlc", "generate"); err != nil {
		return err
	}
	return nil
}

func hasSQL(dir string) bool {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".sql") {
			return true
		}
	}
	return false
}

// ---------- 小工具 ----------

func writeGoFile(abs, src string) (bool, error) {
	formatted, err := format.Source([]byte(src))
	if err != nil {
		return false, fmt.Errorf("gofmt %s: %w", abs, err)
	}
	return true, writeFile(abs, formatted)
}

func writeFile(abs string, body []byte) error {
	if err := os.MkdirAll(filepath.Dir(abs), 0o750); err != nil {
		return err
	}
	if err := os.WriteFile(abs, body, 0o644); err != nil {
		return err
	}
	return nil
}

func rel(root, path string) string {
	r, err := filepath.Rel(root, path)
	if err != nil {
		return path
	}
	return filepath.ToSlash(r)
}
