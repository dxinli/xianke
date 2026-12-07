# ADR-0095 数据命名、引用与生命周期约定

表名统一 `lower_snake` **单数**；SQL 保留字只加服务前缀（`trade_order`、`member_user`），其余裸名单数。主键统一 `bigint GENERATED ALWAYS AS IDENTITY`；跨服务内部关联可存不可变主键 ID，对外/业务语义用业务号；取消 `deleted_at` 软删，生命周期只走归档/匿名化/状态；主库不设只读报表角色；金额 `bigint` 分，比率 `numeric(6,4)`。

## 背景

`docs/agents/rules/data.md` 的几条 `MUST` 与既有 ADR、`09-security.md` 和唯一一条迁移对不上：

- ADR 里已经固化的表名是单数（`audit_log`、`audit_index`、`pick_task`、`recon_batch`、`payment`、`refund`），而 `DATA-name-01` 要求复数；`order_status_logs`、`approval_logs`、`note_status_logs`、`ticket_logs` 又沿用了复数，两套写法并存。
- `DATA-name-02` 允许订单/用户软删，但 ADR-0025 的做法是订单归档、用户匿名化；`deleted_at` 在决策里没有位置，且与「归档搬走行」「匿名化保留行」直接冲突。
- `DATA-name-02` 要求每表都有 `updated_at`，而 `09-security.md` 的 `audit_log` 是 append-only，只固定了 `created_at`。
- `DATA-name-03` 只允许跨服务存业务号，但 ADR-0075 的 `pick_task.order_id`、ADR-0078 的 `delivery_task.delivery_note_id` 存的是不可变主键。
- `DATA-db-02` 声明了主库「只读报表角色」，ADR-0024 与 `SEC-ops-07` 只定义 `owner` 与 `<svc>_app`；ADR-0025 的只读账号属于 archive 库。
- `DATA-name-04` 的比率 `numeric(6,4)` 与 `delivery-and-repo.md` 的「`numeric` 只用于非业务计算的展示/统计列」措辞冲突；比率参与计价与费率，确实是业务计算。
- `DATA-q-04` 把所有导出都推给异步任务，而 ADR-0031 规定 5 万行以内同步流式 CSV。

这些是长期约定，不是单张表的字段细节；改一次要动全部后续迁移，因此单独记录理由。

## 决定

1. **表名与主键**：表名小写下划线、**单数**；SQL 保留字加服务前缀（`trade_order`、`member_user`），其余裸名单数；主键统一 `bigint GENERATED ALWAYS AS IDENTITY`。对外只暴露 `code`/`no`，不把自增 ID 当业务标识。已存在的复数日志表统一改为单数：`order_status_log`、`approval_log`、`note_status_log`、`ticket_log`。
2. **跨服务引用**：同库内才建外键；跨服务只存对方**不可变主键 ID**（如 `order_id`、`delivery_note_id`），并注明归属服务、不建约束；对外接口与业务语义用业务号（`order_no`、`delivery_note_no`），不得把内部 ID 当对外标识。纯展示/对账若只需要业务号，也可以存业务号。
3. **生命周期**：`MUST NOT` 使用 `deleted_at` 软删。业务单据的生命周期只有三种动作——归档（archive）、匿名化（anonymize）、状态终结；不需要留档的数据按保留期硬删除。账本、审计、日志不软删、不匿名化，到期按保留策略归档或清理。
4. **时间戳**：普通表带 `created_at`/`updated_at`（`timestamptz`）；append-only 表（`audit_log`、账本、日志）只要求 `created_at`，不要求 `updated_at`，也不提供更新语义。
5. **角色**：主库只有 `owner`（迁移/DDL）与 `<svc>_app`（DML，无 DDL）；**不设主库只读报表角色**。报表、导出、BI 一律走服务接口（受 scope 与审计约束）；archive 库保留只读账号与独立只读数据源。将来确实需要直连分析库时，另开 ADR。
6. **类型**：金额 `bigint` 分、比率 `numeric(6,4)`、时间 `timestamptz`；`MUST NOT` 用 `float`/`money`。`numeric` 允许用于比率与展示/统计列，但金额仍必须是整数分。
7. **归档**：archive 库是主库的**裁剪版**（保留查询与对账必需列，丢大字段），不是同构复制；归档前置条件、单事务分批搬、Transition 守卫、历史查询只查 archive 不 JOIN 实时表，全部按 ADR-0025。
8. **保留动作**：保留期按 `02-nfr.md` 的 `NFR-ret-01` 表；动作是 `archive | delete | anonymize`。删除写 `audit.purge`，匿名化写 `audit.anonymize`，两者都在保留策略任务里执行并进审计。
9. **导出与 scope**：列表默认 `LIMIT ≤ 100`；导出 ≤ `export.sync_max_rows`（默认 5 万）走同步流式 CSV，超限才转异步。后台查询第一个参数是 `scope`，至少覆盖 `store_id`/`city_id`，SQL 用 `store_id = ANY($n)` / `city_id = ANY($n)`；所有单据表保留 `store_id`、`city_id` 冗余列（ADR-0027）。

## 后果

- `docs/agents/rules/data.md` 的 `DATA-name-01/02/03/04`、`DATA-db-01/02/04`、`DATA-mig-04/05/06`、`DATA-q-03/04`、`DATA-keep-01/02/03` 同步改写；新增 `DATA-name-06` 承载冗余列约定。
- `order_status_logs`/`approval_logs`/`note_status_logs`/`ticket_logs` 在 ADR 与规格里统一为单数；`audit_log` 保持单数。
- 不再有软删：订单走归档，用户走匿名化，其他表用状态字段；查询「未删除」不再需要 `WHERE deleted_at IS NULL`。
- 主库少一个报表角色，报表链路必须经服务；好处是没有第二套直连凭据与绕过 scope 的入口。
- 比率可以继续用 `numeric(6,4)`，但金额列仍然只能是 `bigint` 分；review 时按「是否参与业务计算」判断，而不是按类型一刀切。
- `app/service/platform/migrations/00001_ping.sql` 改为 `created_at`（append-only，不补 `updated_at`），并重新生成 sqlc 模型。
- ADR-0022 的「六条」改为「七条」，ADR-0005 的「int 枚举」改为「DB ENUM」；两处都是陈旧表述，不改变既有决定。

## 考虑过的替代

- **强制复数**：与已固化的 `audit_log`/`pick_task` 等名字冲突，要改一圈 ADR 和迁移；收益只是「表名像集合」的直觉。
- **跨服务只存业务号**：业务号可读，但改号/补号会破坏关联，且分页与对账需要稳定键；内部 ID 更稳。代价是跨服务查询要多一次业务号映射。
- **软删白名单**：能保留「删除」语义，但与归档搬行、匿名化保留行冲突，还会让所有查询带 `deleted_at IS NULL`；收益低于复杂度。
- **主库只读报表角色**：报表方便，但多一套凭据、绕过 scope、审计难覆盖；首发报表量不足以抵消。
- **比率用整数基点**：避免 `numeric`，但费率、折扣、分摊的可读性差，且现有 ADR 已用 `numeric(6,4)`。

## 状态

Accepted，2026-12-02。修正 ADR-0022（六→七）、ADR-0005（int→DB ENUM）；与 ADR-0024、ADR-0025、ADR-0027、ADR-0031、ADR-0060、ADR-0070 一致。

