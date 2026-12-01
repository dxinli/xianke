# 只生成七类代码，其余手写

代码生成限定为七类，生成器全部放 `tools/`，入口统一为 `go generate`（根 `Makefile` 只做 `make gen` 转发）：

1. proto → Go / TS / openapi：buf 双模板（`buf.gen.yaml` 出 Go 到 `api/<svc>/v1`，`buf.gen.config.yaml` 出 `internal/conf`），TS 产物落 `clients/packages/api-client/src/gen`。
2. `wire` 依赖注入：每服务 `internal/wire/{wire.go,wire_gen.go}`。
3. 业务错误码：`protoc-gen-go-errors` 从 proto enum 生成，**禁止手写 string 错误码**。
4. 配置 schema：从 `configs/schema.yaml` 生成 Go 常量与 `Validate()`（类型/范围/默认值），保证 ADR-0020 的「文档写了范围、代码真的校验」。
5. 状态机转移表测试骨架：从转移表常量生成覆盖全部 `(from, to)` 的表驱动测试，新增状态漏测会直接编译失败。
6. 新服务脚手架 `tools/kratos-gen`（`--name trade --type service|storefront|staff`）：生成**全量分层骨架**（落在 `app/<layer>/<svc>`）——`api/<svc>/v1/<svc>.proto` 占位契约、一行 Makefile、`cmd/main.go`（Kratos 配置一次读 + `applyEnv` + `wire.InitializeApp` + `app.Run`）、`configs/config.yaml`、`internal/conf`（`Bootstrap`/`Server`/`Data` + `Validate()`）、`internal/biz`（`<Title>Usecase`）、`internal/service`（实现生成的传输接口）、`internal/server/{http.go,grpc.go}`、`internal/wire/{app.go,providers.go,wire.go}`、`internal/data/data.go`（pgxpool + 可选 DSN + `Tx`）、`deploy/compose/services/<svc>.yml`。接入层类型（`storefront`/`staff`）不生成 pgx 的 `data.go` 与 gRPC server，但生成 `internal/data/client.go`（下游 client 空壳，出站依赖归 data，见 ADR-0021）。骨架期 `data` 不进 wire 图（biz 尚无仓储端口，wire 会报未使用 provider），首个业务切片接仓储时一并接图。生成器同时是**一致性守卫**：`--check-all` 逐字节比对 `app/{service,interface}/*` 与模板，`make gen` 第一步跑它；有意生长（如 `platform`）登记在 `tools/kratos-gen/grown.txt` 并整体跳过模板校验。
7. `sqlc`：从 `app/service/<svc>/migrations` 生成 `app/service/<svc>/internal/data/sqlcgen/`（读查询与简单 CRUD 的类型化函数），`sqlc.yaml` 每服务一个 package，静态解析、不连库。

生成物**入库**，CI 跑 `make gen && git diff --exit-code` 做漂移检测。

**明确不生成**：Repo/DAO 抽象层（sqlc 只生成查询函数，Repo 接口与 `data` 里的实现包装手写，见 ADR-0022）、写路径白名单语句（库存条件更新、账本、状态守卫等必须写成可评审的手写 SQL）、HTTP handler（接入层的字段裁剪是判断而非模板）、状态机守卫本身（安全关键，手写并逐条测试）。

## Considered Options

- **生成 DAO 与仓储抽象**：省样板，但把 SQL 变成模板输出，条件更新与影响行数检查会被抹平。
- **生成 handler**：每个端点的 view model 裁剪都不同，模板只能产出骨架，后续改动反而要对抗模板。
- **生成物不入库**（如 wjs1152283574/kratos-monorepo 把 `gen/` gitignore）：仓库更干净，但 clone 后不跑生成就无法编译与跳转，AI 调试循环每次多一步。

## Consequences

- 改 proto 的人必须跑 `make gen`，否则 CI 失败；这条要在贡献说明里写清楚。
- 生成器本身要有 golden test（输入固定 → 输出与期望逐字一致），否则生成器坏了没人知道。
- `tools/` 只被 `go run`，不得被 `app/**` import（ADR-0021 的 depguard 规则三）。
