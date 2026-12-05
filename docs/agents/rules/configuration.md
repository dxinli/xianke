# 配置约束
启动配置与业务配置的分层、schema、版本、下发、作用域与发布治理。
> 本文件是这类约束的**唯一正文**；`AGENTS.md` 只留路由。每条末尾的 ADR 链接指向决策原文，改约束先改 ADR 或同步改 ADR。

## 两类配置

- **启动配置**（监听地址、DSN、依赖地址、日志级别）只由 Kratos `config` 从 `configs/config.yaml` + 环境变量读一次；结构由 `internal/conf/conf.proto` 经 `buf.gen.config.yaml` 生成 `conf.pb.go`，手写 `validate.go`（`Validate()` 调 protovalidate）与 `helpers.go`（时长等字段解析）（已试点 `staff`/`fulfillment`；其余单元仍手写 `conf.go`，该模板已接入 `make gen`）。proto 只描述结构，默认值留在 YAML，环境变量只覆盖密钥、地址与日志级别。环境变量经 `env.NewSource("XIANKE_")` 进入合并树，再由 YAML 的 `${KEY:default}` 占位符落入嵌套字段（`XIANKE_DATA_DATABASE_SOURCE` → 根 key `DATA_DATABASE_SOURCE`，下划线不转点）；新代码 `MUST NOT` 在 `cmd/main.go` 手写 `applyEnv` 逐字段覆盖；脚手架统一前生成的 `applyEnv` 视为过渡存量，统一时清理。试点 `staff` / `fulfillment` 已按此执行。见 `docs/adr/0042-config-distribution.md`。
- **业务配置键** `MUST NOT` 从 `configs/config.yaml` 或环境变量读取；只来自 `platform` 配置中心，进程内维护只读快照。`platform` 是唯一写入口，其他服务不得直连配置库或绕过发布写配置。见 `docs/adr/0042-config-distribution.md`。
- 服务 `MUST NOT` 在请求链路上读配置中心；只在启动时加载、运行期按 60 秒版本比对替换快照。见 `docs/adr/0042-config-distribution.md`。

## 键与 schema

- 业务配置的**标量键**只接受五类键：数值、开关、文案、阈值、名单；映射到 `int64` / `bool` / `string` / `int64` / `[]string`。**禁止**配置表达流程、规则顺序、表达式、DSL 或自由 JSON。多行/多维业务规则走服务侧结构化配置表（见下节），不在标量键里编码。见 `docs/adr/0020-config-schema.md`。
- 每个服务一份 `app/<layer>/<svc>/configs/schema.yaml`；键名用 `<域>.<对象>.<属性>`，`feature.*` 是功能开关、`dep.*` 是依赖开关、`alert.*` 是阈值，其余是业务数值。
- 每个键必须声明：`key`、`kind`、`default`、`owner`、`review_date`、`scope`、`description`；数值/阈值可带 `min`/`max`/`enum`，名单带 `max_items`。缺 `owner` 或 `review_date` 的键不得发布。
- `scope` 只允许 `global` / `city` / `store` / `user` 的组合；灰度只按城市、门店、用户白名单命中。见 `docs/adr/0020-config-schema.md`。
- `tools/configgen` 汇总全部服务的 schema，生成 `pkg/configschema`：键常量、类型化读取、`Validate()`、`Resolve()` 与键元数据。`tools/configgen` 只处理标量键，不生成结构化配置类型。**不生成**承载全部键的大结构体；读取方只拿自己用到的常量与访问器。
- 生成物入库，`make gen && git diff --exit-code` 必须绿；CI 断言代码引用的键都已注册。见 `docs/adr/0023-codegen-policy.md`。
- 首次启动时缺已注册键用 `default`；运行期快照缺键、类型不符或越界，**拒绝该快照并保留旧快照**；未知键忽略并告警。发布侧则拒绝缺键与未知键，不能把问题留到运行期。见 `docs/adr/0020-config-schema.md`。

## 结构化配置表

- 判定：一个配置需要**多行或多维**（运费距离阶梯、会员等级权益、停车收费规则、新人礼包组合、按品类生效的阈值）时，用结构化配置表；单值、开关、阈值、文案、简单名单仍用标量键。
- 归属：表归**使用该规则的服务**，一行一个规则项，列为强类型（金额 `bigint` 分、比率 `numeric(6,4)`、时间 `timestamptz`），并带 `version`、`scope_type`、`scope_id`、`effective_at`；表名 `<svc>_<domain>_rule`，由该服务迁移创建。
- 发布：`platform` 只存版本指针与审计，不复制规则行；发布是幂等两步 saga——服务写新版本行 + 服务侧审计，`platform` 切指针 + 审计；第二步失败指针不动，按 `(config_key, version)` 重试。回滚只切指针，历史版本不可变。
- 读路径：服务在快照重载时按指针版本加载到内存查表结构，仍遵守 60 秒版本比对；请求链路不查配置表、不回源 `platform`。
- 禁止：自由 JSON、DSL、表达式或编码字符串承载规则；`user` 级只允许标量键，结构化表只到 `global` / `city` / `store`。
- 逻辑键登记在 `docs/runbook.md` 的配置键总表（如 `delivery.fee_tiers`、`member.tier_threshold`、`parking.rule_table`），逻辑键只用于发布与审计。见 `docs/adr/0097-structured-config-tables.md`。

## 版本、发布与回滚

- 配置版本不可变：每次发布生成新版本，写 PG 并同事务写审计；当前生效版本由单独指针指向，回滚改指针，不改历史版本。见 `docs/adr/0042-config-distribution.md`。
- 发布与回滚只允许 `platform_admin`；必须重新输入密码二次确认，审计记录前后版本、操作人与原因。不做草稿审批，不做多人会签。见 `docs/agents/rules/platform-and-identity.md`。
- 生效延迟上限 60 秒；配置回滚 ≤ 1 分钟。紧急强制刷新只能让实例立即拉一次版本，`MUST NOT` 绕过版本、校验或审计。见 `docs/adr/0045-grayscale-and-open-city.md`。
- 键名与类型永久不可变；只允许新增键或放宽约束。收紧范围、改语义必须新增键，旧键标记退役并至少保留一个发布周期。
- 配置中心不可用时，服务用最后一份快照继续运行并告警；不得回退到 YAML、环境变量或代码默认值。

## 下发与作用域

- 下发用 gRPC 一元 RPC（HTTP/2 + protobuf）：`GetVersion` 返回当前版本号与摘要，`GetPayload(version)` 返回该版本整份 payload。各服务每 60 秒（抖动只提前不延后，54–60 秒）比对版本，变了才拉取。见 `docs/adr/0042-config-distribution.md`。
- `MUST NOT` 引入 watch、server streaming、WebSocket、长轮询或 MQ 广播；变更信号只有版本号。见 `docs/adr/0042-config-distribution.md`。
- 普通键按「用户 > 门店 > 城市 > 全局」取最具体命中值；名单键按当前城市/门店/用户是否在名单内判定。同一键不得同时使用两种语义。
- 快照重载时把作用域命中预处理成查表结构，运行期只查表；重载必须幂等，失败保留旧快照。

## 灰度

- 灰度三层互不替代：代码发布蓝绿切流、开城 `city.enabled`、功能/门店放量 `feature.<x>.cities` / `feature.<x>.stores`；全部是配置键，不写代码分支。见 `docs/adr/0045-grayscale-and-open-city.md`。
- 新增灰度档位必须先在 schema 注册；未注册的键发布侧拒绝。放量档位与回滚口径按 `docs/adr/0045-grayscale-and-open-city.md`，不在配置里造第二套流程。
