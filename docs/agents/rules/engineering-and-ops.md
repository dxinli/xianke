# 工程、运维与发布约束
归档与对账、依赖降级、缓存限流、异步与文件、容量、测试门禁、观测、故障处置、灰度开城、留缝与首发范围。
> 本文件是这类约束的**唯一正文**；`AGENTS.md` 只留路由。每条末尾的 ADR 链接指向决策原文，改约束先改 ADR 或同步改 ADR。

## 归档与数据保留

- 保留期以 `REQ-DATA-01` 表为准：业务单据 5 年（按月归档、只读）、账本与对账差异 5 年、审计 1 年、身份影像 90 天、评价 3 年。见 `docs/adr/0025-archival-and-retention.md`。
- 归档形态是**同集群内每服务一个独立 archive database**（`trade_archive` …）+ 裁剪版结构；**不**用表分区 detach（PG 要求唯一约束含分区键，会把主键与全部外键改成复合键）。
- 归档库只读账号 + 独立只读数据源；历史查询只查归档库，**禁止与实时表 JOIN**，归档数据不参与实时事务。
- 前置条件全部满足才搬：终态 + 无在途退款 + 无未结冲红 + 无未结工单 + 距终态 ≥ `archive.min_age_days`（默认 90）；**归档后禁止状态迁移**，`Transition` 入口先查归档标记。
- 搬迁用单事务分批 `INSERT ... SELECT` + `DELETE ... RETURNING`，计数不等即回滚；按 `id` 游标推进、幂等可重入。
- 保留策略是代码内一张表（表/时间列/期限/动作 `archive|delete|anonymize`），由**一个**定时任务驱动；审计与影像 `delete`、注销 PII `anonymize`、评价 `archive`。
- 归档库 schema 也走迁移：`app/service/<svc>/migrations/archive/` + `migrate-<svc>-archive`，同一迁移机同一 goose 版本。

## 对账与日结

- 7 类对账（支付/退款/卡券/积分/停车/存管/饭卡）由 `platform` 统一调度；各服务只实现「按 `biz_date` 导出当日落账摘要」的 gRPC 流式接口。见 `docs/adr/0026-reconciliation-across-services.md`。
- 对账作业**不直连其他服务的库**，也不靠事件流重放重建当日流水（事件至少一次、非账本全量口径）。
- 渠道流水先落 `trade.channel_settlement`（`channel + biz_date` 唯一）再比对；可回溯、可重跑、文件留档。
- 匹配键用渠道 `transaction_id`，金额精确到分；渠道手续费单列、不参与订单应收比较；差 1 分也进差异台账。
- 单边账只落 `recon_diff` 挂账，**不自动退款、不自动补单**；补偿动作走幂等与审计。
- 每个 `(渠道, biz_date)` 一条 `recon_batch`（状态/拉取水位/总笔数/差异数），失败可幂等重跑并留版本；差异率超 0.01% 只生成「暂停该城市放量」待办，由人确认后改灰度配置。
- `M24-09` 与 `M27-02` 共用一个作业实现；饭卡为线下人工口径，不做自动冲正。

## 外部依赖与降级

- 每个外部依赖一个窄端口接口 + 一份实现，放在**使用它的服务内**：支付/退款/对账渠道在 `trade`，短信与客服消息在 `platform`，地图与围栏在 `catalog`/`fulfillment`，ERP/POS 同步在 `catalog` 与 `trade`。`pkg/` 只放机制（客户端包装、验签、重试、熔断），不放业务端口。见 `docs/adr/0028-external-dependency-adapters.md`。
- 外部调用必须显式超时（默认 3s，支付/退款 10s）；只有幂等请求自动重试（指数退避、最多 2 次）；熔断按「依赖 + 操作」维度半开探测；熔断打开即上报并走降级分支。禁止裸 `http.Get` / 裸 client。
- 支付渠道按配置按城市/端/金额档路由；故障切备用**只影响新单**，在途支付按原渠道查单与退款；切换留审计。
- ERP/POS 断连按门店进「降级标记」（带最后成功时间与 TTL），降级期库存**只减不增**；恢复后跑差异对账、差异挂账人工修正。
- 第三方回调由 nginx 直连服务的 `/callback/<channel>`（或接入层无鉴权专用路由），验签 + `transaction_id` 唯一幂等，**不走用户令牌**，单独限流白名单。
- 每依赖一个 `dep.<name>.enabled` + 降级模式（`normal`/`read_only`/`disabled`），进配置中心并留审计；运维手册写清「关掉后用户看到什么」。

## 缓存

- 只有 **Redis 一层**；进程内只缓存配置快照与静态字典（启动加载 + 60 秒版本轮询），业务数据不进进程内缓存。见 `docs/adr/0029-cache-layering-and-invalidation.md`。
- 价格/商品 key 携带 `price_version`（`catalog:store_sku:<store>:<sku>:v<price_version>`）；改价换 key、TTL 10 分钟自然退场，**不做主动删 key**。
- 库存只缓存「展示值」（TTL 5s）；扣减/锁定/释放只走 PG 条件更新；miss 回源 PG，不返回上次的值。
- 券只缓存模板静态属性；**可用性与余额实时查 `member`**，券预占仍走 Lock/Confirm/Release。
- `pkg/cache` 统一提供 singleflight、TTL 抖动 ±10%、热门门店预热；**回源失败返回错误并降级，不回退过期值**。
- 拼装多次取数必须 `MGET`/pipeline，禁止串行 `GET`。
- 每小时采样 200 个 key（价格、库存展示）与库比对，偏差率 >1% 告警，不自动修复。
- 缓存键必须含 scope 维度（ADR-0027）。

## 限流与风控

- 限流只有两层：nginx（IP/连接粗限流）+ **接入层按「用户/设备 × 接口」令牌桶**（Redis 计数）；服务内不自建限流，渠道回调入口单独白名单。见 `docs/adr/0030-rate-limiting-and-risk-control.md`。
- 维度优先级 用户 > 设备 > IP > 门店；未登录用「设备 + IP」组合；超限返回统一错误码 + `retry_after`，文案区分「操作太快」与「今日次数用完」。
- **不建秒杀专用通道**（不预扣库存、不异步落单）；秒杀走普通下单链路 + 限流 + PG 条件更新。
- 券超发：Redis 计数快筛 + **PG 唯一约束/条件更新兜底**，不一致以 PG 为准并回写校正。
- **不做真排队**（不进有序队列、不异步下单）；9.6 的「排队」只体现为限流 + 等待提示文案。
- 风控两层：接入层拦黑名单/频率/设备异常；`trade` 在下单事务前判限购（用户/手机号/设备）、实名、规则命中。规则与名单在 `platform`，**判定必须在执行点**。

## 异步任务与文件

- **不单独起 worker**：每服务自己的 PG `job` 表（类型/`next_run_at`/`lease_until`/`last_result`/重试）与业务表同事务写，本服务 ticker 按 ADR-0014 租约执行；`platform` 只存跨服务调度元数据（ADR-0031）。新增任务类型必须登记到 `docs/runbook.md` OP-cron 的定时任务清单，未登记不许上线。
- 导出分档：≤ `export.sync_max_rows`（默认 5 万行）请求内流式 CSV；超限建任务、产物落对象存储 24 小时过期、完成后站内消息 + 15 分钟签名链接；受 scope 约束并写审计。
- 文件不进服务：商品图/小票/照片存对象存储 + CDN，服务只存 key，不代理流量、不落本地盘；上传走预签名直传（content-type 白名单、大小上限、key 前缀、过期时间），回写前校验对象，失败删对象并拒绝。
- 敏感影像（实名、退货与签收照片、小票）独立 bucket + 独立密钥，生命周期 90 天，只经 ≤5 分钟签名 URL 访问并写审计，不与商品图共桶；孤儿对象由每日任务清理并留日志，不静默删。
- 对象存储登记进依赖表并配 `dep.<name>.enabled`；不可用时商品图降级占位图，上传类操作直接失败。

## 容量与数据量假设

- 规模假设引 `REQ-NFR-01`：首年 **5 城 / 100 门店 / 8000 SKU / 日订单 3 万 / 峰值 60 单每分钟**（查询 QPS 1200），三年内 30 城 / 500 店 / 日 20 万；容量预算按「首年 × 3 倍余量」，超过三年口径必须单独评审。见 `docs/adr/0065-capacity-and-data-scale.md`。
- **订单等单据表首发不分区**：索引 `(store_id, created_at)` / `(user_id, created_at)`；**有界性靠归档**（终态 90 天后按月搬 archive DB，ADR-0025）。行数 > 1000 万或单表 > 100GB 必须先开 ADR 评审分区，不得默默继续。
- 压测数据按**一年量级的 1/4** 预置（`seed/seed-load.sh`，仅 dev/staging）；**空库压测的 P99 不作为门禁证据**。
- 慢查询治理：开 `pg_stat_statements`，每月 review 总耗时 top10；单条 P99 > 200ms 进 ISSUE；单据表列表查询出现 `Seq Scan` 即 review 阻断；慢查询告警阈值 1s、持续 5 分钟。
- 扩容顺序固定：**先代码与索引 → 再缓存 → 最后加机器**；触发条件（CPU 峰值 > 60% 一周、PG 连接 > 70%、慢查询总耗时周环比 > 50%、日订单环比 > 30% 连续两周）写进 `docs/runbook.md` 决策表。

## 测试与门禁

- 三层测试：`biz` 纯单元（状态机全 `(from,to)`、`Price`、分摊、守卫，表驱动）；`data` 集成**连真 PG**（compose 起 `postgres:17`，`make test-it`，每包独立测试库、先跑 goose 迁移）；端到端只留 staging 冒烟（核心链路约 10 条），不进 PR 门禁。见 `docs/adr/0035-testing-and-ci-gates.md`。
- 集成测试每用例在事务内执行并回滚；需要真并发时序的用例（超卖、状态竞争、券预占）单独起库串行跑，不靠事务隔离糊。
- 性能门禁用 k6 打 staging 单机：试算 / 下单 / 支付回调三条链路，口径为「峰值 QPS ×1.2 下 P99 达标」（300ms / 500ms / 1s）；结果记入 `docs/runbook.md` OP-scale，作为单机扛峰值的证据。
- **工具链版本唯一事实源**：Go 在 `go.mod` 的 `toolchain` 行；wire 与 Go proto 插件（`protoc-gen-go`/`protoc-gen-go-grpc`/`protoc-gen-go-http`）在 `go.mod` 的 `tool` 指令，版本与对应 require 行同源（ADR-0099）；其余 Go 生成器与 golangci-lint 在 `mise.toml`；Node/pnpm **不纳入 mise**，和 Go 一样本机安装，Node 版本见 `clients/packages/types/package.json` 的 `engines`，pnpm 依赖锁在 `clients/packages/types/pnpm-lock.yaml`，TS 生成器 `protoc-gen-es` 的版本也由该 `package.json` 锁定。本地 `make setup` 装 mise 与全部工具（已装则跳过）、下载 go.mod 依赖、执行 `pnpm install` 并校验 `protoc-gen-es` 版本，`make setup-check` 只校验（含 `go tool -n` 探测）；Go/Node/pnpm 不由 mise 管理，`make setup` 会校验实际选中的 Go toolchain 与 go.mod 一致。CI 用 `jdx/mise-action` 读同一份 `mise.toml` 并缓存 mise 数据目录，`go tool` 的构建缓存走 setup-go 的 GOCACHE，Node/pnpm 由 CI 基础镜像或独立步骤提供，禁止在 YAML 或文档里另写版本号。
- CI 八项门禁（按改动路径过滤）：`go build ./...` + `go vet`；`golangci-lint`；`go test ./... -race`；`make gen && git diff --exit-code`；`buf breaking --against '.git#branch=main'`；镜像构建 + `docker compose config`；前端 `typecheck` + `lint`；**`make docs-check`**（`bash script/docs-check.sh`：ADR 编号/索引/引用/stub/退役术语，见 `docs/agents/domain.md`）。

## 观测栈

- 观测**自建一套**：Prometheus + Grafana + Loki + Alertmanager，独立 compose project 跑在其中一台机（资源限额、独立网络），不塞进业务 compose。见 `docs/adr/0036-observability-stack.md`。
- 服务暴露 `/metrics`，日志 JSON 打 stdout，由 Promtail 采集；只采三条黄金信号需要的指标，不做全量采集。
- 链路追踪：staging 全开、生产 **1% 采样**；生产不把 tracing 当第二套数据库用。
- 告警路由：P0 短信、P1 IM webhook（飞书/钉钉）、P2 日报；每条告警必须带可执行动作。

## 故障处置与人工干预

- 事故分级：P0（资损/超卖/支付退款全挂/数据错乱）立即处置、15 分钟内止血；P1（单城或单链路降级）当日；P2 次工作日。P0 先执行止血剧本，**不追求当场定位根因**。见 `docs/adr/0058-incident-response-and-manual-intervention.md`。
- **生产禁止直接跑 SQL 改业务数据**；人工干预只走受控「运维动作目录」（重放 outbox、重跑任务、重试退款、解冻超时订单、补发通知、失效会话、触发配置版本立即拉取、切换依赖开关），每个动作 = 后台接口 + 幂等键 + 二次确认 + 审计 + 参数校验；目录外一律走代码发布。
- 运维动作目录是代码内注册表，新增需 review 并在 `docs/runbook.md` 登记；未注册的动作接口不存在。
- 事故记录放 `docs/incidents/YYYY-MM-DD-slug.md`（时间线/影响面三数/止血动作/根因/后续转 ISSUE），**不建事故管理系统**。
- 降级开关矩阵放 `docs/runbook.md`，与 `dep.<name>.enabled`、灰度开关一一对应；每个开关上线前必须能回答「关掉后用户看到什么」，CI 校验引用的键存在。
- 季度三练：PG 恢复（ADR-0016）、降级（关支付/关短信/断 ERP 各一次）、对账异常（造一笔差异走完挂账→审批→调账）；记录进 runbook 演练表，发现项转 ISSUE。

## 组织与经营看板

- 组织只建**城市 → 区域（可选）→ 门店**三层：区域只是看板与审批的维度，**不持有业务数据、不参与权威判定**；门店挂 `city_id` + 可空 `region_id`，数据范围增加 region 维度。见 `docs/adr/0057-org-and-business-dashboards.md`。
- 指标口径集中在 `platform.metric_def`（键/名称/版本/口径说明/来源服务/维度/精度），代码与看板**只引键**；口径变更新增版本、不原地改，历史看板按当时版本。
- 看板 **T+1**：各服务日结导出 → `platform.metric_daily`（城市/区域/门店/日/指标键），按「维度 × 日 × 键」唯一幂等；看板只读汇总表，**不实时跨库 JOIN**。
- 当天实时只允许三个数（下单数、支付成功数、超时取消数），走各服务只读接口 + 60s 缓存，不回源汇总表。
- 城市经理巡店任务化（计划 → 检查项模板 → 现场拍照勾选 → 结果留档 → 整改单），**不做 GPS 强校验**，门店扫码确认到店即可；整改超期进待办，不自动处罚。
- 报表 = 固定报表 + 参数白名单（时间/城市/门店/品类），**不做拖拽建模、不做自定义 SQL**；导出受 scope 约束并写审计，超 5 万行走异步任务（ADR-0031）。

## 灰度与开城

- 灰度三层互不替代：代码发布蓝绿切流（nginx upstream）、开城用 `city.enabled`、功能与门店放量用 `feature.<x>.cities` / `feature.<x>.stores`；全部走 `platform` 配置中心与 60s 快照，变更写审计。见 `docs/adr/0045-grayscale-and-open-city.md`。
- 禁止把「某城市/某门店能不能下单」写进代码分支；新增档位必须先在配置 schema 里声明，档位语义、发布与回滚见 [`configuration.md`](./configuration.md)。
- 放量档位固定：内部店 → 单城 3 店 → 全城 → 下一城；每档观察 ≥ 24h，门禁看下单成功率、支付成功率、超卖笔数（必须 0）、对账差异率（≤0.01%），不达标回上一档。
- 回滚两级且互相独立：配置回滚 ≤1 分钟（版本指针回退，等 60s 快照生效；紧急时让实例立即拉一次版本，仍走版本、校验与审计）、代码回滚 ≤5 分钟（切回上一镜像 tag）；两条路径各自可执行、各自写审计。

## 扩展留缝

- 留缝只允许三类：表结构**可空扩展位**（如 `order.ext_json`，不参与计价/对账/判定）、服务边**端口接口**（如运力 `carrier`）、配置键**命名空间**（`feature.<x>.*`）。**不留**带业务语义的预留字段、注释掉的代码、未注册的 RPC、假的占位页面。见 `docs/adr/0060-extension-seams-beyond-launch-scope.md`。
- 评价：不建表、订单不留评价字段；将来独立 `review` 表以 `order_id` 唯一关联；首发只登记埋点事件名，不实现入口。
- 发票：不建表，首发走财务线下；将来 `invoice` 与订单/退款关联，但开票状态独立于订单状态机。
- 购物卡：**复用 `member` 通用批次账本**（`ledger`/`balance`/`batch`），将来只新增 `account_type`，不新建第二套账本；发行/注销走 ADR-0044 审批。
- 第三方运力：`fulfillment` 留 `carrier` 端口（`Assign/Query/Cancel`）与 `third_party` 实现位，首发只有 `self`；`dispatch.carrier.enabled` 默认关，不写模拟客户端。
- 任何预留必须在 ADR 或 `docs/spec/01-architecture.md` 的 `ARCH-evo-01` 有一行用途与启用条件，否则按死代码清理。

## 交付切片与顺序

- 交付顺序的**唯一权威**是 [`docs/spec/07-plan.md`](../../spec/07-plan.md)：S0 骨架（十项验收 + hello RPC 判据）+ 五个切片（S1 最小交易闭环 / S2 资金与异常 / S3 增长与会员 / S4 多城与外卖 / S5 长尾）。改范围改文档，不改 ADR。见 `docs/adr/0093-delivery-slicing-and-sequence.md`。
- **第一刀切垂直薄片**：一条链路能跑通胜过任一服务"完整"；S1 不含退款、会员、活动、券、售后。
- **数据与规则先于交易**：`platform` → `catalog`/`fulfillment` → `trade` → `member` → `接入层` 逐域；端上小程序先于门店 Android 一个迭代，骑手 H5 随配送。
- **后台不搭空壳**：页面与 RPC、权限点同批交付（ADR-0074 验收清单）。
- **DoD 四项**（缺一不进下一片）：staging 开城剧本对应段落跑通、k6 门禁 P99 达标、对账差异 0、回滚演练一次。
- 单片 ≤ 4 周；超期先重切切片，不加人加班。

## 首发范围

- 以「开城闭环」为唯一口径：三端下单支付退款、库存与时段、拣货称重核销、配送、会员积分与券、后台订单售后与对账、权限配置审计。
- 清单外功能（购物卡绑卡与卡支付、线上开票、评价 UGC、第三方运力、跨店调拨、波次等）不以任何形式在首发代码里留半成品分支。

## 看板指标与报告

- 首发看板**固定 13 个指标、集团/城市/门店三层**（清单进 `docs/admin-pages.md` 与 `metric_def`），**不做自定义看板、不做拖拽布局、不做指标市场**；其余需求走固定报表。见 `docs/adr/0077-dashboard-metrics-and-reports.md`。
- 可见性 = 权限点 `dashboard.view` + `role_assignment` 数据范围；跨范围访问一次性授权 + 审计，接入层按 scope 过滤下发，不在前端隐藏。
- 异常只做**阈值告警**（`alert.metric.<key>.threshold`，命中走 P2 日报 + 看板标黄/标红并给一句原因），**不做异常检测模型**；同一阈值连续触发 3 天进 ISSUE。
- 自动报告只有**周报**（周一 09:00，上周 × 城市 + 环比）与**月报**（月结后引月结包）；不做订阅式自定义报告，生成失败重试 3 次后告警、不阻塞业务。
- 口径变更 = `metric_def` **新增版本**、看板标注生效日、历史**不重算**（唯一例外是月结调整通道）；指标名走文案键，端上不写死。
