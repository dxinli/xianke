# 单 module 大仓，`app/` + `api/` + `clients/`，边界由 lint 焊

后端目录采用 Kratos 心智：`app/<layer>/<svc>`（服务实现，含 `cmd/`、`configs/`、`internal/{conf,server,service,biz,data}`；领域服务另有 `migrations/`）与 `api/<svc>/v1`（proto 契约与生成的 Go 代码同目录）。Kratos 把应用分成两类，目录也照此分层：`app/service/<svc>` 是领域服务（trade/catalog/fulfillment/member/platform），`app/interface/<svc>` 是 BFF/接入层（storefront/staff）。接入层的 `internal/server` 只放入站传输，出站的下游 client 归 `internal/data`（`server` 是入站、`client` 是出站，不混在一起）。`data` 的文件与命名见下节；接入层一个**下游 RPC service** 一个适配器文件（`store.go`、`queue.go`…），每个适配器各自持有一条 gRPC 连接，`Data` 只负责组装与统一关闭；新增下游 RPC service = 新增文件 + `Data` 加一个字段。C 端与后台前端放 `clients/{storefront,admin,rider,store}`，共享 TS 包放 `clients/packages/`（`types`/`api-client`/`capabilities`），机制库放 `pkg/`，生成器放 `tools/`，部署放 `deploy/`。

**整个后端只有一个 `go.mod`。** 服务边界不靠 module，靠 `depguard` 三条规则焊死：① `app/<layer>/<svc>/**` 不许 import 另一个 `app/*/*/internal/**`；② `pkg/**` 不许 import `app/**`；③ `tools/**` 不许被 `app/**` import。

`internal` 保持 Kratos 三段：`service`（传输层，只做参数校验与协议转换）→ `biz`（用例与纯逻辑：状态机转移表、`Price`、规则裁决）→ `data`（pgx 仓储与 outbox 写入）。**不加 `domain` 或 `model` 层**：DB 行结构放 `data` 内部，领域逻辑本来就在 `biz` 里。

构建入口：根 `Makefile` 是唯一入口，按主题拆在 `script/make-rules/*.mk`（`common/tools/golang/gen/check/deploy/unit`），根只做一行转发与 `##` 帮助；单元列表用 `app/service/*/` 与 `app/interface/*/` 通配自动发现；`script/make-rules/unit.mk` 提供每个单元能独立跑的 `build/test/fmt/vet/run/env`（构建产物统一 `_output/bin`）；`clean` 与 `migrate` 不在单元层——`clean-<svc>`/`migrate-<svc>` 由主题文件提供可注入单元的形态（`golang.mk` 的 `go.clean.%`、`deploy.mk` 的 `deploy.migrate.%`，迁移带 goose/DSN 守卫），根 `Makefile` 转发，每个 `app/<layer>/<svc>/Makefile` 只有一行 `include ../../../script/make-rules/unit.mk`；全量编排仍在根 `Makefile`。迁移跟库走：`app/service/<svc>/migrations/*.sql`（只有领域服务有迁移），`make migrate-<svc>`。`configs/config.yaml` 只放**启动配置**的结构与不敏感默认值（监听地址、超时、日志级别），不含业务配置键；DSN/支付密钥/MQ 口令一律走环境变量。

## 数据层文件与命名

`internal/data` 的文件与命名只有这一份正文；服务侧与接入层用同一形态。

- **一个适配目标一个文件**：服务侧按聚合/Repo（`store.go`）；接入层按**下游 RPC service**（`fulfillment.v1.StoreService` → `store.go`）。文件内同时放适配器/仓储实现与 `toBiz<X>` 转换，不再拆 `client.go`、`convert.go`、`store_convert.go`。
- **`data.go` 只做装配**：package 注释、`Data`、`NewData`、`Close`、`ProviderSet`；不放具体查询或下游方法。
- **类型不导出、构造器返回 biz 接口**：`storeRepo`（小写）；`New<X>Repo(d *Data) biz.<X>Repo`，不再用 `wire.Bind`。接入层的连接由 `Data` 持有：`NewData` 建立、`Close` 关闭。
- **转换函数是包级函数**：data 侧 `toBiz<X>`（存储行或下游 proto → biz），service 侧 `toProto<X>`（biz → DTO）。不在 DTO/DO 上挂转换方法：跨包类型定义不了方法，且会把传输依赖带进 biz。
- **同名升级规则**：两个下游暴露同名 RPC service 时，文件名升级为 `<downstream>_<service>.go`（如 `fulfillment_store.go`），类型加下游前缀；当前没有冲突，保持 `store.go`。
- 业务错误由 `biz` 定义（含 `ErrScopeEncode` 这类内部失败守卫），`data` 只翻译基础设施错误或原样上抛（ADR-0094）。

## Considered Options

- **每服务独立 `go.mod` + `go.work`**（如 arixbit/kratos-shop）：边界由 module 图天然保证，但 `kratos`/`pgx`/`wire` 版本会漂移，改一个共享包要动 N 个 module，跨服务重构成本在单人维护下被放大。
- **保留 `server/<svc>` + `proto/` 的私有命名**：每新增一个服务都要在「我们的叫法」与「Kratos 的叫法」之间翻译一次，模板、buf 配置、生成器都得跟着造两套。
- **每服务 `api/` 内嵌**（arixbit 的形态）：契约散落在各服务目录，跨语言（TS）生成要遍历全仓库。

## Consequences

- `go test ./...` 与 `go build ./...` 永远是全量，CI 不做增量；这是单 module 的固有代价，接受。
- 目录改名成本很高，所以布局一旦定下就要按 `depguard` 与新服务模板执行，避免第 7 个服务和第 1 个长得不一样。
- `depguard` 是唯一的结构防线，必须进 CI；人工 review 不承担这个职责。
