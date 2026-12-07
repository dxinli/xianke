# AGENTS.md

本文件是 agent 的唯一入口：只放**全局规则、协作约定与路由**。约束正文只在 `docs/agents/rules/`，本文件不复制；改约束改子文件，并同步它链到的 ADR。

## 项目

鲜客（xianke）：单商户自营的生鲜/本地生活到家平台。业务闭环 = 线上下单 → 门店拣货 → 到店自提或骑手配送到家 + 会员积分与券 + 后台运营与对账；三端为微信/支付宝小程序、门店 Android 作业端、骑手 H5，加运营后台。

- Go + Kratos v3 monorepo；五个领域服务 `trade`/`catalog`/`fulfillment`/`member`/`platform`，两个接入单元 `storefront`/`staff`。PostgreSQL 是唯一权威库，Redis 只放可丢数据，RocketMQ 承载领域事件。
- **单人 + AI 长期维护**：任何设计必须能由一个人部署、回滚、排查；每引入一个可独立部署单元，要能回答「它换来了什么、一个人怎么运维它」。
- 当前 S0 骨架已落地，进入 S1 最小交易闭环；ADR（0001–0099）、系统级规格、术语与需求源见下方路由。

## 常用命令

```bash
make setup                         # 工具链
make gen && git diff --exit-code   # 生成物 + 漂移检测
make test                          # 单元测试
make test-it                       # 真 PG 集成
make lint                          # lint 套件
make docs-check                    # 文档一致性
make buf-breaking                  # 契约破坏检测
make migrate-<svc>                 # 单服务迁移
```

完整目标、转发与单元规则见 @docs/agents/rules/makefile.md。

## 路由

**约束（按任务读一份，不要全读）**

- 技术架构、目录与代码组织、分层职责与技术栈：@docs/agents/rules/arch.md
- 交付、数据边界与生成/迁移门禁：@docs/agents/rules/delivery-and-repo.md
- 数据模型、命名与类型、迁移、查询、保留与归档：@docs/agents/rules/data.md
- 交易、商品与资金：@docs/agents/rules/trade-and-money.md
- 履约与门店作业：@docs/agents/rules/fulfillment-and-store.md
- 平台底座、身份与安全：@docs/agents/rules/platform-and-identity.md
- 契约、客户端与后台：@docs/agents/rules/contracts-and-clients.md
- API 契约、错误、鉴权、幂等、分页、版本与开放接口：@docs/agents/rules/api.md
- 工程、运维与发布：@docs/agents/rules/engineering-and-ops.md
- 测试分层、CI 门禁与 YAML 纪律、性能与准出、种子与失败注入：@docs/agents/rules/test.md
- 配置分层、schema、版本、下发与灰度：@docs/agents/rules/configuration.md
- 工具链安装与版本唯一事实源：@docs/agents/rules/tools.md
- Makefile 结构、两上下文与 include 纪律：@docs/agents/rules/makefile.md

**系统级规格**在 [`docs/spec/`](./docs/spec/README.md)：架构 `01`、非功能基线 `02`、数据约定 `03`、前端通则 `05`、实施计划 `07`、需求追溯 `08`、安全与审计 `09`、配置 `10`。API 契约见 `rules/api.md`，数据模型规则见 `rules/data.md`，测试与 CI 见 `rules/test.md`。表结构权威在迁移、接口权威在 proto；引用需求一律用 `REQ` 编号（登记在 `08-rtm.md`），不写需求章节号。

**配套文档（非约束，按需查）**：运营后台页面 × 权限点 × RPC 见 `docs/admin-pages.md`；降级矩阵、配置键总表、定时任务、上线检查、扩容与演练见 `docs/runbook.md`；事故记录见 `docs/incidents/`。

## 全局规则

1. 技术决策以官方推荐做法为准；官方与仓库约束冲突时不得自行裁决，先修约束或原型。
2. 代码、文档、脚本都必须唯一事实源；同一条规则只在一处维护，禁止复制。
3. 约束变更顺序：ADR（或新 ADR）→ `docs/agents/rules/` → 代码；只改代码不改文档的 PR 视为不完整。
4. 各领域不可破项（金额、状态机、库存、scope、权限点、生成物、契约、审计、密钥、日志）见对应规则文件，本文件不复述。

## 协作约定

- **Issue**：GitHub Issues（`dxinli/xianke`），用 `gh` CLI 操作，流程见 @docs/agents/issue-tracker.md。
- **标签**：五角色 `needs-triage` / `needs-info` / `ready-for-agent` / `ready-for-human` / `wontfix`，见 @docs/agents/triage-labels.md。
- **领域文档**：单上下文——`GLOSSARY.md` + `docs/adr/`，见 @docs/agents/domain.md。
- **命名**：ADR 四位零填充、slug 连字符；迁移文件名零填充；服务目录 `app/service/<svc>`（领域服务）或 `app/interface/<svc>`（BFF/接入层）。

## 本文件的维护

- 只增「全局规则」「协作约定」与「路由」；领域约束进 `docs/agents/rules/`。
- 目标 ≤ 12KB；超过说明正文漏进来了。
- 子文件之间不互相复制条目：一条约束只在一个文件出现，ADR 可被多处引用。
