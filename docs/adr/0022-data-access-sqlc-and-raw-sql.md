# 读与 CRUD 用 sqlc，写路径手写 pgx

读查询与简单 CRUD 用 **sqlc** 生成（`schema` 直接吃 `app/service/<svc>/migrations`，静态解析、不连库），会资损的写路径坚持**手写 pgx SQL** 并检查受影响行数；不引 gorm / ent 这类运行期 ORM。理由是这套系统真正不能出错的语句只有七条，必须保持 SQL 可见、可 diff 可评审；而其余大量列表/详情/后台 CRUD 用生成代码免掉 `Scan` 与参数绑定样板。

## 七条写路径白名单（必须手写，禁止生成或 ORM）

1. 库存条件更新与锁定/释放：`UPDATE ... WHERE available >= $1`
2. 批次 FEFO 扣减 + 库存流水写入（ADR-0062）
3. 积分 / 券 / 购物卡账本与物化余额的同事务写入
4. 订单三维状态转移守卫：`WHERE status = $from`
5. 时段预占与释放（ADR-0066）
6. 券预占 Confirm / Release 的本地落账
7. 对账断言查询（账本求和 = 余额 = Σ 批次剩余）

每条更新都必须用 `:execrows`（sqlc）或 `RowsAffected()`（pgx）判定业务结果，**禁止「先 SELECT 再 UPDATE」**。

## 形状

- 查询写在 `app/service/<svc>/internal/data/queries/*.sql`，生成到 `app/service/<svc>/internal/data/sqlcgen/`，生成物入库。
- `biz` 定义 Repo 接口，`data` 用 `sqlcgen` 实现；`sqlcgen.Queries` 不出 `data` 包。
- 事务唯一入口仍是 `data.Tx(ctx, fn)`；内部用 `sqlcgen.New(tx).WithTx(tx)` 绑定同一 `pgx.Tx`，手写 SQL 与生成查询在同一事务里混用是允许的。
- 列表默认用 `sqlc.narg` + `WHERE (narg IS NULL OR col = narg)` 写固定查询（每列表 ≤4 个筛选）；导出与自由组合报表走 `pkg/querybuilder`——只接受列白名单 + 排序白名单 + 参数化值，禁止传入原始 SQL 片段。

## Considered Options

- **gorm / ent**：CRUD 更省事，但 schema 在 Go 里再定义一遍，与 goose 迁移成为两个事实源；且会把上面七条语句藏进 DSL，容易写成「先查再改」。
- **全部手写 pgx**：上一版结论。SQL 完全可见，但后台大量简单 CRUD 要写满 `Scan` 与参数结构体，确实是重复劳动。
- **sqlc 覆盖全量（含写路径）**：生成物签名随 SQL 变，写路径的守卫与不变量检查需要相邻代码反复确认；且生成代码里看不见「为什么要检查受影响行数」的意图。

## Consequences

- **goose 迁移是唯一 schema 事实源**；禁止第二份 schema 定义（这也是不选 ent 的主因）。
- 新增列要同时改查询 SQL、扫描结构、生成物；CI 的 `make gen && git diff --exit-code` 负责抓漏改。
- sqlc 对多条件动态筛选表达差，`pkg/querybuilder` 是有意保留的第二条缝，只能出现在导出/报表用例里。
- 每条表仍须显式列清单，禁止 `SELECT *`。
- `schema` 直接指 goose 迁移已由 spike **验证通过**（sqlc v1.31.1，2026-11-29）：ENUM、`public.` 限定名 + `IF NOT EXISTS`、`DO $$` 块、分区表、生成列、`IDENTITY`、跨迁移 `ALTER ... RENAME`、部分唯一索引、`:execrows`、`sqlc.narg` 全部正常，不需要 `schema-dump` 退路。原型留在一次性分支 `spike/sqlc-goose-ddl`，`spike/sqlc-goose-ddl/README.md` 里有逐项结果表。
- 由此固化两条约定：迁移文件名**零填充** `00001_xxx.sql`（sqlc 按字典序解析、goose 按数字解析，两者必须一致）；新增复杂 DDL（`CREATE FUNCTION`、`DO $$` 里建表、分区策略变更）时先在同一个 spike 里补用例，再进迁移。
- 生成物瑕疵用配置校正而不是改 SQL：`jsonb` 覆盖为 `json.RawMessage`、参数名用 `rename` 固定，避免生成签名难看。
