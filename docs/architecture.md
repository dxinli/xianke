# 架构总览

即时零售平台（xianke）的架构总览。本文只做**索引与串联**，不重复决策理由：

- 约束与硬规则：根目录 [`AGENTS.md`](../AGENTS.md)（全局规则与路由）+ [`docs/agents/rules/`](./agents/rules/)（按主题的约束正文，ADR 链接在条目末尾）
- 决策与取舍：[`docs/adr/`](./adr/)（0001–0093）
- 术语口径：[`GLOSSARY.md`](../GLOSSARY.md)
- 操作手册：[`docs/runbook.md`](./runbook.md)（降级矩阵 / 配置键总表 / 定时任务 / 上线检查 / 扩容 / 演练）
- 需求来源：`docs/需求文档.md` v2.3.28

## 0. 一页纸

- **形态**：monorepo；三端（小程序 Taro / 门店 Android / 后台 Web + 骑手 H5）→ nginx → 两个 Go BFF → 5 个 Go 领域服务 → PG（唯一权威）/ Redis（可丢）/ RocketMQ（事件）。
- **拓扑**：同城 2 AZ 两台云主机跑全部容器（Docker Compose），应用层双活、数据库单主；PG/Redis/MQ 云托管。
- **一致性**：库存与时段靠 PG 条件更新在本地事务里证零超卖；唯一跨服务写是券预占；其余跨服务只经接口与事件（outbox，至少一次 + 聚合版本）。
- **不可降级项**：价格、库存、下单——挂了就禁止下单，不做「降级成能下单」。

## 1. 分层与组件

```
┌ 端 ───────────────────────────────────────────────────────────────┐
│ 小程序(Taro: 微信/支付宝)  门店 Android(Kotlin)  后台 Web  骑手 H5 │
└───────────────────────────┬───────────────────────────────────────┘
                            │ HTTPS / REST-JSON
┌ 入口 ──────────────────────▼──────────────────────────────────────┐
│ nginx：TLS、证书、路由、IP 粗限流、upstream 权重（版本灰度）        │
└───────────────────────────┬───────────────────────────────────────┘
┌ BFF ───────────────────────▼──────────────────────────────────────┐
│ bff-consumer / bff-staff（同一二进制，BFF_SCOPE 决定路由与鉴权）    │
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
| BFF | 令牌校验、端 view model、聚合、幂等入口、埋点、数据范围注入 | **不做「是否允许」判断**（ADR-0019） |
| 领域服务 | 业务规则、数据范围强制过滤、审计前后值、状态转移 | 不读别的服务的库 |
| platform | RBAC、配置、灰度、审计、消息、工单、幂等组件 | 不承载交易规则 |
| PG | 唯一权威 | — |
| Redis | 缓存、令牌、限流计数、`preview_token` | 不存任何丢了会造成资损的数据 |

## 2. 仓库结构

```
app/
  trade/ catalog/ fulfillment/ member/ platform/ bff/
                  Kratos 服务目录：cmd/<svc>/、configs/、internal/{conf,server,service,biz,data}、migrations/
api/
  <svc>/v1/       proto 契约 + 生成的 Go（同目录、入库）
clients/
  miniapp/        Taro 4 + TS，微信/支付宝双编译
  admin-web/      运营后台（Web）
  rider-h5/       骑手 H5
  store-android/  Android 原生（Gradle）
packages/
  types/          领域类型（由 proto 生成）
  api-client/     REST 客户端 + 生成的 TS（src/gen）
  capabilities/   小程序能力适配层（接口 + 两套实现）
pkg/              机制库：幂等、outbox、PG 租约、pgx 助手、受限查询构造器、日志、错误码
tools/            生成器与脚手架（go generate 入口）
deploy/           nginx、compose、迁移运行与运维脚本
docs/             adr/、architecture.md、agents/
```

后端**只有一个 `go.mod`**；服务边界由 `depguard` 三条规则焊死（ADR-0021）。构建入口是根 `Makefile` + `makefile.svc`，`internal` 保持 `service → biz → data` 三段（ADR-0021/0023）。

两套构建：TS 侧 pnpm workspace，Android 侧 Gradle；CI 按改动路径过滤。

## 3. 关键链路

### 3.1 试算 → 下单 → 支付

1. `bff-consumer` 校验令牌，调 `trade.Preview`。
2. `trade` 取价格版本、活动、等级、券可用性、运费规则（catalog/member 只读调用，同步链 ≤2 跳），跑 `Price(inputSnapshot)`。
3. 返回 `PriceResult` + `preview_token`（Redis，10 分钟，一次性）。
4. 用户点「提交订单」：`trade.Submit` 校验 token 未过期、价格版本未变、券/库存/时段可用（**不重算金额**）。
5. 单事务内：锁库存（`UPDATE ... WHERE available >= n`）→ 占时段 → 调 `member.Lock` 预占券 → 写订单/行/优惠分摊明细/状态日志 + outbox。
6. 调支付渠道下单 → 返回支付参数；回调经 `bff` 验签后进 `trade`，按渠道 `transaction_id` 唯一索引幂等，`Transition` 10 → 20。
7. 支付成功事件 → `member` 发券/积分/成长值（各自幂等键：订单号 + 权益类型）、`fulfillment` 生成拣货任务。

失败路径：token 过期或版本变化 → 拒绝并要求重新确认；锁库存失败 → 下单失败（**不许超卖**）；券预占失败 → 回滚本地事务（券是唯一跨服务写，超时由 TTL 回收兜底）。

### 3.2 履约作业

- 接单：`fulfillment` 按承诺送达时间排序待接单，接单即锁拣货人；拒单必填原因 → `trade` 触发退款或改约。
- 拣货：扫码校验（错拣 100% 拦截）、称重录入（须在线）、缺货逐行标记（替换需用户确认，15 分钟超时退款）。
- 核销：自提一次性核销 → `trade` 的 fulfillment 50；券/兑换卡/会员码核销在 `member`，核销前校验门店。
- 配送：拣货完成生成配送单（一单可载多订单，一订单可拆多子单）；送达拍照即 55；异常与拒收走工单。

### 3.3 退款与售后

沿用三维状态机（ADR-0005）：只经 `trade.Transition`，同事务写 `order_status_logs` + outbox。退款金额只读下单快照（ADR-0012），按「行实付 − 已退」计算；部分退返等值券（向下取整到 1 元）；运费仅整单退才退；打包费随商品额同比分摊。渠道退款失败自动重试 3 次 → 转人工工单；冲红与退款并行、互不阻塞。

### 3.4 离线补传

门店端队列逐条提交（ADR-0009）：服务端先按 `(device_id, 单号, 动作, local_seq)` 幂等 → 事务内跑状态守卫 → 不允许则写 `offline_conflict` 不覆盖，返回冲突码，进「离线异常」可转工单。营业状态变更队列置顶；本地队列超 24h 丢弃并上报。

### 3.5 对账

T+1，每日 10:00 前完成前一日：支付单 vs 渠道流水、退款单 vs 渠道退款、券/积分/停车账本三方断言（账本求和 = 余额列 = Σ 批次剩余）、结算单（打包费独立行）。差异不自动修，只挂账 + 调整单 + SLA 升级。

## 4. 一致性与权威边界

| 数据 | 权威方 | 写入方 | 手段 |
| --- | --- | --- | --- |
| 库存（可售/锁定/安全） | `trade` | `trade` | PG 条件更新，锁定/释放成对 |
| 时段余量 | `trade` | `trade` | 同一事务占位，`booked ≤ capacity` |
| 订单三维状态 | `trade` | 仅 `trade.Transition` | 代码转移表 + 守卫 + 日志 |
| 券状态 | `member` | `member`（trade 只调 Lock/Confirm/Release） | 带 TTL 的预占，超时回收 |
| 积分/购物卡余额 | `member` | `member` | append-only 账本 + 物化余额 + 批次剩余 |
| 价格版本 | `catalog` | `catalog` | 改价必新版本，下单快照不受影响 |
| 拣货/配送/核销 | `fulfillment` | `fulfillment` | 幂等动作 + 事件驱动 trade 状态 |
| 配置与灰度 | `platform` | `platform` | schema 校验 + 版本 + 生效时间 + 回滚 |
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
| 时段实例与容量 | `trade` | `trade` | 模板在 `fulfillment`；容量按 门店×日期×时段×类型；下单预占（ADR-0066）；可承诺量 = min(人力, 运力)、任一 0 关闭（ADR-0066） |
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
| 角色与权限 | `platform`（`perm_def` / `role_assignment`） | `platform` | 八类作业角色固定枚举（运营/客服/财务/城市经理/管理员/店员/店长/骑手），区域是范围属性（ADR-0073/0089）；权限点只增不改；行级范围在 Repo 签名 |
| 拣货任务与核销 | `fulfillment`（任务/作业）/ `trade`（状态与库存） | `fulfillment` | 一单一任务不做波次；货位序拣货；缺货行级短拣；自提扫码核销、配送不编码（ADR-0075） |
| 停车缴费 | `fulfillment`（车场/在场会话）/ `trade`（缴费单） | `fulfillment` | 不新增服务；金额恒等式服务端校验；复用 payment（ADR-0083） |
| 实名认证 | `member` | `member` | 四态状态机；第三方不可用时拒绝交易；证件密文 + 哈希（ADR-0084） |
| 支付密码 | `member` | `member` | 首发只做设置/修改/找回；校验随购物卡 P1（ADR-0085） |
| 购物车 | `trade` | `trade` | 服务端为准 + 匿名态；不存价格；限购两处校验（ADR-0086） |
| 批量改价 | `catalog`（`store_sku_price`） | `catalog` | ≤200 SKU、审批 + 定时生效 + 可回滚；退款等仍禁批量（ADR-0087） |
| 券发放与叠加 | `member` | `member` | 四渠道共用发行入口；一单 1 商品券 + 1 运费券；过期写支出不延期；全额退返券、部分退不返（ADR-0076） |
| 看板指标与报告 | `platform`（`metric_def`/`metric_daily`/报告） | `platform` | 固定 13 指标三层；权限点 + 数据范围；阈值告警不建模型；周报月报两张；口径只增版本（ADR-0077） |
| 送货单与服务费 | `trade` | `trade` | 独立单据只收服务费；不锁库存不占时段；配送复用履约任务（ADR-0078） |
| 缺货替换 | `trade` + `fulfillment` | `trade` | 推送确认、只换同价或更低价、超时退款（ADR-0075/0075） |
| 部分退款返券 | `member`（券与券池） | `member` | 返等值券、固定券池、按 `refund_id` 幂等（ADR-0076） |
| 购物卡发行与存管 | `member` | `member` | 首发只做发行/状态/限额/存管对账；线上支付 P1（ADR-0082） |

## 5. 故障域与降级

| 挂掉的东西 | 表现 | 依据 |
| --- | --- | --- |
| 价格 / 库存服务 | 禁止下单，提示稍后重试 | 9.4（不降级） |
| 券服务 | 新提单按原价并明确提示「优惠暂不可用」，禁止静默改价；已锁价订单按下单快照，券命中作废则作废旧凭证并要求重新确认 | 9.4 |
| 商品服务 | 读缓存只读，可浏览不可下单 | 9.4 |
| 活动 / 推荐 / 评价 | 隐藏入口，已领券仍可用 | 9.4 |
| 支付渠道 | 一单只有一笔有效支付单；切备用渠道只影响新单，旧单按原渠道查单/退款 | 9.4 / ADR-0028 |
| ERP/POS | 该门店进降级标记：库存只减不增，恢复后差异对账挂账 | 9.4 / ADR-0028 |
| 短信 / 客服消息 | 触达降级为站内消息；验证码类失败即提示稍后重试，不排队 | 9.4 |
| 地图 / 围栏 | 门店按已知围栏兜底，无法确认即按超区拦截 | 9.4 |
| 任一外部依赖 | 拨 `dep.<name>.enabled` 与降级模式，变更留审计 | ADR-0028 |
| 单台云主机 | 健康检查摘除，另一台扛全量 | ADR-0004 |
| PG 主库 | 托管failover；RTO ≤20min / RPO ≤5min，季度演练验证 | ADR-0016 |
| Redis | 缓存穿透回源、`preview_token` 丢失要求重新试算；不得超卖/资损 | ADR-0008 |

## 6. 安全与权限

- 令牌：`access_token` 是不透明串，会话存 Redis，校验即一次 Redis 读；2 小时过期，撤销即时生效（ADR-0041）。BFF 校验，服务端对数据范围**再校验一次**。
- 刷新：`refresh_token` 30 天、单次使用并轮换，按设备家族链记 PG；重放旧 token 即撤销整个家族并告警（ADR-0041）。
- 后台敏感操作（退款审核、权限变更、配置发布、购物卡）要求重新输入密码二次确认，不靠缩短会话 TTL（ADR-0041）。
- 客户端最低版本由 `min_version.<client>` 控制，BFF 校验并返回统一升级错误码；接口只保留 v1、只增不破，后端先行（ADR-0043）。
- 审批统一进 `platform.approval`（业务表只存 `approval_id`），超时由 PG 定时任务按配置升级或默认驳回（ADR-0044）。
- 权限 = 角色 × 数据范围（城市/门店/品类交集，默认最小）；所有单据表带 `store_id`、`city_id`。BFF 取权限上下文并以签名 scope 头下发，服务端校验后把 scope **下推到 Repo 签名**（`store_id = ANY($n)`），不用 RLS（ADR-0027）。
- 角色固定八个、不可自定义；权限点是操作级 `resource.action`，每个对外方法必须声明（漏声明 CI 失败、默认拒绝）；高敏操作声明允许角色集；只有超管能授权且禁止自授权，变更 60s 内生效（ADR-0073）。
- 所有写操作留审计（前后值）；敏感字段加密存储、展示脱敏；身份证影像 90 天删除。
- 门店端设备白名单：非白名单机型拒登；换绑/解绑留审计。
- 限流两层：nginx 粗限流 + BFF 按「用户/设备 × 接口」令牌桶；维度优先级 用户 > 设备 > IP > 门店；不做真排队（ADR-0030）。
- 风控两层：BFF 拦黑名单/频率/设备异常，`trade` 在下单事务前判限购/实名/规则；规则在 `platform`，判定在执行点（ADR-0030）。

## 7. 运维手册索引

| 场景 | 动作 | 依据 |
| --- | --- | --- |
| 发布 | 迁移 → 重启：迁移机 `flock` 跑 `compose run --rm migrate-<svc>`，全部成功后再 `docker compose pull && up -d` | ADR-0004 / ADR-0024 |
| 回滚 | 切回上一 tag（**不回滚 schema**）；蓝绿切 nginx upstream 权重 | ADR-0004 / ADR-0024 |
| 定时任务 | PG 任务表（`next_run_at`/`lease_until`/`last_result`），租约抢占 | ADR-0014 |
| 事件积压/死信 | 看 outbox lag；死信表人工重放 | ADR-0013 |
| 告警 | P0 电话/短信、P1 IM、P2 日报；每条带可执行动作 | ADR-0015 |
| 恢复演练 | 每季度恢复到 staging，跑对账与关键查询，验证耗时 | ADR-0016 |
| 配置变更 | 走 M28-04，版本 + 生效时间 + 一键回滚；业务灰度按城市/门店/白名单 | ADR-0020 |
| 导出/文件 | 大导出走对象存储 24h 过期 + 签名链接；敏感影像独立桶 90 天生命周期 | ADR-0031 |
| 测试 | `make test` 单测；`make test-it` 连 compose 里的 `postgres:17`（每包独立库）；staging 冒烟 10 条 | ADR-0035 |
| 性能门禁 | k6 打 staging 单机（试算/下单/回调），峰值 ×1.2 下 P99 达标才算过 | ADR-0035 |
| 观测 | Prometheus + Grafana + Loki + Alertmanager，独立 compose project；`/metrics` 与 JSON stdout | ADR-0036 |

定时任务清单（首发）：未支付超时取消、支付主动查单、退款失败重试、自提未取自动取消（常温 24h / 冷链 4h）、缺货替换超时、活动预算熔断、积分/券过期、购物卡冻结转待注销、对账、归档搬迁、保留策略执行、工单 SLA、outbox 投递、导出任务执行、孤儿对象清理。

## 8. 决策索引

| ADR | 一句话 |
| --- | --- |
| [0001](./adr/0001-service-boundaries.md) | 五服务 + 库存时段归 trade，券预占是唯一跨服务写 |
| [0002](./adr/0002-http-boundary-and-contract.md) | 不引网关产品：nginx + Go BFF；proto-first |
| [0003](./adr/0003-events-and-timers.md) | PG outbox + 定时表，不用 MQ 延迟消息做业务超时 |
| [0004](./adr/0004-runtime-topology.md) | 2 台云主机 Compose，应用双活、库单主 |
| [0005](./adr/0005-state-machine-form.md) | 代码内转移表，唯一 Transition 入口 |
| [0006](./adr/0006-pricing-and-order-snapshot.md) | 纯函数计价，下单复用试算快照 |
| [0007](./adr/0007-discount-allocation.md) | 逐级比例 + 最大余额法，分摊只写一次 |
| [0008](./adr/0008-preview-token-and-idempotency.md) | token 进 Redis、幂等键进 PG |
| [0009](./adr/0009-offline-replay-adjudication.md) | 离线补传逐条裁决，冲突不覆盖 |
| [0010](./adr/0010-pricing-rule-order.md) | 优先级常量锁死顺序，规则不读外部状态 |
| [0011](./adr/0011-ledger-and-balance.md) | 账本 + 物化余额 + 批次剩余，三方对账 |
| [0012](./adr/0012-order-snapshot-scope.md) | 快照存计价全量 + 展示最小集 |
| [0013](./adr/0013-at-least-once-events.md) | 至少一次 + 聚合版本，跳跃回查 |
| [0014](./adr/0014-timers-with-pg-lease.md) | PG 租约定时任务，不引调度服务 |
| [0015](./adr/0015-observability-and-alerting.md) | 三条黄金信号 + 只读合成探针 |
| [0016](./adr/0016-backup-and-restore.md) | 托管 PITR + 季度演练，outbox 覆盖备份窗口 |
| [0017](./adr/0017-miniapp-capability-adapter.md) | 能力接口 + 两套实现 + lint 焊死 |
| [0018](./adr/0018-store-offline-local-model.md) | 门店本地只存作业最小投影 |
| [0019](./adr/0019-bff-scope.md) | BFF 不做「是否允许」判断 |
| [0020](./adr/0020-config-schema.md) | 配置五类键 + schema 校验，禁止表达式 |
| [0021](./adr/0021-monorepo-layout.md) | 单 module 大仓，`app/`+`api/`+`clients/`，depguard 焊边界 |
| [0022](./adr/0022-data-access-sqlc-and-raw-sql.md) | sqlc 生成读/CRUD，六条写路径手写 pgx |
| [0023](./adr/0023-codegen-policy.md) | 只生成七类，生成物入库 + 漂移检测 |
| [0024](./adr/0024-migration-execution.md) | 迁移是独立发布步骤，只从迁移机跑，前滚不跑 down |
| [0025](./adr/0025-archival-and-retention.md) | 归档进独立 archive 库，保留期一张表驱动 |
| [0026](./adr/0026-reconciliation-across-services.md) | 对账由 platform 统揽，各服务只出日结导出 |
| [0027](./adr/0027-data-scope-propagation.md) | 数据范围随签名 scope 头下推，落在 Repo 签名 |
| [0028](./adr/0028-external-dependency-adapters.md) | 依赖端口放服务内，超时/熔断统一，降级靠配置开关 |
| [0029](./adr/0029-cache-layering-and-invalidation.md) | 单层 Redis，价格按版本换键，库存只缓存展示 |
| [0030](./adr/0030-rate-limiting-and-risk-control.md) | 限流只在入口两层，不建秒杀通道，不做真排队 |
| [0031](./adr/0031-async-jobs-exports-and-files.md) | 任务跟业务同库，导出分档，文件走对象存储与预签名 |
| [0032](./adr/0032-client-realtime-polling.md) | 门店 15s、骑手 10s 轮询；派单超时短信兜底，不建长连接 |
| [0033](./adr/0033-search-in-postgres.md) | 搜索在 PG 内做（pg_trgm），不引搜索引擎 |
| [0034](./adr/0034-client-contract-copy-and-telemetry.md) | 错误码生成、文案下发、埋点走自建通道 |
| [0035](./adr/0035-testing-and-ci-gates.md) | 三层测试连真 PG，k6 压测，CI 七项门禁 |
| [0036](./adr/0036-observability-stack.md) | 观测自建一套、独立 compose project，生产 tracing 1% 采样 |
| [0037](./adr/0037-store-sync-contract.md) | 门店端只走增量拉取、统一 bff-staff，设备绑定即登录 |
| [0038](./adr/0038-payment-and-refund-model.md) | 支付单/退款单独立建表，0 元单也走状态机 |
| [0039](./adr/0039-fulfillment-state-write-path.md) | 履约状态只经 trade.Transition，不碰别人的库 |
| [0040](./adr/0040-notifications-and-tickets.md) | 消息与工单统一在 platform，事件自动建单 |
| [0041](./adr/0041-identity-and-sessions.md) | 不透明令牌 + Redis 会话，刷新单次轮换与家族撤销 |
| [0042](./adr/0042-config-distribution.md) | 启动配置归 Kratos，业务配置走快照 + 60s 版本轮询 |
| [0043](./adr/0043-api-versioning-and-client-compat.md) | 只保留 v1、只增不破；最低客户端版本配置化，后端先行 |
| [0044](./adr/0044-approvals-and-timeouts.md) | 审批一张表在 platform，超时由定时任务按配置升级/驳回 |
| [0045](./adr/0045-grayscale-and-open-city.md) | 灰度三层互不替代，放量档位与两级独立回滚 |
| [0046](./adr/0046-master-data-import.md) | 主数据只有 CSV 导入一条入口，导入必然影响价格版本 |
| [0047](./adr/0047-ticket-sla-and-compensation.md) | 工单类型枚举 + 类型×优先级 SLA；补偿独立成单、额度分档 |
| [0048](./adr/0048-store-master-data-and-business-status.md) | 门店主数据/营业状态/围栏判定归 `fulfillment` 单一权威；不建副本表 |
| [0049](./adr/0049-open-city-rehearsal-and-read-models.md) | 首页编排归 `platform`、分类树归 `catalog`；不做物化视图；开城剧本演练 |
| [0050](./adr/0050-promotions-budget-and-limits.md) | 活动归 `member`；活动价不进价格版本；预算/活动库存 TTL 预占；优先级互斥 |
| [0051](./adr/0051-after-sale-and-reverse-logistics.md) | 售后统一 `after_sale`；退货质检后才回补；上门取件/自行寄回；窗口+SLA |
| [0052](./adr/0052-product-model-and-weighted-goods.md) | SPU+SKU 两层；称重预估+调整单；组合拆子 SKU；全局上下架+门店可售 |
| [0053](./adr/0053-dispatch-and-rider-ops.md) | 打分派单+确认；三级递进改派；骑手日结线下打款；轨迹只上报节点 |
| [0054](./adr/0054-membership-levels-and-points.md) | 成长值定级可降级；积分按实付发/批次过期/比例上限抵扣；会员价不改价格表 |
| [0055](./adr/0055-open-api-and-erp-sync.md) | 我方 PG 权威；ERP 只上报+对账；/open/v1 + AppKey 签名 + 范围绑定 |
| [0056](./adr/0056-store-daily-close-and-shifts.md) | 日报按业务日汇总不重算；交接班只登记；首发无现金；POS 流水只对账 |
| [0057](./adr/0057-org-and-business-dashboards.md) | 组织三层但区域只做维度；指标口径集中版本化；看板 T+1 汇总 |
| [0058](./adr/0058-incident-response-and-manual-intervention.md) | 生产禁手改数据；受控运维动作目录；事故记录入仓；季度三练 |
| [0059](./adr/0059-abnormal-orders-and-fund-exceptions.md) | Confirm 失败自动退；重复支付只认一张；缺货只退缺货行；少收不阻断 |
| [0060](./adr/0060-extension-seams-beyond-launch-scope.md) | 首发外只留三类缝：扩展列/端口/配置命名空间；不留半成品 |
| [0061](./adr/0061-store-peripherals-distribution-and-privacy.md) | 秤端上直连；小票端上渲染；APK 内部通道；日志字段白名单；注销即匿名化 |
| [0062](./adr/0062-inventory-batches-stocktake-and-loss.md) | 库存与批次归 trade；单据归 fulfillment；FEFO；盲盘不冻结；临期只出待办 |
| [0063](./adr/0063-single-merchant-business-model.md) | 单商户自营；不分账；单一收款主体；不给外部账号；无存量迁移 |
| [0064](./adr/0064-security-baseline.md) | 对象级两道校验（scope+归属）；404 不 403；参数化与白名单；开放接口 HMAC 防重放；掩码与明文导出审批 |
| [0065](./adr/0065-capacity-and-data-scale.md) | 首年 3 城 50 店；订单表不分区、有界靠归档；压测按一年 1/4 预置；扩容先代码后机器 |
| [0066](./adr/0066-slot-capacity-and-reservation.md) | 模板归 fulfillment、实例容量归 trade；下单预占；满不候补；容量独立于限流；承诺时间只展示 |
| [0067](./adr/0067-client-stability-and-error-reporting.md) | 错误复用埋点通道、签名聚合；四条前端放量门禁；回滚不依赖后端；只收五个性能数 |
| [0068](./adr/0068-payment-channel-contract.md) | 渠道端口七个方法；未知状态→待确认；查单补偿；到账口径不承诺实时；账单解析容错 |
| [0069](./adr/0069-audit-and-operation-trail.md) | 审计白名单全覆盖、服务内同事务写；每服务 audit_log + platform 索引；DB 权限防改；三个查询入口 |
| [0070](./adr/0070-enum-and-dictionary-governance.md) | 状态类 DB ENUM、运营码表用表；只加不删不改名；字典带版本下发；废弃值灰显不改写 |
| [0071](./adr/0071-finance-close-and-revenue-recognition.md) | 完成时确认收入、运费单列；退款双口径与跨期红冲；费用成本单列；月度冻结；错账次月调整 |
| [0072](./adr/0072-shipping-fee-rules.md) | 门店级运费规则表（距离档/起送价/免运费门槛）；运费进快照不分摊；超重按重量档；只有免运费券可抵（门槛基数已改，见 ADR-0072） |
| [0073](./adr/0073-roles-and-permission-matrix.md) | 八个固定角色 + 操作级权限点 + 范围实例；`perm_def` 只增不改；高敏操作声明最小角色集；禁自授权；不引 casbin |
| [0074](./adr/0074-admin-console-information-architecture.md) | 后台按任务组织九个域、清单即 RPC/权限点验收；列表固定形态；详情聚合 + 动作按钮；高危禁批量；只做桌面 Web |
| [0075](./adr/0075-picking-and-redemption.md) | 支付成功即生成一单一任务、不做波次；货位序拣货；行级短拣不给替代品；自提扫码核销、配送单不编码；超时只提醒建工单不自动取消 |
| [0076](./adr/0076-coupon-issuance-and-stacking.md) | 四渠道共用发行入口；一单两槽（商品券 + 运费券）不叠加；过期前 3 天提醒且不延期不补发；全额退才返券；发行量以 PG 条件更新为准 |
| [0077](./adr/0077-dashboard-metrics-and-reports.md) | 固定 13 指标集团/城市/门店三层 + 5 个准出硬门禁；权限点 + 数据范围决定可见层；阈值告警替代异常检测；只有周报与月报；口径只增版本历史不重算 |
| [0078](./adr/0078-delivery-note-and-service-fee.md) | 送货单是独立单据、只收服务费、不锁库存不占时段；服务费纯函数 + 快照；配送复用履约任务；退费按节点分档 |
| [0079](./adr/0079-out-of-stock-substitution.md) | 已并入 ADR-0075（编号保留以维持引用） |
| [0080](./adr/0080-weight-price-subsidy.md) | 已并入 ADR-0059（编号保留以维持引用） |
| [0081](./adr/0081-partial-refund-coupon-reissue.md) | 已并入 ADR-0076（编号保留以维持引用） |
| [0082](./adr/0082-prepaid-card-launch-scope.md) | 购物卡首发只做发行/状态/限额/存管对账（双人复核）；C 端绑卡与卡支付 P1；三项合规进开城门禁 |
| [0083](./adr/0083-parking-payment.md) | 停车寄生两服务：车场/在场归 fulfillment、缴费单归 trade；复用 payment；金额恒等式服务端校验；抵扣月票 P2 |
| [0084](./adr/0084-realname-verification.md) | 实名四态 + 第三方端口；不可用时拒绝交易而非放行；证件密文 + 哈希、注销保留哈希 |
| [0085](./adr/0085-payment-password.md) | 首发只做设置/修改/找回；校验端点就绪但只给购物卡 P1；开关控制暴露面 |
| [0086](./adr/0086-cart.md) | 购物车服务端为准 + 匿名态合并；不存价格、复用 Price；限购加购软校验下单硬校验 |
| [0087](./adr/0087-bulk-price-adjustment.md) | 改价可批量（≤200 SKU/类目比例）+ 预检审批定时生效可回滚；退款发券改配置改权限仍禁批量 |
| [0088](./adr/0088-slot-committable-capacity.md) | 已并入 ADR-0066（编号保留以维持引用） |
| [0089](./adr/0089-staff-roles.md) | 已并入 ADR-0073（编号保留以维持引用） |
| [0090](./adr/0090-erp-outbound-writeback.md) | 履约出库回写 ERP：只回写事实、幂等 + 重试 + 死信重放、失败不阻断 |
| [0091](./adr/0091-free-shipping-threshold.md) | 已并入 ADR-0072（编号保留以维持引用） |
| [0092](./adr/0092-invoice-p1-seam.md) | 发票首发只留 invoice_request 结构 + 双端同文案键；可开票金额=订单实付 |
| [0093](./adr/0093-delivery-slicing-and-sequence.md) | 五切片垂直薄片：S1 最小交易闭环→S2 资金异常→S3 会员增长→S4 多城外卖→S5 长尾；数据先于交易，每片四项 DoD |

## 9. 已知风险与未决

- **Kratos v3**：官方模板 `kratos-layout` 的 `buf.gen.yaml` 已 pin `protoc-gen-go-http/v3`，说明 v3 存在且是当前主线；但其具体 API 面与稳定性仍未核验，开工前对一次官方文档与源码再锁定版本。
- **单机扛全量峰值**：ADR-0004 要求单机能扛峰值，这需要压测证明（9.6 已要求首发前 4 周全链路压测），未压测前不能当结论用。
- **券预占是唯一跨服务写**：下单事务里失败时要依赖 TTL 回收与对账兜底，这条链路的失败注入测试必须覆盖。
- **归档已定形态、未定容量**：归档进独立 archive 库（ADR-0025），但 5 年数据量增长、archive 库的备份频率与跨年查询性能仍需压测数据才能定档。
- **合成探针的覆盖缺口**：只读探针不产生真实订单，因此「下单全链路」的生产健康度只能靠真实成功率指标，不能靠探针。
- **门店端离线细则**：队列存储、重试与清理按需求文档归详设，不在架构层展开。
- ~~**sqlc × goose 迁移的静态解析**~~（**已关闭 2026-11-29**）：spike 用真实 DDL 跑 sqlc v1.31.1，`schema` 直指 goose 迁移目录通过，ENUM / `public.` + `IF NOT EXISTS` / `DO $$` / 分区表 / 生成列 / `ALTER ... RENAME` / `:execrows` / `sqlc.narg` 全部正常，不需要 `schema-dump` 退路；结论与逐项结果见 `docs/adr/0022-data-access-sqlc-and-raw-sql.md`，原型留在一次性分支 `spike/sqlc-goose-ddl`。
