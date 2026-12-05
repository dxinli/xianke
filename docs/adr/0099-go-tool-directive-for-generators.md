# ADR-0099 Go 生成器的版本权威收回 go.mod：`tool` 指令

**wire 与 Go proto 插件的版本只由 go.mod 决定**：用 Go 1.24 的 `tool` 指令钉住 `wire`、`protoc-gen-go`、`protoc-gen-go-grpc`、`protoc-gen-go-http`，`make gen` 用 `go tool <name>` 执行，`buf.gen.yaml` 用 `local: ["go", "tool", <name>]` 调用；mise.toml 不再安装这四个工具。

## 背景

- 此前 `wire` 的 CLI 由 mise.toml 安装、库由 go.mod 引入，两份 `v0.7.0` 靠人工对齐；`protoc-gen-go` / `protoc-gen-go-grpc` / `protoc-gen-go-http` 同样在 mise 里有独立版本，而对应库已在 go.mod。同一事实写两处，是铁律 11/12 的破口。
- 三个 Go 插件并不都是库的子包：`google.golang.org/protobuf/cmd/protoc-gen-go` 属于 protobuf 模块（版本随库），`google.golang.org/grpc/cmd/protoc-gen-go-grpc` 与 `github.com/go-kratos/kratos/cmd/protoc-gen-go-http/v3` 是独立 module（版本不随库）。这不改变结论：它们的版本同样应只写在 go.mod。
- Go 1.24 起 `tool` 指令把工具并入主 module 的依赖图，MVS 统一选版本（[go1.24 release notes](https://go.dev/doc/go1.24)、[ref/mod#go-mod-file-tool](https://go.dev/ref/mod#go-mod-file-tool)）。Go 维护者明确的设计原则是「工具与代码共用同一个 module graph」（golang/go#73968）。

## 决定

1. **只在主 module 加 `tool` 指令，不开 `tools/go.mod`**，只迁「版本已经重复」的四个工具；`buf`、`sqlc`、`goose`、`protoc-gen-openapi`、`golangci-lint` 留在 mise。迁移边界即「版本权威是否已出现两处」。
2. **三个 proto 插件与 wire 的版本显式 `require`**（由 `go get -tool <pkg>@<version>` 写入，`go mod tidy` 后位于 indirect 块）：它们的 module 可能不随库升级，不能让 MVS 从传递依赖里猜版本。`protoc-gen-go-http/v3` 与 `kratos/v3` 仍须同步升级（见 go.mod 头注释）。
3. **`buf.gen.yaml` / `buf.gen.config.yaml` 用 `local: ["go", "tool", <name>]`**，不写 shell 包装脚本。Go 版本由 `go.mod` 的 `toolchain` 行决定，`make setup` 校验实际选中的 toolchain，不再多一层间接。
4. **`go tool` 的名字取包路径最后一段（去掉主版本后缀）**：`.../protoc-gen-go-http/v3` → `protoc-gen-go-http`。若出现同名歧义，用完整包路径调用；当前四个名字互不冲突。
5. **不做 `go install tool`**：`go tool` 的结果缓存在 GOCACHE（Go 1.24+），`go install` 会往全局 `$GOBIN` 写二进制，与 mise 把二进制收在自己数据目录的做法冲突。`make setup` 只做 `go mod download`。
6. **校验与探测用 `go tool -n <包路径>`**：只解析不执行，退出码非零即失败；工具清单从 go.mod 的 `tool` 指令解析，不另抄一份名字，新增工具自动纳入校验。校验写在 `script/install-tools.sh`（`make setup` / `setup-check` 的唯一入口），不在 Makefile 里重复一遍。
7. **升级流程固定为单个工具显式升级**：`go get -tool <pkg>@<version>` → `make gen` → 提交生成物与 go.mod。`go get tool`（批量升级）不使用，因为它会把四个工具一起拔高到最新，违背逐次可审查。

## 后果

- 工具版本与库版本对齐后，`protoc-gen-go` 从 mise 固定值 `v1.36.11` 变为 protobuf 库的 `v1.36.12`：13 个 `*.pb.go` 的头注释版本行变化，生成逻辑无差异；`wire_gen.go` 与 `protoc-gen-go-grpc` 产物不变（后者独立 module 仍为 `v1.6.2`）。
- `go.sum` 增加工具自身的依赖（wire 的 `google/subcommands`、`golang.org/x/tools`、`x/mod` 等），`go test ./...` / `go vet ./...` 的构建图也会包含它们，但不会进入任何服务的二进制。
- `go tool` 首次构建工具需要编译，而后走 GOCACHE；CI 依赖 setup-go 的 `cache: true` 命中。冷缓存下 `make gen` 会比直接执行 mise 二进制慢，这是可接受的固定成本。
- **已知限制**：`go tool` 没有 `-mod` 参数，vendoring 时严格按 `vendor/` 解析，`GOFLAGS=-mod=mod` 无法绕过（golang/go#74408，NOT_PLANNED）。仓库当前不引入 `vendor/`；若将来引入，须同时 vendor 工具及其依赖。
- **已知限制**：工具并入主 module 后，升级一个工具可能通过 MVS 连带升级共享依赖并影响另一个工具（golang/go#73279，NOT_PLANNED），这是单 module 方案的代价，由逐工具升级 + `make gen` 漂移门禁兜住。
- **已知限制**：`go mod tidy` 不会删除不再使用的 `tool` 指令（golang/go#71819）；移除工具用 `go get -tool <pkg>@none`。
- `go list` / `go mod why` 不单独标识工具依赖（golang/go#70582），排查版本时以 go.mod 的 `tool` 块与 require 块为准。
- 引入 `tool` 指令要求 `go` 行 ≥ 1.24；本仓库已是 1.26。更旧的 toolchain 无法解析含 `tool` 指令的 go.mod。

## 考虑过的替代

- **只在主 module 迁 wire，protoc 插件留 mise**：仍有两处权威，且 `wire` 与 `protoc-gen-*` 的处理不一致；迁移边界不再清晰。
- **`tools/go.mod` 独立工具 module**：主 module 依赖图更干净，但多一个 module、多一层 `go -C tools` 调用；Go 官方唯一明示的原则是工具与代码共用 module graph，无官方 endorse 独立 module 的证据（仅 `-modfile` 机制可用且不支持 workspace）。当前四个工具都已与库同 module，收益为零。
- **包装脚本固定 `GOTOOLCHAIN`**：`go.mod` 的 `toolchain` 行已让 Go 自动选版本，`install-tools.sh` 也已校验，再包一层只是多一个事实源。
- **`go run <pkg>` 调用工具**：同样走 go.mod 版本，但每次都要解析包路径、无法用 `go tool` 的命名与 `-n` 探测，命令可读性更差。
- **把 buf/sqlc/goose 也迁进 `tool`**：它们不是库、mise 侧没有重复权威，迁入只会把 buf/sqlc 的庞大依赖图灌进主 module 的 go.sum 与测试构建图。

## 状态

Accepted，2026-12-05。修订 ADR-0023 中 `kratos-kit` 以外的生成编排部分；修订 `engineering-and-ops.md`「工具链版本唯一事实源」一条与 `delivery-and-repo.md`「代码生成」一条。
