# 01 架构

> **权威**：本文是当前架构的**结构性事实**——服务划分、数据归属、关键链路、降级原则、演进边界

> **边界**：只写跨服务成立的结构性结论，不写单个功能的字段、页面与交互（那些属于 epic/feature 级）。

## 0. 阅读与编号约定

- **规范用语**：`MUST`（必须）/ `MUST NOT`（禁止）/ `SHOULD`（应当，偏离需在 ADR 记理由）/ `MAY`（可选）。不带这些词的段落是说明，不构成约束。
- **条款编号**：`ARCH-<区>-<序号>`，区 = `ctx` 上下文 / `topo` 拓扑 / `repo` 仓库 / `auth` 权威 / `flow` 流程 / `deg` 降级 / `sec` 安全 / `evo` 演进。编号**只增不复用**，代码与测试引用编号而非行号。
- **每节结构**：先写规范条款，再写说明与 `ADR-NNNN` 依据。
- **骨架驱动**：骨架验收项在 [`07-plan.md`](./07-plan.md) 的 `PLAN-s0-01`，AI 生成骨架时以它为准，缺一项即视为骨架未完成。

## 1. 上下文与硬约束

- **ARCH-ctx-01** `MUST`：任何新增可独立部署单元，先回答「换来什么、一个人怎么运维它」，答不出不新增。维护方式是单人 + AI 长期维护。
- **业务形态**：单商户自营（无 `merchant_id`、不分账、单一收款主体）。三端 = 微信/支付宝小程序、门店 Android 作业端、骑手 H5，加运营后台（桌面 Web）。
- **ARCH-repo-01** `MUST`：monorepo、单 `go.mod`；服务边界由 `depguard` 规则焊死，跨服务只能经 `api/` 与 `pkg/`。
- **ARCH-topo-01** `MUST`：同城 2 AZ、2 台云主机跑 Docker Compose；应用层双活、PostgreSQL 单主；PG/Redis/MQ 云托管，不自建。
- **ARCH-auth-01** `MUST`：库存与时段只靠 PG 条件更新在本地事务里保证零超卖；券预占是唯一需要分布式预占/补偿的跨服务写；其余跨服务只经接口与事件（outbox，至少一次 + 聚合版本）。
- **ARCH-deg-01** `MUST`：价格、库存、下单任一不可用时**禁止下单**；`MUST NOT` 降级成「能下单但价格/库存不准」（ADR-0028）。
- **ARCH-ctx-02** `MUST`：容量基线与压测口径以 [`02-nfr.md`](./02-nfr.md)（`NFR-cap-*`）为准；基线变更必须同步压测数据量级与 `docs/runbook.md` OP-scale。
- **合规与保留期**：保留期与数据分级见 [`09-security.md`](./09-security.md) 的 `SEC-data-01`–`SEC-data-03` 与 [`02-nfr.md`](./02-nfr.md) 的 `NFR-ret-01`；预付卡发行、发票 P1 的归属见 `docs/agents/rules/engineering-and-ops.md`「首发范围」。

## 2. 系统形态与运行拓扑

```
┌ 端 ───────────────────────────────────────────────────────────────┐
│ 小程序(Taro: 微信/支付宝)  门店 Android(Kotlin)  后台 Web  骑手 H5 │
└───────────────────────────┬───────────────────────────────────────┘
                            │ HTTPS / REST-JSON
┌ 入口 ──────────────────────▼──────────────────────────────────────┐
│ nginx：TLS、证书、路由、IP 粗限流、upstream 权重（版本灰度）        │
└───────────────────────────┬───────────────────────────────────────┘
┌接入层 ──────────────────────▼──────────────────────────────────────┐
│ storefront / staff（各自二进制，scope 由二进制固定）    │
│ 令牌校验 · view model 裁剪拼装 · 聚合 · 幂等入口 · 埋点 · 范围注入   │
└───────────────────────────┬───────────────────────────────────────┘
                            │ gRPC（proto-first）
┌ 领域服务 ──────────────────▼──────────────────────────────────────┐
│ trade       算价快照·库存·时段·三维状态机·支付·退款·售后           │
│ catalog     商品·类目·门店范围·价格版本                             │
│ fulfillment 门店主数据·拣货·核销·配送·骑手·离线补传裁决            │
│ member      账号·实名·地址·等级积分·卡券·购物卡·活动                │
│ platform    RBAC·数据范围·配置中心·灰度·审计·消息·工单·埋点·风控   │
└───────┬─────────────────────────────┬─────────────────────────────┘
        │                             │
┌ 数据 ─▼──────────┐   ┌ 事件 ────────▼──────────┐   ┌ 外部 ─────────┐
│ PG（每服务一库）  │   │ RocketMQ（outbox 投递）  │   │ 支付·实名·短信 │
│ Redis（可丢缓存） │   │ 消费者按 event_id 幂等    │   │ 地图·ERP/POS  │
└──────────────────┘   └─────────────────────────┘   │ 停车·发票·OSS │
                                                     └───────────────┘
```

职责边界（每条都能在 ADR 里找到理由）：

| 组件 | 做什么 | 明确不做 |
| --- | --- | --- |
| nginx | TLS、路由、证书、IP 粗限流、版本灰度权重 | 不写业务代码、不做鉴权 |
|接入层 | 令牌校验、端 view model、聚合、幂等入口、埋点、数据范围注入 | **不做「是否允许」判断**（ADR-0019） |
| 领域服务 | 业务规则、数据范围强制过滤、审计前后值、状态转移 | 不读别的服务的库 |
| platform | RBAC、配置、灰度、审计、消息、工单、幂等组件 | 不承载交易规则 |
| PG | 唯一权威 | — |
| Redis | 缓存、令牌、限流计数、`preview_token` | 不存任何丢了会造成资损的数据 |

## 3. 仓库结构与服务职责

目录形态（`app/`、`api/`、`clients/`（含 `clients/packages/`）、`pkg/`、`tools/`、`deploy/` 各自放什么）与代码分层以 `docs/agents/rules/arch.md` 为准，本文只定职责与依赖方向；服务边界与数据边界见 `docs/agents/rules/delivery-and-repo.md`。


**ARCH-repo-02** `MUST`：后端只有一个 `go.mod`；`depguard` 三条规则焊死服务边界（ADR-0021）。**ARCH-repo-03** `MUST`：构建入口是根 `Makefile` + `script/make-rules/*.mk`（含单元共享的根 `Makefile.svc`），`internal` 保持 `service → biz → data` 三段，不新增 `domain`/`model`（ADR-0021/0023）。

两套构建：TS 侧 pnpm workspace，Android 侧 Gradle；CI 按改动路径过滤。

## 4. 数据权威与边界

**ARCH-auth-02** `MUST`：本表是**唯一**的归属清单，写任何数据前先在此确认「谁有权写」；表里没有的数据不得新增写入方。字段级定义在迁移里（权威在 `app/service/<svc>/migrations/`，约定见 [`data.md`](../agents/rules/data.md)）。

| 数据 | 权威方 | 写入方 | 手段 |
| --- | --- | --- | --- |
| 库存（可售/锁定/安全） | `trade` | `trade` | PG 条件更新，锁定/释放成对 |
| 时段余量 | `trade` | `trade` | 同一事务占位，`booked ≤ capacity` |
| 订单三维状态 | `trade` | 仅 `trade.Transition` | 代码转移表 + 守卫 + 日志 |
| 券状态 | `member` | `member`（trade 只调 Lock/Confirm/Release） | 带 TTL 的预占，超时回收 |
| 积分/购物卡余额 | `member` | `member` | append-only 账本 + 物化余额 + 批次剩余 |
| 价格版本 | `catalog` | `catalog` | 改价必新版本，下单快照不受影响 |
| 拣货/配送/核销 | `fulfillment` | `fulfillment` | 幂等动作 + 事件驱动 trade 状态 |
| 配置与灰度 | `platform` | `platform` | schema 校验 + 版本 + 生效时间 + 回滚；两类配置与下发见 [`10-config.md`](./10-config.md) |
| 领域事件 | outbox | 各服务 | 至少一次 + `aggregate_version` |
| 价格（缓存） | `catalog` | — | key 带 `price_version`，改价换 key，TTL 10 分钟（ADR-0029） |
| 库存展示（缓存） | `trade` | — | Redis TTL 5s；下单只认 PG 条件更新（ADR-0029） |
| 券可用性 | `member` | — | **不缓存**，实时查；只缓存模板静态属性（ADR-0029） |
| 活动定义与预算 | `member` | `member` | 预占 + TTL + 预算耗尽自动停用并告警（ADR-0050） |
| 活动定量库存 | `member` | `member` | 活动 × SKU 独立行，条件更新预占（ADR-0050） |
| 限购计数 | `trade` | `trade` | 用户/手机号/设备维度，下单事务内条件更新（ADR-0050） |
| 售后单状态 | `trade` | `trade` | `after_sale` 类型枚举 + 按类型转移表（ADR-0051） |
| 退货质检结论 | `fulfillment` | `fulfillment` | 收货 + 质检后才回补库存；不合格进损耗（ADR-0051） |
| 商品上下架 | `catalog` | `catalog` | 全局状态；不影响历史订单快照（ADR-0052） |
| 门店可售关系 | `catalog` | `catalog` | `store_sku` 带价格与可售开关，下单以它为准（ADR-0052） |
| 称重调整 | `trade` | `trade` | `weight_adjustment` 差额单；原单快照不改（ADR-0052） |
| 派单决策 | `fulfillment` | `fulfillment` | 打分选人 + 确认 + 三级递进兜底（ADR-0053） |
| 骑手日结单 | `fulfillment` | `fulfillment` | 明细到单；财务导出线下打款（ADR-0053） |
| 等级判定 | `member` | `member` | 成长值 + 年度可降级；快照进订单（ADR-0054） |
| 积分过期 | `member` | `member` | 按批次 `expire_at`；账本支出，不冲正订单（ADR-0054） |
| 对外接口鉴权 | `platform` | `platform` | AppKey + HMAC + IP 白名单；范围绑定（ADR-0055） |
| ERP 库存上报 | `catalog` | `catalog` | 增量 Δ + 每日全量对账；冲突以我方为准（ADR-0055） |
| ERP 出库回写 | `fulfillment`（组报文） | `trade` 出库事件经 outbox | 只回写事实不回写库存数值；幂等 + 重试 + 死信重放；失败不阻断履约（ADR-0055/0090） |
| 门店日报 | `fulfillment` | `fulfillment` | 按业务日汇总不重算金额（ADR-0056） |
| 门店差异台账 | `fulfillment` | `fulfillment` | `store_daily_diff`；审批后财务调账（ADR-0056） |
| 组织层级（区域） | `platform` | `platform` | 区域只做看板/审批维度，不持有业务数据（ADR-0057） |
| 指标口径与看板汇总 | `platform` | `platform` | `metric_def` 版本化；`metric_daily` T+1 汇总（ADR-0057） |
| 运维动作与事故记录 | `platform` | `platform` | 人工干预只走受控动作目录 + 审计（ADR-0058） |
| 打印任务 | `fulfillment` | `platform`（模板）/ `fulfillment`（记录） | 端上渲染、只存摘要；重打按 job 幂等（ADR-0061） |
| 账号注销与匿名化 | `member` | 发起者 `member`，各服务各自匿名化 | 30 天冷静期；订单/账本/对账保留，PII 掩码（ADR-0061、ADR-0025） |
| 库存数量与批次 | `trade` | `trade` | `available`/`locked`/`stock_batch`；`stock_ledger` 追加（ADR-0062） |
| 盘点/报损/入库单 | `fulfillment` | `fulfillment` | 作业单据；落账只经 `trade.AdjustStock`（ADR-0062） |
| 收款主体与商户号 | `trade` | `trade` | 单主体 + 备用；路由只按渠道×金额档，不按城市拆（ADR-0063） |
| 时段实例与容量 | `trade` | `trade` | 模板在 `fulfillment`；容量按 门店×日期×时段×类型；下单预占（ADR-0066）；可承诺量 = min(人力容量 × `slot.capacity_factor`, 运力容量)、任一 0 关闭（ADR-0066） |
| 客户端错误与版本分布 | `platform` | `platform` | 签名聚合与门禁判据；回滚走前端通道，不依赖后端（ADR-0067） |
| 渠道适配与状态映射 | `trade` | `trade` | 七方法窄端口；未知状态「待确认」；查单补偿参数化（ADR-0068） |
| 审计记录 | 各服务写自己的 `audit_log` | 各服务 | 同事务写入；`platform.audit_index` 只做汇总索引（ADR-0069） |
| 枚举与字典 | 状态类各服务自持；运营码表归归属服务/`platform` | `platform`（字典下发） | 状态用 DB ENUM、码表用表；只加不删不改名；`/dict/<name>` 带版本（ADR-0070） |
| 收入与月结 | `trade` 写收入/退款分录 | `platform` 出月结包并冻结 | 完成时确认收入、运费单列；退款双口径；错账次月红冲（ADR-0071） |
| 运费规则与运费额 | `catalog`（规则表）/ `trade`（快照额） | `catalog` 维护规则，`trade` 计价落快照 | 门店级距离档 + 起送价 + 免运费门槛 + 超重档；运费不分摊、只有免运费券可抵（ADR-0072）；门槛基数=商品+打包费、阶梯 5/8/12、会员月免运次数（ADR-0072） |
| 对象归属与越权判定 | 各服务（scope 来自 `platform`） | 各服务 | 两道校验：scope 覆盖 + 归属；失败 404 不 403 并计数告警（ADR-0064） |
| 生效支付单/重复支付 | `trade` | `trade` | 一单多支付单，订单只认 `active_payment_id`（ADR-0059） |
| 短拣与部分履约 | `trade` | `trade`+`fulfillment` | 行级缺货，只退缺货行（ADR-0059） |
| 称重差价 | `trade` | `trade` | 多收平台贴补（有上限、计门店成本）、少收退差；补收单已废（ADR-0059） |
| 门店主数据（含城市/设备） | `fulfillment` | `fulfillment` | 单一权威；其余服务只存 `store_id` + 缓存展示字段（ADR-0048） |
| 营业四态 | `fulfillment` | `fulfillment` | 写后广播事件；消费方缓存 30s，下单再由 `trade` 校验（ADR-0048） |
| 配送围栏判定 | `fulfillment` | — | 几何不外出，只提供 `CheckDeliveryRange` 判定（ADR-0048） |
| 首页编排（楼层/弹窗/公告） | `platform` | `platform` | 配置 schema + 灰度；商品由 `catalog` 按店过滤（ADR-0049） |
| 角色与权限 | `platform`（`perm_def` / `role_assignment`） | `platform` | 八类作业角色固定枚举（运营/客服/财务/城市经理/管理员/店员/店长/骑手），区域是范围属性（ADR-0073）；权限点只增不改；行级范围在 Repo 签名 |
| 拣货任务与核销 | `fulfillment`（任务/作业）/ `trade`（状态与库存） | `fulfillment` | 一单一任务不做波次；货位序拣货；缺货行级短拣；自提扫码核销、配送不编码（ADR-0075） |
| 停车缴费 | `fulfillment`（车场/在场会话）/ `trade`（缴费单） | `fulfillment` | 不新增服务；金额恒等式服务端校验；复用 payment（ADR-0083） |
| 实名认证 | `member` | `member` | 四态状态机；第三方不可用时拒绝交易；证件密文 + 哈希（ADR-0084） |
| 支付密码 | `member` | `member` | 首发只做设置/修改/找回；校验随购物卡 P1（ADR-0085） |
| 购物车 | `trade` | `trade` | 服务端为准 + 匿名态；不存价格；限购两处校验（ADR-0086） |
| 批量改价 | `catalog`（`store_sku_price`） | `catalog` | ≤200 SKU、审批 + 定时生效 + 可回滚；退款等仍禁批量（ADR-0087） |
| 券发放与叠加 | `member` | `member` | 四渠道共用发行入口；一单 1 商品券 + 1 运费券；过期写支出不延期；整单退未过期返原券、已过期返等值券；部分退返等值券（ADR-0076） |
| 看板指标与报告 | `platform`（`metric_def`/`metric_daily`/报告） | `platform` | 固定 13 指标三层；权限点 + 数据范围；阈值告警不建模型；周报月报两张；口径只增版本（ADR-0077） |
| 送货单与服务费 | `trade` | `trade` | 独立单据只收服务费；不锁库存不占时段；配送复用履约任务（ADR-0078） |
| 缺货替换 | `trade` + `fulfillment` | `trade` | 推送确认、只换同价或更低价、超时退款（ADR-0075） |
| 部分退款返券 | `member`（券与券池） | `member` | 返等值券、固定券池、按 `refund_id` 幂等（ADR-0076） |
| 购物卡发行与存管 | `member` | `member` | 首发只做发行/状态/限额/存管对账；线上支付 P1（ADR-0082） |

## 5. 关键流程

**ARCH-flow-01** `MUST`：订单状态只能经 `trade.Transition` 改，且同事务写 `order_status_log` 与 outbox；任何代码 `MUST NOT` 直接 `UPDATE ... SET status`。以下只写顺序、事务边界与失败路径，报价公式与转移表在 ADR 与代码里。

### 5.1 试算 → 下单 → 支付

1. `storefront` 校验令牌，调 `trade.Preview`。
2. `trade` 取价格版本、活动、等级、券可用性、运费规则（catalog/member 只读调用，同步链 ≤2 跳），跑 `Price(inputSnapshot)`。
3. 返回 `PriceResult` + `preview_token`（Redis，10 分钟，一次性）。
4. 用户点「提交订单」：`trade.Submit` 校验 token 未过期、价格版本未变、券/库存/时段可用（**不重算金额**）。
5. 单事务内：锁库存（`UPDATE ... WHERE available >= n`）→ 占时段 → 调 `member.Lock` 预占券 → 写订单/行/优惠分摊明细/状态日志 + outbox。
6. 调支付渠道下单 → 返回支付参数；回调经 `接入层` 验签后进 `trade`，按渠道 `transaction_id` 唯一索引幂等，`Transition` 10 → 20，并写支付成功 outbox 事件。
7. 支付成功事件 → `member` Confirm 预占券（幂等键：订单号 + 券实例）、`fulfillment` 生成拣货任务；积分/成长值在订单进 `50 已完成` 后异步入账（各自幂等键：订单号 + 权益类型）。

失败路径：token 过期或版本变化 → 拒绝并要求重新确认；锁库存失败 → 下单失败（**不许超卖**）；券预占失败 → 回滚本地事务（券是唯一需要分布式预占/补偿的跨服务写，超时由 TTL 回收兜底）。

### 5.2 履约作业

- 接单：`fulfillment` 按承诺送达时间排序待接单，接单即锁拣货人；拒单必填原因 → `trade` 触发退款或改约。
- 拣货：扫码校验（错拣 100% 拦截）、称重录入（须在线）、缺货逐行标记（替换需用户确认，15 分钟超时退款）。
- 核销：自提一次性核销 → `trade` 的 fulfillment 50；券/兑换卡/会员码核销在 `member`，核销前校验门店。
- 配送：拣货完成生成配送单（一单可载多订单，一订单可拆多子单）；送达拍照即 55；异常与拒收走工单。

### 5.3 退款与售后

沿用三维状态机（ADR-0005）：只经 `trade.Transition`，同事务写 `order_status_log` + outbox。退款金额只读下单快照（ADR-0012），按「行实付 − 已退」计算；部分退返等值券（向下取整到 1 元）；运费仅整单退才退；打包费随商品额同比分摊。渠道退款失败自动重试 3 次 → 转人工工单；冲红与退款并行、互不阻塞。

### 5.4 离线补传

门店端队列逐条提交（ADR-0009）：服务端先按 `(device_id, 单号, 动作, local_seq)` 幂等 → 事务内跑状态守卫 → 不允许则写 `offline_conflict` 不覆盖，返回冲突码，进「离线异常」可转工单。营业状态变更队列置顶；本地队列超 24h 丢弃并上报。

### 5.5 对账

T+1，每日 10:00 前完成前一日：支付单 vs 渠道流水、退款单 vs 渠道退款、券/积分/停车账本三方断言（账本求和 = 余额列 = Σ 批次剩余）、结算单（打包费独立行）。差异不自动修，只挂账 + 调整单 + SLA 升级。

## 6. 故障域与降级

**ARCH-deg-02** `MUST`：依赖不可用时必须明确降级或明确拒绝，`MUST NOT` 静默改变业务语义；每个外部依赖一个 `dep.<name>.enabled` 开关且变更留审计。

四类**不可降级**（降到「能下单但价格/库存不准」一律禁止，ADR-0028）：

| 不可降级项 | 不可用时的行为 |
| --- | --- |
| 价格 / 库存服务 | 禁止下单，提示稍后重试 |
| 下单链路（PG 或事务依赖） | 禁止下单，不排队不缓冲 |
| 券服务 | 新单按原价并明确提示「优惠暂不可用」；已锁价单按快照，券命中作废则作废旧凭证要求重新确认 |
| 支付渠道 | 一单只有一笔有效支付单；切备用渠道只影响新单，旧单按原渠道查单/退款 |

逐项动作（商品只读、ERP/POS 只减不增、短信降级站内信、地图兜底、单机摘除、PG failover、Redis 丢缓存）在 [`docs/runbook.md`](../runbook.md) 的 OP-deg。

## 7. 安全与权限模型

安全策略与审计要求的权威在 [`09-security.md`](./09-security.md)（`SEC-*` 条款）；本节只声明**信任边界**与跨服务的鉴权拓扑：

- **ARCH-sec-01** `MUST`：信任边界是「端 → nginx →接入层→ 服务 → PG」。端不做任何可信校验；令牌由接入层校验一次，服务端对数据范围**再校验一次**（不信接入层传什么就信什么）。
- **ARCH-sec-02** `MUST`：权限 = 角色 × 数据范围，接入层取上下文并以签名 scope 头下发，服务端把 scope 下推到 Repo 签名（`store_id = ANY($n)`），不用 RLS；越权对象按 404 处理（ADR-0027、ADR-0064）。
- **ARCH-sec-03** `MUST`：每个对外方法必须声明权限点，漏声明 = 默认拒绝；高敏操作二次确认；两者细节见 `09-security.md` 的 `SEC-authz-01`–`SEC-authz-07`。
- **ARCH-sec-04** `MUST`：令牌、刷新轮换、支付密码、实名、设备白名单、限流与风控的规则全部在 `09-security.md` 的 `SEC-id-01`–`SEC-id-06` / `SEC-ops-01`–`SEC-ops-07` 与 `docs/agents/rules/platform-and-identity.md`，本文不复述。

## 8. 演进与缝

**ARCH-evo-01** `MUST`：首发范围只留三类缝（ADR-0060），每条缝必须有一行用途与启用条件，没写按死代码清理：

1. **可空扩展列**：`ext_json jsonb` 形态，不带当前语义。
2. **端口接口**：外部能力（运力、发票、评价）以端口 + `dep.<name>.enabled` 声明。
3. **配置命名空间**：`feature.<x>.*`，默认关闭，开启需审计。

**已知触发条件**（到点才做，不预先建）：

| 触发条件 | 届时动作 | 依据 |
| --- | --- | --- |
| 出现自定义角色 + 按城市/租户独立策略（加盟模式） | 在 `platform` 内做集中判定服务，各服务仍只消费签发快照 | ADR-0073 |
| 运力自建或引入第三方承运 | 新增运力端口实现，`fulfillment` 派单不变 | ADR-0060 |
| 电子发票转线上 | `invoice_request` 结构已在，接票务渠道即可 | ADR-0092 |
| 评价上线 | 独立 `member`/`platform` 只读投影，不进 `trade` 事务 | ADR-0060 |

## 9. 非功能与质量基线

性能、容量、可用性、保留期、限流档位与准出门禁的**数值与口径**在 [`02-nfr.md`](./02-nfr.md)；测试分层与 CI 门禁在 [`docs/agents/rules/test.md`](../agents/rules/test.md)。本文只声明系统级不可降级项（`ARCH-ctx-01`）与故障表现（`ARCH-deg-01`），不复制数字。
