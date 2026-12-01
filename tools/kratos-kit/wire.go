// wire provider 编排：只增不减，避免把已有依赖从图里删掉。
package main

import (
	"fmt"
	"go/format"
	"os"
	"path/filepath"
	"strings"
)

func generateWire(o genOptions, t *appTarget) error {
	path := filepath.Join(t.Root, "app", t.Layer, t.App, "internal", "wire", "wire.go")
	if !fileExists(path) {
		return fmt.Errorf("%s 不存在：新 app 请先用 --name 生成全量骨架", rel(t.Root, path))
	}
	b, err := os.ReadFile(path) //nolint:gosec // 仓库内固定路径
	if err != nil {
		return err
	}
	src := string(b)
	open := strings.Index(src, "wire.Build(")
	if open < 0 {
		return fmt.Errorf("%s 里没有 wire.Build(...)", rel(t.Root, path))
	}
	start := open + len("wire.Build(")
	closeIdx := matchingParen(src, open+len("wire.Build"))
	if closeIdx < 0 {
		return fmt.Errorf("%s 的 wire.Build(...) 括号不匹配", rel(t.Root, path))
	}
	body := src[start:closeIdx]
	have := map[string]bool{}
	var args []string
	for _, a := range splitTopLevel(body, ',') {
		a = strings.TrimSpace(a)
		if a == "" {
			continue
		}
		args = append(args, a)
		have[a] = true
	}
	added := 0
	for _, p := range desiredProviders(o, t) {
		if have[p] {
			continue
		}
		args = append(args, p)
		have[p] = true
		added++
		fmt.Printf("wire    %s += %s\n", rel(t.Root, path), p)
	}
	if added == 0 {
		fmt.Printf("skip    %s (providers 已齐)\n", rel(t.Root, path))
		return nil
	}
	var b2 strings.Builder
	b2.WriteString(src[:start])
	b2.WriteString("\n\t")
	b2.WriteString(strings.Join(args, ",\n\t"))
	b2.WriteString(",\n")
	b2.WriteString(src[closeIdx:])
	src = ensureImports(b2.String(), providerImports(o, t))
	formatted, err := format.Source([]byte(src))
	if err != nil {
		return fmt.Errorf("gofmt %s: %w\n%s", rel(t.Root, path), err, src)
	}
	if err := os.WriteFile(path, formatted, 0o644); err != nil {
		return err
	}
	fmt.Printf("update  %s (+%d providers)\n", rel(t.Root, path), added)
	return nil
}

func desiredProviders(o genOptions, t *appTarget) []string {
	var p []string
	p = append(p, "provideServerHTTP")
	if t.Layer == "service" {
		p = append(p, "provideServerGRPC")
	}
	if o.SQLC {
		p = append(p, "provideData", "data.NewData", "wire.Bind(new(biz.TxManager), new(*data.Data))")
	}
	if o.GRPC {
		p = append(p, "data.NewClients")
	}
	if o.Biz {
		for _, s := range t.Services {
			if serviceUsesBiz(t, s) {
				p = append(p, "biz.New"+s.GoName+"Usecase")
			}
		}
	}
	for _, s := range t.Services {
		p = append(p, "service.New"+s.GoName+"Service")
	}
	p = append(p, "server.NewHTTPServer")
	if t.Layer == "service" {
		p = append(p, "server.NewGRPCServer")
	}
	p = append(p, "newApp")
	return p
}

// serviceUsesBiz 判断已有 service 是否真的注入 *biz.<Go>Usecase；
// 老 app 可能用别的 usecase（例如 platform 的 PingUsecase），别往 wire 图里塞未使用 provider。
func serviceUsesBiz(t *appTarget, s serviceInfo) bool {
	path := filepath.Join(t.Root, "app", t.Layer, t.App, "internal", "service", snake(s.GoName)+".go")
	b, err := os.ReadFile(path) //nolint:gosec // 仓库内固定布局
	if err != nil {
		return true // 文件还没生成，按“会注入”处理
	}
	return strings.Contains(string(b), "biz."+s.GoName+"Usecase")
}

func providerImports(o genOptions, t *appTarget) []string {
	var paths []string
	base := t.Module + "/app/" + t.Layer + "/" + t.App + "/internal/"
	providers := desiredProviders(o, t)
	has := func(prefix string) bool {
		for _, p := range providers {
			if strings.Contains(p, prefix) {
				return true
			}
		}
		return false
	}
	if has("biz.") {
		paths = append(paths, base+"biz")
	}
	if has("data.") {
		paths = append(paths, base+"data")
	}
	if has("wire.") {
		paths = append(paths, "github.com/google/wire")
	}
	paths = append(paths, base+"server", base+"service")
	return paths
}

// matchingParen 返回从 open 处开始的 '(' 对应的 ')' 下标。
func matchingParen(s string, open int) int {
	depth := 0
	for i := open; i < len(s); i++ {
		switch s[i] {
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

func splitTopLevel(s string, sep byte) []string {
	var out []string
	depth := 0
	start := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			depth--
		case sep:
			if depth == 0 {
				out = append(out, s[start:i])
				start = i + 1
			}
		}
	}
	out = append(out, s[start:])
	return out
}

func ensureImports(src string, paths []string) string {
	missing := make([]string, 0, len(paths))
	for _, p := range paths {
		if !strings.Contains(src, `"`+p+`"`) {
			missing = append(missing, p)
		}
	}
	if len(missing) == 0 {
		return src
	}
	var block strings.Builder
	for _, p := range missing {
		fmt.Fprintf(&block, "\t%q\n", p)
	}
	idx := strings.Index(src, "import (")
	if idx < 0 {
		// 已有单行 import：把它并进新 import 块，避免生成两个 import 声明。
		if single := strings.Index(src, "import \""); single >= 0 {
			nl := strings.Index(src[single:], "\n")
			if nl < 0 {
				return src
			}
			nl += single
			existing := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(src[single:nl]), "import"))
			return src[:single] + "import (\n\t" + existing + "\n" + block.String() + ")\n" + src[nl+1:]
		}
		nl := strings.Index(src, "\n")
		if nl < 0 {
			return src
		}
		return src[:nl+1] + "\nimport (\n" + block.String() + ")\n" + src[nl+1:]
	}
	end := strings.Index(src[idx:], ")")
	if end < 0 {
		return src
	}
	end += idx
	return src[:end] + block.String() + src[end:]
}
