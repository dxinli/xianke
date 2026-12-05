# 交付、仓库与数据边界约束
服务怎么切、仓库怎么放、数据权威归谁、技术栈与生成/迁移/导入的门禁。
> 本文件是这类约束的**唯一正文**；`AGENTS.md` 只留路由。每条末尾的 ADR 链接指向决策原文，改约束先改 ADR 或同步改 ADR。

## 交付形态

- 本期由**单人 + AI agent** 长期维护。任何设计必须能由一个人部署、回滚与排查；每引入一个可独立部署单元，都要能回答「它换来了什么、一个人怎么运维它」。

## 业务模式边界

- **单商户自营**：一个法人主体，门店是内部经营单元。不做商户入驻、不加 `merchant_id`、不做商家后台；代码中不得出现 `merchant` 命名的空表或空字段。见 `docs/adr/0063-single-merchant-business-model.md`。
- **不做分账**：收款进总部账户，门店只有经营分析口径（日报/看板），不建门店钱包、不生成结算单、不做打款。
- **单一收款主体**：微信/支付宝各一个主商户号 + 一个备用；渠道路由只在「渠道 × 金额档 × 可用性」，**不按城市/门店拆商户号**；`channel_settlement` 唯一键保持 `(channel, biz_date)`。
- **不给外部账号**：只有 `scope=staff` 的内部员工账号；门店只用作业端与只读看板，加盟商/供应商不登录我方后台。店长改价走「门店申请 → 城市经理审批 → 配置/导入生效」。
- **无存量迁移**：首发从空库起步，不写迁移工具；主数据走 CSV 导入，订单从开城第一天产生。
- **合规进仓库**：`docs/runbook.md`「上线前检查表」列 ICP/小程序类目备案、隐私政策与授权弹窗、支付资质报备、日志留存 ≥6 个月、敏感信息加密核对；开城剧本最后一步必须核对，未完成不得放量。

## 仓库

- 单仓 monorepo，后端**只有一个 `go.mod`**：`app/{service,interface}/<svc>`（`service` 领域服务、`interface` BFF/接入层）、`api/<svc>/v1`（契约与生成的 Go 同目录）、`pkg/`（机制库）、`tools/`（生成器与脚手架）、`clients/{storefront,admin,rider,store}`、`clients/packages/{types,api-client,capabilities}`、`deploy/`。前端子目录不带 web/h5/android 端名，`storefront` 与 Kratos 接入单元同名。见 `docs/adr/0021-monorepo-layout.md`。
- 服务边界不靠 module，靠 `depguard` 三条规则：① 一个 `app/<layer>/<svc>/**` 不许 import 另一个 `app/*/*/internal/**`；② `pkg/**` 不许 import `app/**`；③ `tools/**` 不许被 `app/**` import。CI 必须跑。
- `internal` 保持 Kratos 三段：`service`（传输层校验与协议转换）→ `biz`（用例与纯逻辑）→ `data`（`sqlcgen` 与 pgx 仓储、outbox 写入）；**不加 `domain`/`model` 层**。错误也按这三段收敛：`biz` 定义并返回对外错误（业务拒绝用 `error_reason.proto` 的 `ErrorReason`，未预期错误用 Kratos helper 并 `WithCause` 保留根因），`data` 只翻译基础设施错误或原样上抛，`service` 只转换协议并原样返回；参数校验与鉴权在接入层中间件。公开错误用 Kratos errors，普通根因用标准库 errors；目标类型编译期已知时用 `stderrors.AsType[T](err)` 提取错误（Kratos errors 未代理 `AsType`，不用 `errors.As` + 预声明变量）；同文件同时 import 时标准库别名 `stderrors`（ADR-0094）。
- `internal/data` 的文件拆分与命名以 ADR-0021 的「数据层文件与命名」为唯一正文：一个适配目标一个文件、`data.go` 只做装配、repo/client 类型不导出且构造器返回 `biz` 接口。本文件不复制细节。
- 权限判断不进 `service`/`biz`：权限点在 proto 声明、在接入层按传输 operation 的映射表登记，由中间件集中执行（ADR-0073）。
- 两套构建并存：TS 侧 pnpm workspace；Android 侧 Gradle。CI 按改动路径过滤，不跑全量。
- 业务规则与数据模型只有一套；端差异收敛在能力适配层 + 配置开关，不在各端各写一份规则。

## 运行拓扑与发布

- 同城 2 AZ 两台云主机跑全部容器（Docker Compose），nginx 做入口；PG / Redis / RocketMQ 用云托管。见 `docs/adr/0004-runtime-topology.md`。
- 应用层双活：两台都接流量，健康检查摘除故障机；单机必须能扛全量峰值。**不做双活写入**（数据库单主）。
- 目标口径沿用需求文档 9.3：核心链路 99.95%、RTO ≤ 20 分钟、RPO ≤ 5 分钟。
- 三环境 `dev / staging / prod`；staging 与 prod 同拓扑（规格 1/4），接支付沙箱与仿真 ERP/POS。
- **支付、退款、对账相关变更必须先过 staging 沙箱**，不得直接进 prod 灰度。
- 发布 = 构建镜像打 tag → 目标机 `docker compose pull && up -d`；回滚 = 切回上一个 tag。蓝绿用第二套 compose project + nginx upstream 切换。

## 服务清单

- `trade` 交易内核：算价快照、库存与时段、订单三维状态机、支付、退款、售后。
- `catalog` 商品与价格。
- `fulfillment` 履约作业：门店主数据、拣货、核销、配送、骑手、离线补传裁决。
- `member` 会员与营销：账号、实名、地址、等级积分、卡券购物卡、活动。
- `platform` 平台底座：RBAC 与数据范围、配置中心、灰度、审计、消息、工单、埋点、风控、开放接口。
- `storefront` / `staff`：两个接入部署单元，各自二进制，scope 由二进制固定。

边界与取舍见 `docs/adr/0001-service-boundaries.md`、`docs/adr/0002-http-boundary-and-contract.md`。

## 数据与权威边界

- **PostgreSQL 为唯一权威库**。金额一律 `bigint` 分存储与计算，禁止浮点；金额列禁用 `numeric`；比率与展示/统计列可用 `numeric` 且显式精度（如 `numeric(6,4)`）。
- 库存扣减以 PG **条件更新**为唯一权威（`UPDATE ... WHERE available >= n`）；Redis 只放可丢数据（缓存、令牌、限流计数、短期幂等），丢失不得造成超卖或资损。
- 订单、资金、积分、卡券账本一律 PG，账本 append-only。
- 不做分库分表；所有单据表保留 `store_id`、`city_id` 冗余列，为数据权限与将来按城拆分留缝。
- 表名一律小写**单数**；SQL 保留字加服务前缀（`trade_order`、`member_user`），其余裸名单数；主键 `bigint GENERATED ALWAYS AS IDENTITY`；不设 `deleted_at` 软删，生命周期走归档/匿名化/状态；主库不设只读报表角色（ADR-0095）。
- 领域事件用 RocketMQ 承载（含延迟消息）；跨服务只经接口与事件，不直接读别人的表。

## 技术栈

- 后端 Go + Kratos v3（只管传输与生命周期；互斥与调度走 PG 租约，ADR-0014），服务间 gRPC；TS 只用于前端（Taro C 端、运营后台、骑手 H5）与生成类型；门店端 Android/Kotlin。proto 生成由 `buf.yaml`（lint/breaking）与两个模板组成：`buf.gen.yaml`（`api` 模块 → Go/gRPC/HTTP/TS + 接入层 OpenAPI）、`buf.gen.config.yaml`（`app` 模块 → 启动配置 `conf.pb.go`）；校验规则写 `buf.validate` CEL、运行时 protovalidate 执行（ADR-0098）；生成器实现在 `tools/` 与各生成配置里；wire 与 Go proto 插件的版本在 go.mod 的 `tool` 指令（ADR-0099），其余生成器版本在 `mise.toml`；根 `Makefile` 只编排 `make gen`，不承载生成逻辑（ADR-0023）。
- 数据访问：sqlc 生成读查询与简单 CRUD（每服务一 package → `app/service/<svc>/internal/data/sqlcgen`，schema 指 `app/service/<svc>/migrations`，静态解析不连库）；写路径手写 pgx v5；不用 gorm/ent（ADR-0022）。
- 七条写路径白名单手写并检查受影响行数：库存条件更新与锁定/释放、批次 FEFO 扣减 + 流水、账本与物化余额同事务、订单状态转移守卫、时段预占与释放、券 Confirm/Release、对账断言；禁「先 SELECT 再 UPDATE」（ADR-0062）。
- `biz` 定义 Repo、`data` 实现；`sqlcgen.Queries` 不出 `data` 包；事务只有 `data.Tx(ctx, fn)`，内部 `WithTx` 绑同一 `pgx.Tx`，两种查询混用。列表默认 `sqlc.narg` 固定查询（≤4 筛选），导出用 `pkg/querybuilder`（列/排序白名单 + 参数化）。
- goose 是唯一 schema 源，生成物入库、CI `make gen && git diff --exit-code`；迁移文件名零填充；sqlc 吃 goose 已 spike（v1.31.1）：ENUM、限定名 + `IF NOT EXISTS`、`DO $$`、分区、生成列、`RENAME` 可用，复杂 DDL 先做一次性 spike 验证并把结论回写 ADR-0022。

## 代码生成

- 只生成七类：proto（Go/TS/OpenAPI；校验规则运行时 protovalidate，不生成代码）、wire 注入、业务错误码（客户端会分支的业务 reason 才登记每服务 `error_reason.proto` 的 `ErrorReason` enum，`protoc-gen-go` 生成常量；传输/内部 reason 可用文件内守卫的稳定字面量）、配置 schema 与 `Validate()`（每服务 schema 汇总生成，见 [`configuration.md`](./configuration.md)）、状态机转移表的全 `(from,to)` 测试骨架、新服务脚手架（`tools/kratos-kit gen --name <svc> --type service|storefront|staff`，出 `cmd`/`configs`/`internal/{conf,biz,service,server,wire}` 全量骨架，service 另出 `data` 与 `grpc.go`、接入层另出 `internal/data/client.go`（脚手架占位；运行时按 ADR-0021 一文件一下游）；kratos-kit 的 `--check-all` 校验骨架与模板一致，完成前不参与 `make gen`）、sqlc 查询函数（从 migrations 生成到 `internal/data/sqlcgen`）。
- **不生成**：Repo/DAO 抽象层、写路径白名单语句、HTTP handler、状态机守卫。
- 生成物**入库**；CI 跑 `make gen && git diff --exit-code` 做漂移检测。
- 迁移跟库走：`app/service/<svc>/migrations/*.sql`（goose，`make migrate-<svc>`；BFF 无迁移）。启动配置与业务配置的边界见 [`configuration.md`](./configuration.md)：`configs/config.yaml` 只放启动配置结构与默认值，业务配置键不进 yaml。
- 服务列表由 `script/make-rules/common.mk` 用 `app/service/*/` 与 `app/interface/*/` 通配自动发现；根 `Makefile` 只转发，实现按主题在 `script/make-rules/*.mk`；单单元能独立跑的目标在 `script/make-rules/unit.mk`（`build/test/fmt/vet/run/env/clean/migrate`），每个 `app/<layer>/<svc>/Makefile` 只有 `include ../../../script/make-rules/unit.mk` 一行；全量编排仍由根 `Makefile` 负责。

## 迁移执行

- 迁移是**发布流水线里的独立步骤**，先跑完再滚动重启应用；每服务一个入口（`compose run --rm migrate-<svc>`），任一服务失败即中止发布。应用启动**不做**自动迁移。见 `docs/adr/0024-migration-execution.md`。
- 只从固定的「迁移机」执行，发布脚本外层 `flock`；不另写锁代码。
- `<svc>_owner` 只做迁移（可 DDL），`<svc>_app` 只给 DML + 序列权限，运行期不能 DDL。
- expand-contract：先加→双写或读旧→下个发布再删；**生产禁止执行 down**，出错前滚修复；迁移必须兼容上一版代码。
- 迁移头统一 `SET lock_timeout = '3s'; SET statement_timeout = '60s';`；大表索引用 `CREATE INDEX CONCURRENTLY` + `-- +goose NO TRANSACTION` 并单独 review；单次 >10s 视为需拆分。
- 跨服务基准种子（配置键/支付渠道/字典/费率）进 `platform` 迁移；服务内码表进本服务迁移；两者都幂等 upsert。**演示/压测数据不进迁移**，放 `seed/` 脚本且只在 dev/staging 跑。

## 主数据导入

- 门店、商品、门店价格、时段容量、配送围栏只有一条入口：后台 CSV 批量导入，按实体各一套模板；不走直连数据库脚本。见 `docs/adr/0046-master-data-import.md`。
- 流程固定：上传 → 逐行校验 → 预检报告（失败行可下载）→ 审批单 → 异步导入 job → 落库 upsert；预检不通过的文件不进审批。
- 价格导入**生成新的 `price_version`**，不在原记录上改数；SKU 编码、门店编码这类关键字段只允许停用后新建，不允许改。
- 一次导入 = 一张 `approval` + 一个 job；幂等键 = 文件摘要 + 目标版本，同一文件重传不重复生效；导入受操作者数据范围约束并写审计。
