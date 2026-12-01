package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"unicode"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/types/descriptorpb"
)

type appTarget struct {
	Root       string
	Module     string
	App        string
	Layer      string
	Type       string
	ImportPath string
	Package    string
	ProtoFile  string
	Services   []serviceInfo
}

type serviceInfo struct {
	GoName  string
	Methods []methodInfo
}

type methodInfo struct {
	Name   string
	Input  string
	Output string
}

func loadProtoTarget(root, protoPath, module string) (*appTarget, error) {
	rootAbs, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	abs := protoPath
	if !filepath.IsAbs(abs) {
		abs = filepath.Join(rootAbs, protoPath)
	}
	abs, err = filepath.Abs(abs)
	if err != nil {
		return nil, err
	}
	rel, err := filepath.Rel(rootAbs, abs)
	if err != nil || strings.HasPrefix(rel, "..") {
		return nil, fmt.Errorf("--proto 必须在仓库根下：%s", protoPath)
	}
	rel = filepath.ToSlash(rel)
	parts := strings.Split(rel, "/")
	if len(parts) < 4 || parts[0] != "api" || parts[2] != "v1" {
		return nil, fmt.Errorf("--proto 必须位于 api/<app>/v1/ 下：%s", rel)
	}
	app := parts[1]
	if err := validateName(app); err != nil {
		return nil, err
	}
	descriptorName := strings.Join(parts[1:], "/")

	tmp, err := os.CreateTemp("", "kratos-kit-*.bin")
	if err != nil {
		return nil, err
	}
	tmpName := tmp.Name()
	_ = tmp.Close()
	defer func() { _ = os.Remove(tmpName) }()

	if err := runCommand(rootAbs, "buf", "build", "-o", tmpName); err != nil {
		return nil, fmt.Errorf("buf build: %w", err)
	}
	b, err := os.ReadFile(tmpName) //nolint:gosec // 自建临时文件
	if err != nil {
		return nil, err
	}
	var fds descriptorpb.FileDescriptorSet
	if err := proto.Unmarshal(b, &fds); err != nil {
		return nil, fmt.Errorf("解析 buf descriptor: %w", err)
	}
	files, err := protodesc.NewFiles(&fds)
	if err != nil {
		return nil, fmt.Errorf("解析 proto 依赖: %w", err)
	}
	fd, err := files.FindFileByPath(descriptorName)
	if err != nil {
		return nil, fmt.Errorf("descriptor 中找不到 %s: %w", descriptorName, err)
	}

	goPackage := ""
	if opts, ok := fd.Options().(*descriptorpb.FileOptions); ok {
		goPackage = opts.GetGoPackage()
	}
	importPath := goPackage
	pkgName := "v1"
	if i := strings.Index(goPackage, ";"); i >= 0 {
		importPath = goPackage[:i]
		pkgName = goPackage[i+1:]
	}
	if importPath == "" {
		importPath = module + "/api/" + app + "/v1"
	}

	layer, typ := "service", "service"
	if fileExists(filepath.Join(rootAbs, "app", "interface", app)) {
		layer = "interface"
		typ = app
		if _, ok := accessType(app); !ok {
			typ = "staff"
		}
	} else if !fileExists(filepath.Join(rootAbs, "app", "service", app)) {
		return nil, fmt.Errorf("app 不存在：app/service/%s 或 app/interface/%s；新服务请先用 --name 全量生成", app, app)
	}

	t := &appTarget{
		Root:       rootAbs,
		Module:     module,
		App:        app,
		Layer:      layer,
		Type:       typ,
		ImportPath: importPath,
		Package:    pkgName,
		ProtoFile:  rel,
	}
	for i := 0; i < fd.Services().Len(); i++ {
		sd := fd.Services().Get(i)
		s := serviceInfo{GoName: string(sd.Name())}
		for j := 0; j < sd.Methods().Len(); j++ {
			md := sd.Methods().Get(j)
			if md.IsStreamingClient() || md.IsStreamingServer() {
				return nil, fmt.Errorf("暂不支持 streaming RPC：%s.%s", s.GoName, md.Name())
			}
			in := md.Input()
			out := md.Output()
			if in.ParentFile().Path() != descriptorName || out.ParentFile().Path() != descriptorName {
				return nil, fmt.Errorf("暂只支持同文件 message：%s(%s) -> %s", md.Name(), in.FullName(), out.FullName())
			}
			s.Methods = append(s.Methods, methodInfo{
				Name:   string(md.Name()),
				Input:  string(in.Name()),
				Output: string(out.Name()),
			})
		}
		t.Services = append(t.Services, s)
	}
	if len(t.Services) == 0 {
		return nil, fmt.Errorf("%s 里没有 service；无法生成 service/biz 骨架", rel)
	}
	return t, nil
}

func runBuf(root string) error {
	if err := runCommand(root, "buf", "generate"); err != nil {
		return err
	}
	if err := runValidate(root); err != nil {
		return err
	}
	return runOpenAPI(root)
}

// runOpenAPI 单独跑 openapi 模板：公开文档只由接入层（storefront/staff）生成，
// 服务层 RPC 不进公开文档（ADR-0073、04-api API-in-01）。模板用 inputs.paths
// 白名单限定，不能把 openapi 插件放回 buf.gen.yaml——那会扫全部 proto。
func runOpenAPI(root string) error {
	return runCommand(root, "buf", "generate", "--template", "buf.gen.openapi.yaml")
}

// runValidate 单独跑 validate 模板。protoc-gen-validate 按文件生成，
// 纯枚举的 error_reason.proto 会被它产出一个只有 import 防护的空桩，
// 所以在模板级把这类文件从 validate 的输入里排除（ADR-0094）。
func runValidate(root string) error {
	args := []string{"generate", "--template", "buf.gen.validate.yaml"}
	protos, err := filepath.Glob(filepath.Join(root, "api", "*", "v1", "error_reason.proto"))
	if err != nil {
		return err
	}
	for _, p := range protos {
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		args = append(args, "--exclude-path", filepath.ToSlash(rel))
	}
	return runCommand(root, "buf", args...)
}

func runCommand(dir, name string, args ...string) error {
	if _, err := exec.LookPath(name); err != nil {
		return fmt.Errorf("找不到 %s（先 make setup；或把 mise 的 bin 加进 PATH）", name)
	}
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s %s: %w", name, strings.Join(args, " "), err)
	}
	return nil
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func snake(s string) string {
	var b strings.Builder
	for i, r := range s {
		if unicode.IsUpper(r) {
			if i > 0 {
				b.WriteByte('_')
			}
			b.WriteRune(unicode.ToLower(r))
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}
