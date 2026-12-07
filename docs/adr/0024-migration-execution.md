# ADR-0024 迁移作为独立发布步骤，前滚修复不跑 down

迁移由发布流水线在应用重启**之前**用独立步骤执行，只从一台「迁移机」跑并加 `flock`；迁移角色与运行角色分离；生产禁止执行 `down`，破坏性变更走 expand-contract。因为单 PG 集群、每服务一个 database、跨库无外键，迁移只需按服务各自执行，没有全局顺序问题。

## 背景

- 库布局已定：单 PG 集群，`trade`/`catalog`/`fulfillment`/`member`/`platform` 各一个 database，服务间无跨库外键，跨库读只能走接口。
- 迁移在 `app/service/<svc>/migrations/*.sql`（goose），是 schema 的唯一事实源；sqlc 静态解析同一目录（见 ADR-0022）。
- 运行拓扑是 2 台云主机跑同一套 Compose（见 ADR-0004），两台都会接流量、都会重启，任何「应用启动时顺手迁移」的做法都会在双机上并发跑同一批 DDL。

## 决定

1. **执行时机与执行者**：发布流水线中 `migrate` 是独立步骤，先跑完再滚动重启应用。每个服务一个迁移入口（`compose run --rm migrate-<svc>`），镜像内置 goose 与 `app/service/<svc>/migrations`；任一服务迁移失败即中止发布，不重启应用。应用启动**不做**自动迁移。
2. **并发保护**：迁移只从固定的「迁移机」角色执行，发布脚本外层加 `flock`。不引入额外锁代码；不依赖迁移自身的 `IF NOT EXISTS` 幂等来对抗并发。
3. **角色分离**：`<svc>_owner` 只用于迁移（可 DDL），`<svc>_app` 只给 DML 与序列权限、不能 `DROP`/`ALTER`。运行期漏写进代码的 DDL 会直接报错，而不是悄悄改掉生产 schema。
4. **兼容窗口**：expand-contract——先加（新列/新表）→ 双写或先读旧 → 下一个发布再删。生产**禁止执行 down**，出错一律前滚修复；迁移必须能被上一个版本的代码使用（发布期间新旧实例并存）。
5. **长迁移**：每个迁移文件头部统一 `SET lock_timeout = '3s'; SET statement_timeout = '60s';`；大表索引必须 `CREATE INDEX CONCURRENTLY` 并标 `-- +goose NO TRANSACTION`，这类文件单独 review；单次迁移超过 10s 视为需要拆分。
6. **种子数据**：跨服务基准数据（配置键、支付渠道、字典、费率）进 `platform` 的迁移；各服务自己的枚举码表（如 `cancel_reason`）进本服务迁移。两者都用幂等 upsert。**演示数据与压测数据不进迁移**：需要时用 `seed/<svc>/<env>.sql` 脚本显式执行，且只在 dev/staging 用。

## 后果

- 发布步骤变成「迁移 → 重启」，顺序错了会先在应用侧报错而不是先改坏库；回滚只回代码 tag，不回滚 schema（schema 必须已经向后兼容）。
- 两台主机都能重启应用，但只有迁移机能改 schema，避免了双跑 DDL 的偶发死锁与半成品索引。
- 应用账号拿到 DDL 权限的路径被封住，误发 `ALTER` 会立即失败，便于在测试期发现。
- `CREATE INDEX CONCURRENTLY` 与 `ALTER TYPE ... ADD VALUE` 这类不能进事务的语句必须显式标注，迁移 author 需要知道这条规则。
- 归档、分区维护这类周期性 DDL 不在本 ADR 范围，按运维详设定。
- 迁移里出现「看起来像演示数据」的行（假门店、假商品、测试手机号）视为评审缺陷；`seed/` 脚本不进 prod 发布流水线。

## 考虑过的替代

- **应用启动时自动迁移**：省一个发布步骤，但双机并发跑 DDL；一旦迁移失败，应用已经起来了，故障面更大。
- **允许生产执行 goose down**：看着能快速回退，但 down 段在生产几乎从不被验证，跑起来比前滚更危险；而且与「双实例并存」的发布方式冲突。
- **每个服务独立加 PG advisory lock**：更通用，但要多写包装代码与锁超时处理，在「一台迁移机」的拓扑下收益为零。
- **所有迁移集中到一个仓库目录**：会让服务边界在迁移层失效，也让 sqlc 的 per-service package 配不起来。

