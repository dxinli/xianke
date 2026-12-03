# 10 配置

> **权威**：本文是配置体系的**当前系统级事实**——两类配置的边界、schema 形状、版本与发布、下发协议、快照行为与作用域。与 ADR 冲突时以 ADR-0020/0023/0042/0045/0097 的理由为准，并回头统一本文。

> **边界**：不写表结构与字段清单（权威在 `platform` 迁移）；不写具体配置键目录（`docs/runbook.md` 的 `OP-cfg`）；不写后台页面与权限点映射（`docs/admin-pages.md`）；不写上线操作步骤（`docs/runbook.md`）。

状态：S1 配置中心切片尚未实现；启动配置骨架已落地——`app/{service,interface}/<svc>/internal/conf/conf.proto` 由 `buf.gen.config.yaml` 生成 `conf.pb.go`（当前试点 `fulfillment`、`staff`；模板尚未接入 `make gen`，需单独执行，其余单元仍是手写 `conf.go`）。没有任何服务的 `configs/schema.yaml`，也没有配置中心代码；结构化配置表同样未实现。本文描述的是目标与已落地部分的边界，不是全部已上线事实。

## 1. 两类配置

- **CFG-split-01** `MUST`：启动配置（监听地址、DSN、依赖地址、日志级别）只由 Kratos `config` 从 `configs/config.yaml` + 环境变量加载一次；结构由 `internal/conf/conf.proto` 经 `buf.gen.config.yaml` 生成 `conf.pb.go`，proto 只描述结构，不承载默认值。
- **CFG-split-02** `MUST`：业务配置键（数值、开关、文案、阈值、名单、灰度）只来自 `platform` 配置中心；`MUST NOT` 从 YAML、环境变量或代码常量旁路读取。
- **CFG-split-03** `MUST NOT`：请求链路读取配置中心；业务请求只读进程内快照。
- **CFG-split-04** `MUST`：业务配置分两种形态：**标量键**（五类，见 §2）与**结构化配置表**（多行/多维规则，见 §2.1）。一个键只能是其中一种，`MUST NOT` 用标量字符串编码多行规则。

启动配置的默认值放 `configs/config.yaml`，敏感值与部署差异走环境变量。业务配置的默认值放 schema，首次启动由 `platform` 当前版本填充；两者不互相兜底。

## 2. Schema

- **CFG-schema-01** `MUST`：业务配置的**标量键**只允许五类——数值、开关、文案、阈值、名单，分别映射 `int64` / `bool` / `string` / `int64` / `[]string`。
- **CFG-schema-02** `MUST`：每个服务在 `app/<layer>/<svc>/configs/schema.yaml` 声明自己的键；每个键至少含 `key`、`kind`、`default`、`owner`、`review_date`、`scope`、`description`。数值/阈值可带 `min` / `max` / `enum`，名单可带 `max_items`。
- **CFG-schema-03** `MUST`：`scope` 只允许 `global` / `city` / `store` / `user` 的组合，不允许自定义维度。
- **CFG-schema-04** `MUST NOT`：配置表达流程、规则顺序、表达式、DSL 或自由 JSON；顺序与规则裁决留在代码（ADR-0010）。
- **CFG-schema-05** `MUST`：`tools/configgen` 汇总全部 schema，生成 `pkg/configschema` 的键常量、类型化读取、`Validate()`、`Resolve()` 与键元数据；`MUST NOT` 生成包含全部键的大结构体。生成物入库，CI 跑 `make gen && git diff --exit-code`，并断言代码引用的键都已注册。
- **CFG-schema-06** `MUST`：发布侧拒绝缺键与未知键；运行期快照缺已注册键、类型不符或越界时拒绝该快照并保留旧快照；未知键忽略并告警。首次启动可用 `default` 填充。

键名固定为 `<域>.<对象>.<属性>`。键名与类型永久不可变；语义变化新增键，旧键标记退役并至少保留一个发布周期。

### 2.1 结构化配置表

- **CFG-schema-07** `MUST`：多行或多维的业务规则用结构化配置表。表归**使用该规则的服务**，一行一个规则项，列为强类型（金额 `bigint` 分、比率 `numeric(6,4)`、时间 `timestamptz`），并带 `version`、`scope_type`、`scope_id`、`effective_at`；表名 `<domain>_rule`（同库重名时加 `<svc>_` 前缀，如 `shipping_rule`），由该服务迁移创建。
- **CFG-schema-08** `MUST`：结构化配置表的版本不可变；发布写新版本行，回滚切指针，`MUST NOT` 原地更新或删除历史行。
- **CFG-schema-09** `MUST NOT`：结构化表用自由 JSON、DSL、表达式或编码字符串承载规则；需要新维度时加列/加表，不改解释器。
- **CFG-schema-10** `MUST`：结构化表的逻辑键登记在 `docs/runbook.md`（如 `delivery.fee_tiers`、`member.tier_threshold`、`parking.rule_table`），逻辑键只用于发布与审计，不直接对应标量值。

## 3. 发布与版本

- **CFG-rel-01** `MUST`：`platform` 是唯一写入口；每次发布生成不可变版本，当前生效版本由单独指针指向，回滚只改指针，不改历史版本。
- **CFG-rel-02** `MUST`：发布与回滚只允许 `platform_admin`，重新输入密码二次确认，并在同一事务写审计（前后版本、操作人、原因）；不做草稿审批。
- **CFG-rel-03** `MUST`：发布前用同一份 `pkg/configschema` 校验 payload；缺键、未知键、类型/范围错误一律拒绝发布。
- **CFG-rel-04** `MUST`：生效延迟 ≤60 秒，配置回滚 ≤1 分钟；紧急强制刷新只能让实例立即拉一次版本，不得绕过版本、校验或审计。
- **CFG-rel-05** `MUST`：键必须有 `owner` 与 `review_date`；到期未复核的键由配置中心提示并进待办，不静默延长。
- **CFG-rel-06** `MUST`：结构化配置的发布由 `platform` 编排：校验逻辑键与版本 → 调服务 `PublishConfigVersion`（写新版本行 + 服务侧审计）→ `platform` 切指针 + 审计。两步不是分布式事务；第二步失败指针不动，按 `(config_key, version)` 幂等重试。回滚只改指针。

## 4. 下发与快照

- **CFG-dist-01** `MUST`：下发用 gRPC 一元 RPC（HTTP/2 + protobuf）：`GetVersion` 返回当前版本号与摘要，`GetPayload(version)` 返回该版本整份 payload。
- **CFG-dist-02** `MUST`：各服务每 60 秒（抖动只提前不延后，54–60 秒）比对版本号，变了才拉取整份 payload；`MUST NOT` 引入 watch、server streaming、WebSocket、长轮询或 MQ 广播。
- **CFG-dist-03** `MUST`：快照按版本整体替换，重载幂等；校验失败保留旧快照并告警，不能因一次坏配置打死服务。
- **CFG-dist-04** `MUST`：配置中心不可用时用最后一份快照继续运行并告警；不得回退到 YAML、环境变量或代码默认值。
- **CFG-dist-05** `MUST`：配置变更最终到达每个实例；快照切换不要求跨实例同时生效，但同一实例内版本与 payload 必须一致。
- **CFG-dist-06** `MUST`：结构化配置按指针版本在快照重载时加载到内存查表结构，仍遵守 60 秒版本比对；请求链路不查表、不回源 `platform`。

## 5. 作用域

- **CFG-scope-01** `MUST`：普通键按「用户 > 门店 > 城市 > 全局」取最具体命中值；未命中任何覆盖时用全局值。
- **CFG-scope-02** `MUST`：名单键按当前城市/门店/用户是否在名单内判定，命中即开启；不得与普通键的 override 语义混用。
- **CFG-scope-03** `MUST`：作用域命中在快照重载时预处理成查表结构，运行期只查表，不做字符串匹配或逐请求回源。
- **CFG-scope-04** `MUST`：结构化表只支持 `global` / `city` / `store`；`user` 级只允许标量键。命中顺序同标量键。

## 6. 灰度

- **CFG-gray-01** `MUST`：灰度三层互不替代——代码发布蓝绿切流、开城 `city.enabled`、功能/门店放量 `feature.<x>.cities` / `feature.<x>.stores`；全部是配置键，不写代码分支。
- **CFG-gray-02** `MUST`：新增灰度档位先注册 schema；发布侧拒绝未注册键。放量档位与回滚口径按 ADR-0045，不在配置里造第二套流程。
- **CFG-gray-03** `MUST`：配置回滚与代码回滚互相独立；配置回滚不依赖代码发布，代码回滚不依赖配置中心可用。

## 7. 实现边界

`platform` 负责 schema 汇总、发布校验、版本存储、当前指针、审计与 `GetVersion` / `GetPayload`；各服务只负责拉取、校验、替换快照与按作用域查表。结构化配置的规则行由各服务自持，`platform` 只存指针与审计，不复制规则行、不做跨服务 JOIN。不实现通用配置中心的多租户、命名空间、审批流、推送通道或配置 DSL。

## 依据

- 键形状与禁止表达式：`docs/adr/0020-config-schema.md`
- 两类拆分、版本、60 秒轮询与失败保留旧快照：`docs/adr/0042-config-distribution.md`
- schema/启动配置的生成归属：`docs/adr/0023-codegen-policy.md`
- 灰度与两级回滚：`docs/adr/0045-grayscale-and-open-city.md`
- 两类形态与结构化配置表：`docs/adr/0097-structured-config-tables.md`
- 发布权限、二次确认与审计：`docs/agents/rules/platform-and-identity.md`、`docs/agents/rules/configuration.md`
