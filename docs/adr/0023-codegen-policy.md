# 只生成七类代码，其余手写

代码生成限定为七类。**生成逻辑不写进 Makefile**：Makefile 只做编排（`make gen` → `gen.run` 依次执行 buf 两份模板、各服务 sqlc、wire），生成器实现与插件配置分别在 `buf.gen.yaml` / `buf.gen.config.yaml`（proto 插件）、各服务 `sqlc.yaml` 与 wire 配置里。`tools/kratos-kit` 已随仓库收敛为 `staff`+`fulfillment` 原型而移除，脚手架由该原型抽象。

1. proto → Go / TS / openapi：生成由两个模板组成，每份用 `inputs` 限定模块，避免跨模块产物落错目录——`buf.gen.yaml` 只取 `inputs.directory: api`，插件串起 `local` 的 `protoc-gen-go`、`protoc-gen-go-grpc`、`protoc-gen-go-http`、`protoc-gen-es`（TS 落 `clients/packages/types/src/gen`，`include_imports: true` 保证相对路径依赖文件一起生成）与 `protoc-gen-openapi`；`protoc-gen-es` 由 pnpm 装在 `clients/packages/types`，版本锁在该包 `package.json`（Node/pnpm 与 Go 一样本机安装，不纳入 mise）；OpenAPI 用插件级 `types: ["staff.v1.**", "storefront.v1.**"]` 限定接入层，`strategy: all` 在 `docs/openapi/openapi.yaml` 产出 OpenAPI 3.0（`fq_schema_naming=true`、`default_response=false`、`title=xianke-api`、`version=1.0.0`），公开文档只暴露接入层（ADR-0073）。启动配置的 `internal/conf/conf.proto` 用独立的 `buf.gen.config.yaml`（`inputs.directory: app`，只跑 `protoc-gen-go`），由 `make gen` 的第二份模板执行。两份模板按模块分工；OpenAPI 不单独开模板，靠插件级 `types` 裁剪。校验**不生成代码**：proto 里写 `buf.validate.field`（CEL），运行时由 `pkg/validation` 的 protovalidate 中间件执行（ADR-0098）。
2. `wire` 依赖注入：每服务 `cmd/wire.go` + `cmd/wire_gen.go`（`package main`，与 kratos-layout 一致；不再有 `internal/wire` 包和 `providers.go`）；`wireApp(*conf.Server, *conf.Data 或 *conf.Clients, *slog.Logger)` 只聚合各层 `ProviderSet`（`wire.Build(server.ProviderSet, data.ProviderSet, biz.ProviderSet, service.ProviderSet, newApp)`），`ProviderSet` 与构造器同包，新增构造器只改本层，`wire.go` 不动；`newApp` 在 `cmd/main.go`，server 构造器收 `*conf.Server` 自己取 http/grpc。当前脚手架仍生成 `internal/wire/{wire.go,app.go}` + `providers.go` 与逐条 `wire.Build`；试点 `staff`/`fulfillment` 已前移到 `cmd/wire.go`，`make gen` 对两种布局都执行 wire（有 `cmd/wire.go` 就覆盖 `cmd/wire_gen.go`），模板与 `kratos-kit --wire` 待统一。
3. 业务错误码：客户端会分支的业务 reason 才登记每服务 `api/<svc>/v1/error_reason.proto` 的 `ErrorReason` 朴素 enum，由 `protoc-gen-go` 生成常量；传输/内部 reason 可以是文件内错误守卫的稳定字面量，不强制进 enum，也不设 reason 字面量 CI 守卫（ADR-0094）。不使用 `protoc-gen-go-errors`，不 vendor 选项 proto；error_reason 是纯 enum，主模板直接生成常量，不需要任何 `--exclude-path` 排除列表。
4. 配置 schema：每个服务在 `app/<layer>/<svc>/configs/schema.yaml` 声明自己的键；`tools/configgen` 汇总全部服务，生成 `pkg/configschema` 的键常量、类型化读取、`Validate()`、`Resolve()` 与元数据。`platform` 用同一份生成物做发布校验，服务用同一份做运行期校验；不生成承载全部键的大结构体。
5. 状态机转移表测试骨架：从转移表常量生成覆盖全部 `(from, to)` 的表驱动测试，新增状态漏测会直接编译失败。
6. 新服务脚手架 `tools/kratos-kit gen --name trade --type service|storefront|staff`：生成**全量分层骨架**（落在 `app/<layer>/<svc>`；wire 部分的目标形态见下，模板差异见本条 2）——`api/<svc>/v1/<svc>.proto` 占位契约、一行 Makefile、`cmd/main.go`（Kratos 配置一次读 + `wireApp` + `app.Run` + `newApp`；当前模板仍生成过渡性的 `applyEnv`，试点 `staff` / `fulfillment` 已改为 `env.NewSource` + `${KEY:default}` 占位符，脚手架待统一）、`configs/config.yaml`、`internal/conf/conf.proto`（启动配置结构，`buf.gen.config.yaml` 生成 `conf.pb.go`）、`internal/conf`（手写 `Bootstrap`/`Server`/`Data` + `Validate()`（调 protovalidate，ADR-0098））、`internal/biz`（`<Title>Usecase`）、`internal/service`（实现生成的传输接口）、`internal/server/{http.go,grpc.go}`、`cmd/wire.go`/`wire_gen.go`（组合根；模板当前仍出 `internal/wire/{wire.go,app.go}` + `providers.go`，试点已前移，见本条 2）、`internal/data/data.go`（pgxpool + 可选 DSN + `Tx`）、`deploy/compose/services/<svc>.yml`。接入层类型（`storefront`/`staff`）不生成 pgx 的 `data.go` 与 gRPC server，但生成 `internal/data/client.go`（下游 client 空壳，出站依赖归 data；试点 `staff` 已生长为每下游一个文件 + 独立连接，见 ADR-0021，脚手架待统一）。骨架期 `data` 不进 wire 图（biz 尚无仓储端口，wire 会报未使用 provider），首个业务切片接仓储时一并接图。生成器同时是**一致性守卫**：`--check-all` 逐字节比对 `app/{service,interface}/*` 与模板（kratos-kit 完成前不参与 `make gen`）；有意生长（如 `platform`）登记在 `tools/kratos-kit/grown.txt` 并整体跳过模板校验。
7. `sqlc`：从 `app/service/<svc>/migrations` 生成 `app/service/<svc>/internal/data/sqlcgen/`（读查询与简单 CRUD 的类型化函数），`sqlc.yaml` 每服务一个 package，静态解析、不连库。

生成物**入库**，CI 跑 `make gen && git diff --exit-code` 做漂移检测；proto 改动会同时刷新 Go、OpenAPI 与 TS 产物，任何一份漂移都会被拦住。

**明确不生成**：Repo/DAO 抽象层（sqlc 只生成查询函数，Repo 接口与 `data` 里的实现包装手写，见 ADR-0022）、写路径白名单语句（库存条件更新、账本、状态守卫等必须写成可评审的手写 SQL）、HTTP handler（接入层的字段裁剪是判断而非模板）、状态机守卫本身（安全关键，手写并逐条测试）。

## Considered Options

- **生成 DAO 与仓储抽象**：省样板，但把 SQL 变成模板输出，条件更新与影响行数检查会被抹平。
- **生成 handler**：每个端点的 view model 裁剪都不同，模板只能产出骨架，后续改动反而要对抗模板。
- **生成物不入库**（如 wjs1152283574/kratos-monorepo 把 `gen/` gitignore）：仓库更干净，但 clone 后不跑生成就无法编译与跳转，AI 调试循环每次多一步。

## Consequences

- 改 proto 的人必须跑 `make gen`，否则 CI 失败；这条要在贡献说明里写清楚。
- 生成器本身要有 golden test（输入固定 → 输出与期望逐字一致），否则生成器坏了没人知道。
- `tools/` 只被 `go run`，不得被 `app/**` import（ADR-0021 的 depguard 规则三）。
