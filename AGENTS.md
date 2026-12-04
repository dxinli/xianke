# AGENTS.md

本文件是 agent 的唯一入口：只放**全局规则、协作约定与路由**。每一类架构约束的正文只有一份，在 `docs/agents/rules/` 下，本文件不复制正文——改约束改子文件，改子文件同时改它链到的 ADR。

## 项目概述

鲜客（xianke）：单商户自营的生鲜/本地生活到家平台。业务闭环 = 线上下单 → 门店拣货 → 到店自提或骑手配送到家 + 会员积分与券 + 后台运营与对账。三端：微信/支付宝小程序、门店 Android 作业端、骑手 H5，加运营后台（桌面 Web）。

- 后端 Go + Kratos v3；五个服务 `trade`/`catalog`/`fulfillment`/`member`/`platform` + 接入层两个部署单元 `storefront`/`staff`。PostgreSQL 是唯一权威库，Redis 只放可丢数据，RocketMQ 承载领域事件。
- 仓库形态、服务边界、技术栈见 @docs/agents/rules/delivery-and-repo.md；数据权威表见 `docs/spec/01-architecture.md` 的 `ARCH-auth-02`。
- **单人 + AI 长期维护**：任何设计必须能由一个人部署、回滚、排查；每引入一个可独立部署单元，要能回答「它换来了什么、一个人怎么运维它」。
- 当前阶段：**S0 骨架已落地**（`make gen`/`build`/`lint`/`docs-check` 绿；五个服务 + 两个接入可起可停、有 `/healthz`），正在进入 S1 最小交易闭环。`docs/adr/` 0001–0098 是决策理由库（索引在 `docs/adr/README.md`），`docs/spec/` 是系统级规格（分层规则见 `docs/spec/README.md`），`GLOSSARY.md` 是术语表，`docs/需求文档.md` 是需求源（v2.3.29）。

## 常用命令

下列命令中 `gen`/`build`/`test`/`lint`/`docs-check` 已可用；七类生成物与其余目标随 S1 补齐：

```bash
make setup                         # 装 mise + 全部生成器/linter（版本见 mise.toml；Go 见 go.mod toolchain；校验用 make setup-check）
make gen                           # 七类生成物：proto / wire / 错误码 / 配置 schema / 状态机测试骨架 / sqlc / 服务脚手架
make gen && git diff --exit-code   # 生成物漂移检测（CI 硬门禁）
make test                          # 单元测试（biz 纯逻辑）
make test-it                       # 连真 PG 的集成测试（compose 起 postgres:17）
make migrate-<svc>                 # 单服务迁移（发布流水线的独立步骤，不在应用启动里跑）
make lint                          # golangci-lint + 前端 lint/typecheck
make buf-breaking                  # 契约破坏检测（buf breaking against main）
make docs-check                    # 文档一致性：ADR 编号/索引/引用/stub/退役术语（脚本已存在：script/docs-check.sh）
```

根 `Makefile` 只做入口与转发，实现按主题在 `script/make-rules/*.mk`；单元列表用 `app/service/*/` 与 `app/interface/*/` 两层的通配自动发现；单单元目标在 `script/make-rules/unit.mk`，每个 `app/<layer>/<svc>/Makefile` 只有 `include ../../../script/make-rules/unit.mk` 一行。门禁细节见 @docs/agents/rules/delivery-and-repo.md 与 @docs/agents/rules/engineering-and-ops.md。

## Rules

**交付顺序与骨架验收**见 [`docs/spec/07-plan.md`](./docs/spec/07-plan.md)（S0 骨架 → S5 长尾，每片四项 DoD；ADR-0093）。架构约束按主题拆成七份，**按任务读对应的一份**，不要一次全读：

- 交付、仓库与数据边界：@docs/agents/rules/delivery-and-repo.md
- 交易、商品与资金：@docs/agents/rules/trade-and-money.md
- 履约与门店作业：@docs/agents/rules/fulfillment-and-store.md
- 平台底座、身份与安全：@docs/agents/rules/platform-and-identity.md
- 契约、客户端与后台：@docs/agents/rules/contracts-and-clients.md
- 工程、运维与发布：@docs/agents/rules/engineering-and-ops.md
- 配置分层、schema、版本、下发与灰度：@docs/agents/rules/configuration.md

**系统级规格**在 [`docs/spec/`](./docs/spec/README.md)：架构 `01`、非功能基线 `02`、数据约定 `03`、API 约定 `04`、前端通则 `05`、测试门禁 `06`、实施计划 `07`、需求追溯 `08`、安全与审计 `09`、配置 `10`。表结构权威在迁移、接口权威在 proto，规格只写约定；引用需求一律用 `REQ` 编号（登记在 `08-rtm.md`），不写需求章节号。

配套的验收清单与操作文档（不是约束，按需查）：运营后台页面 × 权限点 × RPC 见 `docs/admin-pages.md`；降级矩阵、配置键总表、定时任务、上线检查、扩容与演练见 `docs/runbook.md`；事故记录见 `docs/incidents/`（模板在 README）。

## 铁律

任何时候都不许破，破了就回滚：

1. 金额一律 `bigint` 分，禁浮点；账本 append-only，余额是物化值，每日断言。
2. 订单状态只能经 `trade.Transition` 改，**禁止任何代码直接 `UPDATE ... SET status`**。
3. 库存扣减只能是 PG 条件更新；**禁止「先 SELECT 再 UPDATE」**；Redis 丢数据不得造成超卖或资损。
4. 生产禁止直接跑 SQL 改业务数据；人工干预只走注册过的运维动作（幂等键 + 二次确认 + 审计）。
5. 每条后台查询第一个参数是 `scope`（`store_id = ANY($n)`）；漏传 scope 编译不过，不用 RLS。
6. 每个对外方法必须声明权限点（公开端点显式 `perm: public`），**漏声明 = 默认拒绝**；授权只有 `platform_admin` 能做，且禁止自授权。
7. 七条写路径白名单必须手写 pgx 并检查受影响行数；其余读写用 sqlc 生成。
8. 状态枚举值只加不删不改名；生成物入库，CI 跑 `make gen && git diff --exit-code`。
9. 契约只增不破（只有 v1）；对外错误用 Kratos errors，客户端分支的业务 reason 只增不改；传输/内部 reason 用文件内守卫的稳定字面量；文案键只用于非错误文案。
10. 审计在业务同事务里写；密钥只走 env/KMS；日志字段必须先注册语义，未注册丢弃并告警。
11. 需要技术决策，以官方推荐做法为准，如果出现冲突，禁止直接做出决策
12. 代码、文档、脚本都必须唯一事实源，禁止出现多处维护同一套规则现象

## 协作约定

- **Issue**：GitHub Issues（`dxinli/xianke`），用 `gh` CLI 操作，流程见 @docs/agents/issue-tracker.md。
- **标签**：五角色 `needs-triage` / `needs-info` / `ready-for-agent` / `ready-for-human` / `wontfix`，见 @docs/agents/triage-labels.md。
- **领域文档**：单上下文——`GLOSSARY.md` + `docs/adr/`，见 @docs/agents/domain.md。
- **架构拷问流程**：用 `/grill-with-docs` 按 `docs/需求文档.md` 分轮提问，每轮问完「前沿」并给推荐答案；一轮结论固定落四处：`docs/adr/NNNN-slug.md` + `docs/agents/rules/*.md` 的一节 + `docs/spec/01-architecture.md`（`ARCH-auth-02` 权威表 / `ARCH-flow-01` 流程）+ `GLOSSARY.md` 新术语，并把编号补进 `docs/adr/README.md` 的索引。前沿清空后才开始实现。
- **约束变更**：先改 ADR（或新开 ADR），再改 `docs/agents/rules/` 对应条目，最后动代码；只改代码不改文档的 PR 视为不完整。
- **命名**：ADR 四位零填充、slug 连字符；迁移文件名零填充；服务目录 `app/service/<svc>`（领域服务）或 `app/interface/<svc>`（BFF/接入层）。

## 本文件的维护

- 只增「全局规则」与「路由」，**不写具体领域约束**——领域约束进 `docs/agents/rules/`。
- 目标 ≤ 12KB；超过说明有正文漏进来了，挪回去。
- 子文件之间不互相复制条目：一条约束只在一个文件里出现，ADR 可被多处引用。
