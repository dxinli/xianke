# 03 数据规格

> **权威**：**库结构与字段定义只以 `app/service/<svc>/migrations/` 的 goose 迁移为准**（归档库在 `app/service/<svc>/migrations/archive/`）；sqlc 生成的类型是查询侧的唯一映射。本文件声明数据层的**约定与边界**，**不含任何表、字段、索引清单**——清单由迁移本身承载，重复一份必然漂移。

> **边界**：单个功能新增表/字段时，写在它自己的迁移里，不回写本文件；只有「改变约定」才改这里。

## 0.1 阅读与编号约定

- 规范用语 `MUST`/`MUST NOT`/`SHOULD`/`MAY`；条款编号 `DATA-<区>-<序号>`（`db` 库与角色 / `name` 命名与结构 / `mig` 迁移 / `q` 查询 / `keep` 保留）。
- 改动任何 `MUST` 时必须同时改对应 ADR 与 `docs/agents/rules/delivery-and-repo.md`。

## 1. 库、角色与访问边界

- **DATA-db-01** `MUST`：每服务一个**主库**（`trade`/`catalog`/`fulfillment`/`member`/`platform`）；archive 库是可选的独立库（见 `DATA-keep-02`）。跨服务取数只经 gRPC 或领域事件；`MUST NOT` 跨库直连、跨库 JOIN、跨库外键、跨库事务（ADR-0021、ADR-0025）。
- **DATA-db-02** `MUST`：主库只有两个角色——`owner`（迁移与 DDL）、`<svc>_app`（DML，无 DDL）；应用连接串只能拿 `<svc>_app`。**不设主库只读报表角色**；报表/导出走服务接口。archive 库保留只读账号与独立只读数据源（ADR-0024、ADR-0025、ADR-0095）。
- **DATA-db-03** `MUST`：单主写入，读走主库；读副本不是架构的一部分（引入需 ADR）。
- **DATA-db-04** `MUST`：扩展放在 `ext_json jsonb`，`MUST NOT` 用 `ext_json` 承载当前语义（ADR-0060）。

## 2. 命名与结构约定

- **DATA-name-01** `MUST`：表名小写下划线、**单数**；SQL 保留字加服务前缀（`trade_order`、`member_user`），其余裸名单数。主键 `bigint GENERATED ALWAYS AS IDENTITY`；对外暴露时用不可枚举的 `code`/`no` 列，不暴露自增 id 作为业务标识（ADR-0095）。
- **DATA-name-02** `MUST`：普通表带 `created_at`/`updated_at`（`timestamptz`）；append-only 表（`audit_log`、账本、日志）只要求 `created_at`，不要求 `updated_at`。`MUST NOT` 用 `deleted_at` 软删；业务单据生命周期只有归档、匿名化、状态终结三种动作，不需要留档的数据按保留期硬删除（`DATA-keep-01`）（ADR-0025、ADR-0095）。
- **DATA-name-03** `MUST`：外键**只在同库内**使用；跨服务引用存对方**不可变主键 ID**（如 `order_id`、`delivery_note_id`）并注明归属服务，不建约束；对外与业务语义用业务号（如 `order_no`），不得把内部 ID 当对外标识（ADR-0021、ADR-0075、ADR-0078）。
- **DATA-name-04** `MUST`：金额 `bigint`（分）、比率 `numeric(6,4)`、时间 `timestamptz`；`MUST NOT` 用 `float`/`money` 类型。`numeric` 允许用于比率与展示/统计列，金额仍必须是整数分（ADR-0006、ADR-0095）。
- **DATA-name-05** `MUST`：状态列用 DB `ENUM` 且只加不删不改名；运营码表（可配置的枚举）用表 + `label_key`，不用 ENUM（ADR-0070）。
- **DATA-name-06** `MUST`：所有单据表保留 `store_id`、`city_id` 冗余列（下单时从门店快照写入）；后台查询的 `scope` 至少覆盖 `store_id`/`city_id`，SQL 用 `store_id = ANY($n)` / `city_id = ANY($n)`；品类范围用 `category_id = ANY($n)`（ADR-0027、ADR-0095）。
- **DATA-name-07** `MUST`：同库外键命名 `<table>_<column>_fkey`，索引命名 `<table>_<cols>_idx`；跨服务引用不建外键（`DATA-name-03`）。外键默认 `ON DELETE RESTRICT`，需要级联时在迁移注释写明理由。
- **DATA-name-08** `MUST`：`updated_at` 由应用在 `UPDATE` 时显式赋值（`updated_at = now()`），`MUST NOT` 用触发器；append-only 表没有 `updated_at`（`DATA-name-02`）。
- **DATA-name-09** `MUST`：JSONB 只用于 `ext_json` 等显式扩展列，`MUST NOT` 用 JSONB 承载当前业务规则或可查询的业务字段；文本列在迁移注释写上限，超长截断由服务层负责。

## 3. 迁移

- **DATA-mig-01** `MUST`：goose 是唯一 schema 源，文件名零填充连续（`00001_xxx.sql`）；`MUST NOT` 用 ORM 自动迁移或 `schema-dump` 旁路（ADR-0022、ADR-0024）。
- **DATA-mig-02** `MUST`：迁移是**发布流水线的独立步骤**，不在应用启动时执行；执行加 `flock` 单实例，生产禁 `down`（ADR-0024）。
- **DATA-mig-03** `MUST`：结构变更走 expand–contract（先加可空列/新表 → 双写或回填 → 切读 → 后删），`MUST NOT` 在同一次发布里破坏旧版本读写。
- **DATA-mig-04** `MUST`：迁移会话设 `lock_timeout='3s'`、`statement_timeout='60s'`；大表索引 `CONCURRENTLY`，单独 review，需要时单独发布（ADR-0024）。
- **DATA-mig-05** `MUST`：跨服务基准种子（配置键/支付渠道/字典/费率）进 `platform` 迁移；各服务码表进本服务迁移；两者幂等 upsert。演示/压测数据只放 `seed/<svc>/<env>.sql`，且只在 dev/staging 跑（ADR-0024）。
- **DATA-mig-06** `MUST`：archive 库的 schema 也走迁移，源文件在 `app/service/<svc>/migrations/archive/`，入口 `make migrate-<svc>-archive`；归档表是主表的**裁剪版**（保留查询与对账必需列，丢大字段），不是同构复制（ADR-0025）。
- **DATA-mig-07** `MUST`：迁移文件含 `CREATE INDEX CONCURRENTLY` 时首行必须是 `-- +goose NO TRANSACTION`；goose 事务模式下执行会直接失败（ADR-0024）。

## 4. 查询与写入

- **DATA-q-01** `MUST`：读用 sqlc 生成的查询；只有七条写路径白名单手写 pgx 且必须检查 `RowsAffected`（ADR-0022，经 ADR-0062、ADR-0066 扩为七条）。
- **DATA-q-02** `MUST`：所有**业务写操作**要么带幂等键要么带条件（`WHERE status = ...` / `WHERE available >= n`），`MUST NOT` 凭「先查后改」实现状态守卫；审计、outbox、job 等基础设施写入不要求用户幂等键，但必须可重入（ADR-0005、ADR-0008、ADR-0022）。
- **DATA-q-03** `MUST`：后台查询第一个参数是 `scope`，至少覆盖 `store_id`/`city_id`；SQL 用 `store_id = ANY($n)` / `city_id = ANY($n)`，漏传编译不过；结构约定见 `DATA-name-06`（ADR-0027）。
- **DATA-q-04** `MUST`：分页用 keyset（`(created_at, id)` 游标），`MUST NOT` 深 `OFFSET`；列表默认 `LIMIT ≤ 100`；导出 ≤ `export.sync_max_rows`（默认 5 万行）走同步流式 CSV，超限才转异步任务（ADR-0031）。
- **DATA-q-05** `MUST`：账本类表 append-only，余额是物化列；每日断言「账本求和 = 余额 = Σ 批次剩余」（ADR-0011）。

## 5. 保留与归档

- **DATA-keep-01** `MUST`：保留期以 `02-nfr.md` 的 `NFR-ret-01` 表为准——订单/支付/退款/账本 5 年、审计 1 年、身份证影像 90 天、骑手/履约轨迹 90 天、评价与 UGC 3 年、应用日志 30 天（待定）；动作是 `archive | delete | anonymize`，由一张保留策略表驱动。注销用户 PII 按 ADR-0025 匿名化（保留不可逆哈希），不在此表内（ADR-0012、ADR-0025、ADR-0053、ADR-0060、ADR-0061、ADR-0069）。
- **DATA-keep-02** `MUST`：归档条件是「终态 + 无在途」，具体为：订单/履约终态；无在途退款；无未结冲红；无未结工单；距终态 ≥ `archive.min_age_days`（默认 90）。单事务分批搬入独立 archive 库，`INSERT` 与 `DELETE ... RETURNING` 计数必须相等，按 `id` 游标推进、幂等可重入；archive 只读账号访问，历史查询只查 archive、不 JOIN 实时表；归档后禁止任何状态迁移，`trade.Transition` 先查归档标记（ADR-0025）。
- **DATA-keep-03** `MUST`：删除与匿名化都是系统动作，必须写审计：删除写 `audit.purge`，匿名化写 `audit.anonymize`；两者都在保留策略任务里执行，并进审计（ADR-0069、ADR-0095）。

## 6. 与其它规格的边界

| 内容 | 归属 |
| --- | --- |
| 表、字段、约束、索引 | `app/service/<svc>/migrations/`（**唯一权威**） |
| 归档库表结构 | `app/service/<svc>/migrations/archive/` |
| 查询与生成类型 | `sqlc` 配置 + 生成代码 |
| 数据权威归属（谁可写哪类数据） | `ARCH-auth-02` 的权威表 |
| 审计字段与保留要求 | `SEC-audit-01`–`SEC-audit-09`、`NFR-ret-01` |
| 容量与增长假设 | `02-nfr.md`、ADR-0065 |

## 7. 条款索引

`DATA-db-01..04` · `DATA-name-01..09` · `DATA-mig-01..07` · `DATA-q-01..05` · `DATA-keep-01..03`。共 28 条。
