# 03 数据规格

> **权威**：**库结构与字段定义只以 `app/service/<svc>/migrations/` 的 goose 迁移为准**；sqlc 生成的类型是查询侧的唯一映射。本文件声明数据层的**约定与边界**，**不含任何表、字段、索引清单**——清单由迁移本身承载，重复一份必然漂移。

> **边界**：单个功能新增表/字段时，写在它自己的迁移里，不回写本文件；只有「改变约定」才改这里。

## 0.1 阅读与编号约定

- 规范用语 `MUST`/`MUST NOT`/`SHOULD`/`MAY`；条款编号 `DATA-<区>-<序号>`（`db` 库与角色 / `name` 命名 / `type` 类型 / `mig` 迁移 / `q` 查询 / `keep` 保留）。
- 改动任何 `MUST` 时必须同时改对应 ADR 与 `docs/agents/rules/delivery-and-repo.md`。

## 1. 库、角色与访问边界

- **DATA-db-01** `MUST`：每服务一个 database（`trade`/`catalog`/`fulfillment`/`member`/`platform`），跨库访问一律经 gRPC；`MUST NOT` 跨库 JOIN、跨库外键、跨库事务（ADR-0021）。
- **DATA-db-02** `MUST`：每库三角色——`owner`（迁移与 DDL）、`<svc>_app`（DML，无 DDL）、只读报表角色；应用连接串只能拿 `<svc>_app`（ADR-0024、ADR-0069）。
- **DATA-db-03** `MUST`：单主写入，读走主库；读副本不是架构的一部分（引入需 ADR）。
- **DATA-db-04** `MUST`：扩展放在 `ext jsonb`，`MUST NOT` 用 `ext` 承载当前语义（ADR-0060）。

## 2. 命名与结构约定

- **DATA-name-01** `MUST`：表名小写下划线、复数；主键 `bigserial`（对外暴露时用不可枚举的 `code`/`no` 列，不暴露自增 id 作为业务标识）。
- **DATA-name-02** `MUST`：每表带 `created_at`/`updated_at`（`timestamptz`），软删只用 `deleted_at` 且仅对允许软删的表（订单/用户等审计对象）；`MUST NOT` 对账本类表用软删（append-only）。
- **DATA-name-03** `MUST`：外键**只在同库内**使用；跨服务引用只存对方的业务号（如 `order_no`）并注明归属服务，不建约束（ADR-0021）。
- **DATA-name-04** `MUST`：金额 `bigint`（分）、比率 `numeric(6,4)`、时间 `timestamptz`；`MUST NOT` 用 `float`/`money` 类型（ADR-0006）。
- **DATA-name-05** `MUST`：状态列用 DB `ENUM` 且只加不删不改名；运营码表（可配置的枚举）用表 + `label_key`，不用 ENUM（ADR-0070）。

## 3. 迁移

- **DATA-mig-01** `MUST`：goose 是唯一 schema 源，文件名零填充连续（`00001_xxx.sql`）；`MUST NOT` 用 ORM 自动迁移或 `schema-dump` 旁路（ADR-0022、ADR-0024）。
- **DATA-mig-02** `MUST`：迁移是**发布流水线的独立步骤**，不在应用启动时执行；执行加 `flock` 单实例，生产禁 `down`（ADR-0024）。
- **DATA-mig-03** `MUST`：结构变更走 expand–contract（先加可空列/新表 → 双写或回填 → 切读 → 后删），`MUST NOT` 在同一次发布里破坏旧版本读写。
- **DATA-mig-04** `MUST`：迁移会话设 `lock_timeout='3s'`、`statement_timeout='60s'`；大表索引 `CONCURRENTLY` 单独 review 并单独发布（ADR-0024）。
- **DATA-mig-05** `MUST`：种子数据进归属服务的迁移或 `seed/` 脚本，`MUST NOT` 把演示数据写进迁移（ADR-0024）。
- **DATA-mig-06** `MUST`：归档库的 schema 也走迁移，归档表与主表同构（ADR-0025）。

## 4. 查询与写入

- **DATA-q-01** `MUST`：读用 sqlc 生成的查询；只有七条写路径白名单手写 pgx 且必须检查 `RowsAffected`（ADR-0022）。
- **DATA-q-02** `MUST`：所有写操作要么带幂等键要么带条件（`WHERE status = ...` / `WHERE available >= n`），`MUST NOT` 凭「先查后改」实现状态守卫（ADR-0005、ADR-0008）。
- **DATA-q-03** `MUST`：后台查询第一个参数是 `scope`，SQL 里 `store_id = ANY($n)`；漏传编译不过（ADR-0027）。
- **DATA-q-04** `MUST`：分页用 keyset（`(created_at, id)` 游标），`MUST NOT` 深 `OFFSET`；列表默认 `LIMIT ≤ 100`，导出走异步任务（ADR-0031）。
- **DATA-q-05** `MUST`：账本类表 append-only，余额是物化列；每日断言「账本求和 = 余额 = Σ 批次剩余」（ADR-0011）。

## 5. 保留与归档

- **DATA-keep-01** `MUST`：保留策略表驱动删除/归档——订单与账本 5 年、审计 1 年、身份证影像 90 天、评价 3 年（ADR-0012、ADR-0025）。
- **DATA-keep-02** `MUST`：归档条件是「终态 + 无在途」，单事务分批搬入独立 archive 库，只读账号访问；`MUST NOT` 归档未终结单据（ADR-0025）。
- **DATA-keep-03** `MUST`：删除动作本身写系统审计 `audit.purge`（ADR-0069）。

## 6. 与其它规格的边界

| 内容 | 归属 |
| --- | --- |
| 表、字段、约束、索引 | `app/service/<svc>/migrations/`（**唯一权威**） |
| 查询与生成类型 | `sqlc` 配置 + 生成代码 |
| 数据权威归属（谁可写哪类数据） | `ARCH-auth-02` 的权威表 |
| 审计字段与保留要求 | `SEC-audit-01`–`SEC-audit-09` |
| 容量与增长假设 | `02-nfr.md`、ADR-0065 |

## 7. 条款索引

`DATA-db-01..04` · `DATA-name-01..05` · `DATA-mig-01..06` · `DATA-q-01..05` · `DATA-keep-01..03`。共 23 条。
