# 单 module 大仓，`app/` + `api/` + `clients/`，边界由 lint 焊

后端目录采用 Kratos 心智：`app/<svc>`（服务实现，含 `cmd/`、`configs/`、`internal/{conf,server,service,biz,data}`、`migrations/`）与 `api/<svc>/v1`（proto 契约与生成的 Go 代码同目录）。C 端与后台前端放 `clients/{miniapp,admin-web,rider-h5,store-android}`，共享 TS 包放 `packages/`，机制库放 `pkg/`，生成器放 `tools/`，部署放 `deploy/`。

**整个后端只有一个 `go.mod`。** 服务边界不靠 module，靠 `depguard` 三条规则焊死：① `app/<svc>/**` 不许 import 另一个 `app/*/internal/**`；② `pkg/**` 不许 import `app/**`；③ `tools/**` 不许被 `app/**` import。

`internal` 保持 Kratos 三段：`service`（传输层，只做参数校验与协议转换）→ `biz`（用例与纯逻辑：状态机转移表、`Price`、规则裁决）→ `data`（pgx 仓储与 outbox 写入）。**不加 `domain` 或 `model` 层**：DB 行结构放 `data` 内部，领域逻辑本来就在 `biz` 里。

构建入口：根 `Makefile` 是唯一入口，服务列表用 `ls -d app/*/` 自动发现；`makefile.svc` 提供共享目标，每个 `app/<svc>/Makefile` 只有两行 `APP_NAME := trade` + `include ../../makefile.svc`。迁移跟库走：`app/<svc>/migrations/*.sql`，`make migrate-<svc>`。`configs/config.yaml` 只放结构与不敏感默认值，DSN/支付密钥/MQ 口令一律走环境变量。

## Considered Options

- **每服务独立 `go.mod` + `go.work`**（如 arixbit/kratos-shop）：边界由 module 图天然保证，但 `kratos`/`pgx`/`wire` 版本会漂移，改一个共享包要动 N 个 module，跨服务重构成本在单人维护下被放大。
- **保留 `server/<svc>` + `proto/` 的私有命名**：每新增一个服务都要在「我们的叫法」与「Kratos 的叫法」之间翻译一次，模板、buf 配置、生成器都得跟着造两套。
- **每服务 `api/` 内嵌**（arixbit 的形态）：契约散落在各服务目录，跨语言（TS）生成要遍历全仓库。

## Consequences

- `go test ./...` 与 `go build ./...` 永远是全量，CI 不做增量；这是单 module 的固有代价，接受。
- 目录改名成本很高，所以布局一旦定下就要按 `depguard` 与新服务模板执行，避免第 7 个服务和第 1 个长得不一样。
- `depguard` 是唯一的结构防线，必须进 CI；人工 review 不承担这个职责。
