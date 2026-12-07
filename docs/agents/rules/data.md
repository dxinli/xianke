# 数据模型约束

库与角色、命名与类型、迁移、查询写入、保留归档。本文件是数据模型约束的唯一正文；表、字段、索引与约束以 `app/service/<svc>/migrations/` 的 goose 迁移为唯一 schema 源，本文件不复制清单。

## 0. 术语与 scope 模型

- **scope**：调用方在数据维度上的授权集合。数据模型不写死业务维度名，用统一抽象：
  - 单据表存 `scope_<dim>_id` 冗余列；维度清单、层级与列名由项目 scope schema 声明。
  - 查询以 `scope` 为参数，SQL 用 `scope_<dim>_id = ANY($n)`；附加过滤维度同样用 `<dim>_id = ANY($n)`。
  - 结构化配置表用 `scope_type` / `scope_id`；`scope_type` 取 `global` 或项目 scope schema 中声明的层级，`scope_id` 对应该层级的值。
- 本文件中的 `<dim>` 是占位符，由项目替换；通用规则不绑定具体业务维度。

## 1. 库与角色

- **DATA-db-01**：每服务一个主库；archive 库是可选独立库。跨服务取数只经 gRPC 或领域事件；禁止跨库直连、跨库 JOIN、跨库外键、跨库事务。
- **DATA-db-02**：主库只有两个角色——`owner`（迁移与 DDL）、`<svc>_app`（DML，无 DDL）；应用连接串只能拿 `<svc>_app`。不设主库只读报表角色；报表与导出走服务接口。archive 库单独授予只读账号与独立只读数据源。
- **DATA-db-03**：单主写入，读走主库；不引入读副本。确需引入时必须单独评审并更新本约束。
- **DATA-db-04**：扩展放在 `ext_json jsonb`；禁止用 `ext_json` 承载当前语义。
- **DATA-db-05**：不做分库分表；所有业务单据表保留项目 scope schema 声明的冗余 `scope_<dim>_id` 列，用于数据范围过滤与将来按 scope 维度拆分。

## 2. 命名与结构

- **DATA-name-01**：表名小写下划线、单数；SQL 保留字加服务前缀（如 `<svc>_<entity>`），其余裸名单数。主键 `bigint GENERATED ALWAYS AS IDENTITY`；对外用不可枚举的 `code` / `no` 列，不暴露自增 id 作为业务标识。
- **DATA-name-02**：普通表带 `created_at` / `updated_at`（`timestamptz`）；append-only 表（`audit_log`、账本、日志）只要求 `created_at`。禁止 `deleted_at` 软删；业务单据生命周期只有归档、匿名化、状态终结三种动作，不需要留档的数据按保留期硬删除。
- **DATA-name-03**：外键只在同库内使用；跨服务引用存对方不可变主键 ID 并注明归属服务，不建约束；对外与业务语义用业务号，不得把内部 ID 当对外标识。
- **DATA-name-04**：金额 `bigint`（分）、比率 `numeric(6,4)`、时间 `timestamptz`；禁止 `float` / `money`。金额列不用 `numeric`；`numeric` 只用于比率与展示/统计列，且显式精度。
- **DATA-name-05**：状态列用 DB `ENUM`，只加不删不改名；新增值用无事务迁移 `ALTER TYPE ... ADD VALUE`，同一发布内读取端先容忍未知值；运营码表用普通表 `code` / `label_key` / `enabled` / `sort`，不用 ENUM；码表 `code` 不删除，只允许新增 `disabled_at`。
- **DATA-name-06**：所有业务单据表保留项目 scope schema 声明的 `scope_<dim>_id` 列；后台查询的 `scope` 至少覆盖主维度，SQL 用 `scope_<dim>_id = ANY($n)`；附加过滤维度用 `<dim>_id = ANY($n)`。
- **DATA-name-07**：同库外键命名 `<table>_<column>_fkey`，索引命名 `<table>_<cols>_idx`；跨服务引用不建外键；外键默认 `ON DELETE RESTRICT`，需要级联时在迁移注释写明理由。
- **DATA-name-08**：`updated_at` 由应用在 `UPDATE` 时显式赋值（`updated_at = now()`），禁止触发器；append-only 表没有 `updated_at`。
- **DATA-name-09**：JSONB 只用于 `ext_json` 等显式扩展列；禁止用 JSONB 承载当前业务规则或可查询的业务字段。文本列在迁移注释写上限，超长截断由服务层负责。
- **DATA-name-10**：每服务一张 `audit_log`（append-only，`actor` / `scope` / `action` / `object_type` / `object_id` / `before` / `after` / `reason` / `request_id` / `created_at`）；跨服务汇总表 `audit_index` 只存「服务 + 对象 + 审计 id + 时间」，由 outbox 回填，不做跨库写。`audit_log` 只授 `INSERT`，应用层不提供删改接口，每日校验行数与 outbox 事件数一致；不做哈希链。
- **DATA-name-11**：多行或多维业务规则用结构化配置表：一行一个规则项，列为强类型（金额 `bigint` 分、比率 `numeric(6,4)`、时间 `timestamptz`），并带 `version`、`scope_type`、`scope_id`、`effective_at`；表名 `<svc>_<domain>_rule`，由所属服务迁移创建。禁止用自由 JSON、DSL、表达式或编码字符串承载规则；`user` 级只允许标量键，结构化表只到 `global` 或项目 scope schema 声明的层级。
- **DATA-name-12**：幂等记录落 PG，保留 24 小时，唯一键 `(caller_type, caller_id, key)`；只对成功响应落快照（状态 + 响应体 + code），业务拒绝不落快照并释放占位；同键并发等待首个结果。`scope` 不参与幂等键。外部回调用外部流水号唯一索引防重。
- **DATA-name-13**：不做物化视图与搜索索引表；列表直接 SQL + 索引，热点聚合走 Redis（key 含 scope 与版本）；物化视图需单独评审。
- **DATA-name-14**：业务单据表首发不分区；索引按查询维度建 `(scope_<dim>_id, created_at)` / `(owner_id, created_at)`；行数 > 1000 万或单表 > 100GB 时先评审分区，不默默继续。
- **DATA-name-15**：任务、日志类表只存摘要与业务键（类型、业务号、模板版本、内容摘要、结果、重试次数），不落渲染全文、大对象或可重建内容。

## 3. 迁移

- **DATA-mig-01**：goose 是唯一 schema 源，文件名零填充连续（`00001_xxx.sql`）；禁止 ORM 自动迁移或 `schema-dump` 旁路。
- **DATA-mig-02**：迁移是发布流水线的独立步骤，先跑完再滚动重启应用；应用启动不做自动迁移；生产禁止执行 `down`，出错前滚修复。
- **DATA-mig-03**：结构变更走 expand–contract（先加可空列/新表 → 双写或回填 → 切读 → 后删）；禁止在同一次发布里破坏旧版本读写。
- **DATA-mig-04**：迁移会话设 `lock_timeout='3s'`、`statement_timeout='60s'`；大表索引用 `CREATE INDEX CONCURRENTLY`，文件首行 `-- +goose NO TRANSACTION`，单独 review；单次 >10s 视为需拆分。
- **DATA-mig-05**：只从固定迁移机执行，发布脚本外层 `flock`，不另写锁代码；`<svc>_owner` 只做迁移（可 DDL），`<svc>_app` 只给 DML 与序列权限，运行期不能 DDL。
- **DATA-mig-06**：跨服务基准种子（配置、字典、外部渠道参数等）进共享服务迁移；服务内码表进本服务迁移；两者幂等 upsert。演示与压测数据不进迁移，放 `seed/<svc>/<env>.sql`，只在 dev/staging 跑；批量灌数用 `COPY`，不用逐行 INSERT；生成脚本进 `seed/` 并被 CI 忽略。
- **DATA-mig-07**：archive 库 schema 也走迁移，源文件在 `app/service/<svc>/migrations/archive/`，入口 `make migrate-<svc>-archive`；归档表是主表的裁剪版（保留查询与对账必需列，丢大字段），不是同构复制。
- **DATA-mig-08**：复杂 DDL 先做一次性 spike 验证再落迁移；ENUM、限定名 + `IF NOT EXISTS`、`DO $$`、分区、生成列、`RENAME` 的更严格用法以验证结论为准。

## 4. 查询与写入

- **DATA-q-01**：读用 sqlc 生成的查询；只有七条写路径白名单手写 pgx 且必须检查 `RowsAffected`：有限额度条件更新与锁定/释放、批次按到期顺序扣减 + 流水、账本与物化余额同事务、状态转移守卫、资源预占与释放、预占确认/释放、对账断言；禁止「先 SELECT 再 UPDATE」。
- **DATA-q-02**：所有业务写操作要么带幂等键要么带条件（`WHERE status = ...` / `WHERE available >= n`），禁止凭「先查后改」实现状态守卫；审计、outbox、job 等基础设施写入不要求用户幂等键，但必须可重入。
- **DATA-q-03**：后台查询第一个参数是 `scope`，至少覆盖主 scope 维度；SQL 用 `scope_<dim>_id = ANY($n)`，漏传编译不过。
- **DATA-q-04**：分页只用 keyset（`(created_at, id)` 游标），禁止深 `OFFSET`；列表 `LIMIT` 由 `page_size` 约束。导出按 `export.sync_max_rows`（默认 5 万行）分档：阈值内同步流式，超限转异步任务。
- **DATA-q-05**：账本类表 append-only，余额是物化列；每日断言「账本求和 = 余额 = Σ 批次剩余」。
- **DATA-q-06**：`biz` 定义 Repo、`data` 实现；`sqlcgen.Queries` 不出 `data` 包；事务只有 `data.Tx(ctx, fn)`，内部 `WithTx` 绑同一 `pgx.Tx`，两种查询混用；列表默认 `sqlc.narg` 固定查询（≤4 筛选），导出用 `pkg/querybuilder`（列/排序白名单 + 参数化）。
- **DATA-q-07**：Redis 只放可丢数据（缓存、令牌、限流计数、短期幂等）；扣减、锁定、释放只以 PG 条件更新为权威，Redis 丢数据不得造成超额分配或资金差错。

## 5. 保留、归档与销毁

- **DATA-keep-01**：保留期按数据类别执行——业务单据 5 年（按月归档、只读）、账本与对账差异 5 年、审计 1 年、身份影像 90 天、轨迹 90 天、内容 3 年、应用日志 30 天（待定）。动作是 `archive | delete | anonymize`，由一张保留策略表（表 / 时间列 / 期限 / 动作）驱动，只由一个定时任务执行。注销用户 PII 匿名化并保留不可逆哈希；单据金额、账本、对账按法定留存保留，PII 字段掩码。
- **DATA-keep-02**：归档条件是「终态 + 无在途」：业务单据与执行记录终态、无在途资金动作、无未结冲正、无未结工单、距终态 ≥ `archive.min_age_days`（默认 90）。单事务分批搬入独立 archive 库，`INSERT ... SELECT` 与 `DELETE ... RETURNING` 计数必须相等，按 `id` 游标推进、幂等可重入；archive 只读账号访问，历史查询只查 archive、不 JOIN 实时表；归档后禁止任何状态迁移，状态迁移入口先查归档标记。
- **DATA-keep-03**：删除与匿名化都是系统动作，必须写审计：删除写 `audit.purge`，匿名化写 `audit.anonymize`；两者都在保留策略任务里执行。
- **DATA-keep-04**：archive 是同集群内每服务一个独立 database（如 `<svc>_archive`），保留只读账号与独立只读数据源；归档数据不参与实时事务，不作为备份或导出格式。
- **DATA-keep-05**：outbox 保留期不短于备份窗口；恢复后按序重放对齐。

## 6. 条款索引

`DATA-db-01..05` · `DATA-name-01..15` · `DATA-mig-01..08` · `DATA-q-01..07` · `DATA-keep-01..05`。共 40 条。
