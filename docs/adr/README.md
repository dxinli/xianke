# ADR

决策**理由库**：每篇回答「为什么这样定、否决了什么」。当前事实（规格）在 [`docs/spec/`](../spec/)；冲突时以规格为准并回头改 ADR（见 [`docs/agents/domain.md`](../agents/domain.md)）。

- 编号四位零填充、连续；被整篇吸收的 ADR 缩成三行 stub，**编号保留**以维持引用稳定。
- 新增 ADR 必须同时：补进下方索引、在 `docs/spec/` 对应章节落结论、必要时改 `docs/agents/rules/`。
- `bash script/docs-check.sh` 校验编号连续、索引齐全、引用可解析、stub 形态与退役术语。

# ADR 决策索引

| ADR | 一句话 |
| --- | --- |
| [0001](./0001-service-boundaries.md) | 五服务 + 库存时段归 trade，券预占是唯一需分布式预占/补偿的跨服务写 |
| [0002](./0002-http-boundary-and-contract.md) | 不引网关产品：nginx + Go 接入层；proto-first |
| [0003](./0003-events-and-timers.md) | PG outbox + 定时表，不用 MQ 延迟消息做业务超时 |
| [0004](./0004-runtime-topology.md) | 2 台云主机 Compose，应用双活、库单主 |
| [0005](./0005-state-machine-form.md) | 代码内转移表，唯一 Transition 入口 |
| [0006](./0006-pricing-and-order-snapshot.md) | 纯函数计价，下单复用试算快照 |
| [0007](./0007-discount-allocation.md) | 逐级比例 + 最大余额法，分摊只写一次 |
| [0008](./0008-preview-token-and-idempotency.md) | token 进 Redis、幂等键进 PG |
| [0009](./0009-offline-replay-adjudication.md) | 离线补传逐条裁决，冲突不覆盖 |
| [0010](./0010-pricing-rule-order.md) | 优先级常量锁死顺序，规则不读外部状态 |
| [0011](./0011-ledger-and-balance.md) | 账本 + 物化余额 + 批次剩余，三方对账 |
| [0012](./0012-order-snapshot-scope.md) | 快照存计价全量 + 展示最小集 |
| [0013](./0013-at-least-once-events.md) | 至少一次 + 聚合版本，跳跃回查 |
| [0014](./0014-timers-with-pg-lease.md) | PG 租约定时任务，不引调度服务 |
| [0015](./0015-observability-and-alerting.md) | 三条黄金信号 + 只读合成探针 |
| [0016](./0016-backup-and-restore.md) | 托管 PITR + 季度演练，outbox 覆盖备份窗口 |
| [0017](./0017-miniapp-capability-adapter.md) | 能力接口 + 两套实现 + lint 焊死 |
| [0018](./0018-store-offline-local-model.md) | 门店本地只存作业最小投影 |
| [0019](./0019-access-layer-scope.md) |接入层（`storefront`/`staff`）不做「是否允许」判断 |
| [0020](./0020-config-schema.md) | 配置标量键五类 + 结构化配置表（0097），schema 汇总生成，禁止表达式 |
| [0021](./0021-monorepo-layout.md) | 单 module 大仓，`app/`+`api/`+`clients/`，depguard 焊边界 |
| [0022](./0022-data-access-sqlc-and-raw-sql.md) | sqlc 生成读/CRUD，七条写路径手写 pgx |
| [0023](./0023-codegen-policy.md) | 只生成七类，生成物入库 + 漂移检测 |
| [0024](./0024-migration-execution.md) | 迁移是独立发布步骤，只从迁移机跑，前滚不跑 down |
| [0025](./0025-archival-and-retention.md) | 归档进独立 archive 库，保留期一张表驱动 |
| [0026](./0026-reconciliation-across-services.md) | 对账由 platform 统揽，各服务只出日结导出 |
| [0027](./0027-data-scope-propagation.md) | 数据范围随签名 scope 头下推，落在 Repo 签名 |
| [0028](./0028-external-dependency-adapters.md) | 依赖端口放服务内，超时/熔断统一，降级靠配置开关 |
| [0029](./0029-cache-layering-and-invalidation.md) | 单层 Redis，价格按版本换键，库存只缓存展示 |
| [0030](./0030-rate-limiting-and-risk-control.md) | 限流只在入口两层，不建秒杀通道，不做真排队 |
| [0031](./0031-async-jobs-exports-and-files.md) | 任务跟业务同库，导出分档，文件走对象存储与预签名 |
| [0032](./0032-client-realtime-polling.md) | 门店 15s、骑手 10s 轮询；派单超时短信兜底，不建长连接 |
| [0033](./0033-search-in-postgres.md) | 搜索在 PG 内做（pg_trgm），不引搜索引擎 |
| [0034](./0034-client-contract-copy-and-telemetry.md) | 错误码生成、文案下发、埋点走自建通道 |
| [0035](./0035-testing-and-ci-gates.md) | 三层测试连真 PG，k6 压测，CI 八项门禁 |
| [0036](./0036-observability-stack.md) | 观测自建一套、独立 compose project，生产 tracing 1% 采样 |
| [0037](./0037-store-sync-contract.md) | 门店端只走增量拉取、统一 staff，设备绑定即登录 |
| [0038](./0038-payment-and-refund-model.md) | 支付单/退款单独立建表，0 元单也走状态机 |
| [0039](./0039-fulfillment-state-write-path.md) | 履约状态只经 trade.Transition，不碰别人的库 |
| [0040](./0040-notifications-and-tickets.md) | 消息与工单统一在 platform，事件自动建单 |
| [0041](./0041-identity-and-sessions.md) | 不透明令牌 + Redis 会话，刷新单次轮换与家族撤销 |
| [0042](./0042-config-distribution.md) | 启动配置归 Kratos，业务配置走快照 + 60s 版本轮询 |
| [0043](./0043-api-versioning-and-client-compat.md) | 只保留 v1、只增不破；最低客户端版本配置化，后端先行 |
| [0044](./0044-approvals-and-timeouts.md) | 审批一张表在 platform，超时由定时任务按配置升级/驳回 |
| [0045](./0045-grayscale-and-open-city.md) | 灰度三层互不替代，放量档位与两级独立回滚 |
| [0046](./0046-master-data-import.md) | 主数据只有 CSV 导入一条入口，导入必然影响价格版本 |
| [0047](./0047-ticket-sla-and-compensation.md) | 工单类型枚举 + 类型×优先级 SLA；补偿独立成单、额度分档 |
| [0048](./0048-store-master-data-and-business-status.md) | 门店主数据/营业状态/围栏判定归 `fulfillment` 单一权威；不建副本表 |
| [0049](./0049-open-city-rehearsal-and-read-models.md) | 首页编排归 `platform`、分类树归 `catalog`；不做物化视图；开城剧本演练 |
| [0050](./0050-promotions-budget-and-limits.md) | 活动归 `member`；活动价不进价格版本；预算/活动库存 TTL 预占；优先级互斥 |
| [0051](./0051-after-sale-and-reverse-logistics.md) | 售后统一 `after_sale`；退货质检后才回补；上门取件/自行寄回；窗口+SLA |
| [0052](./0052-product-model-and-weighted-goods.md) | SPU+SKU 两层；称重预估+调整单；组合拆子 SKU；全局上下架+门店可售 |
| [0053](./0053-dispatch-and-rider-ops.md) | 打分派单+确认；三级递进改派；骑手日结线下打款；轨迹只上报节点 |
| [0054](./0054-membership-levels-and-points.md) | 成长值定级可降级；积分按实付发/批次过期/比例上限抵扣；会员价不改价格表 |
| [0055](./0055-open-api-and-erp-sync.md) | 我方 PG 权威；ERP 只上报+对账；/open/v1 + AppKey 签名 + 范围绑定 |
| [0056](./0056-store-daily-close-and-shifts.md) | 日报按业务日汇总不重算；交接班只登记；首发无现金；POS 流水只对账 |
| [0057](./0057-org-and-business-dashboards.md) | 组织三层但区域只做维度；指标口径集中版本化；看板 T+1 汇总 |
| [0058](./0058-incident-response-and-manual-intervention.md) | 生产禁手改数据；受控运维动作目录；事故记录入仓；季度三练 |
| [0059](./0059-abnormal-orders-and-fund-exceptions.md) | Confirm 失败自动退；重复支付只认一张；缺货只退缺货行；少收不阻断 |
| [0060](./0060-extension-seams-beyond-launch-scope.md) | 首发外只留三类缝：扩展列/端口/配置命名空间；不留半成品 |
| [0061](./0061-store-peripherals-distribution-and-privacy.md) | 秤端上直连；小票端上渲染；APK 内部通道；日志字段白名单；注销即匿名化 |
| [0062](./0062-inventory-batches-stocktake-and-loss.md) | 库存与批次归 trade；单据归 fulfillment；FEFO；盲盘不冻结；临期只出待办 |
| [0063](./0063-single-merchant-business-model.md) | 单商户自营；不分账；单一收款主体；不给外部账号；无存量迁移 |
| [0064](./0064-security-baseline.md) | 对象级两道校验（scope+归属）；404 不 403；参数化与白名单；开放接口 HMAC 防重放；掩码与明文导出审批 |
| [0065](./0065-capacity-and-data-scale.md) | 首年 5 城 100 店；订单表不分区、有界靠归档；压测按一年 1/4 预置；扩容先代码后机器 |
| [0066](./0066-slot-capacity-and-reservation.md) | 模板归 fulfillment、实例容量归 trade；下单预占；满不候补；容量独立于限流；承诺时间只展示 |
| [0067](./0067-client-stability-and-error-reporting.md) | 错误复用埋点通道、签名聚合；四条前端放量门禁；回滚不依赖后端；只收五个性能数 |
| [0068](./0068-payment-channel-contract.md) | 渠道端口七个方法；未知状态→待确认；查单补偿；到账口径不承诺实时；账单解析容错 |
| [0069](./0069-audit-and-operation-trail.md) | 审计白名单全覆盖、服务内同事务写；每服务 audit_log + platform 索引；DB 权限防改；三个查询入口 |
| [0070](./0070-enum-and-dictionary-governance.md) | 状态类 DB ENUM、运营码表用表；只加不删不改名；字典带版本下发；废弃值灰显不改写 |
| [0071](./0071-finance-close-and-revenue-recognition.md) | 完成时确认收入、运费单列；退款双口径与跨期红冲；费用成本单列；月度冻结；错账次月调整 |
| [0072](./0072-shipping-fee-rules.md) | 门店级运费规则表（距离档/起送价/免运费门槛）；运费进快照不分摊；超重按重量档；只有免运费券可抵（门槛基数=商品金额+打包费，不减券与积分） |
| [0073](./0073-roles-and-permission-matrix.md) | 八个固定角色 + 操作级权限点 + 范围实例；`perm_def` 只增不改；高敏操作声明最小角色集；禁自授权；不引 casbin |
| [0074](./0074-admin-console-information-architecture.md) | 后台按任务组织九个域、清单即 RPC/权限点验收；列表固定形态；详情聚合 + 动作按钮；高危禁批量；只做桌面 Web |
| [0075](./0075-picking-and-redemption.md) | 支付成功即生成一单一任务、不做波次；货位序拣货；行级短拣，用户可选同价或更低价替换；自提扫码核销、配送单不编码；超时只提醒建工单不自动取消 |
| [0076](./0076-coupon-issuance-and-stacking.md) | 四渠道共用发行入口；一单两槽（商品券 + 运费券）不叠加；过期前 3 天提醒且不延期不补发；整单退原券（已过期返等值券）、部分退等值券；发行量以 PG 条件更新为准 |
| [0077](./0077-dashboard-metrics-and-reports.md) | 固定 13 指标集团/城市/门店三层 + 5 个准出硬门禁；权限点 + 数据范围决定可见层；阈值告警替代异常检测；只有周报与月报；口径只增版本历史不重算 |
| [0078](./0078-delivery-note-and-service-fee.md) | 送货单是独立单据、只收服务费、不锁库存不占时段；服务费纯函数 + 快照；配送复用履约任务；退费按节点分档 |
| [0079](./0079-out-of-stock-substitution.md) | 已并入 ADR-0075（编号保留以维持引用） |
| [0080](./0080-weight-price-subsidy.md) | 已并入 ADR-0059（编号保留以维持引用） |
| [0081](./0081-partial-refund-coupon-reissue.md) | 已并入 ADR-0076（编号保留以维持引用） |
| [0082](./0082-prepaid-card-launch-scope.md) | 购物卡首发只做发行/状态/限额/存管对账（双人复核）；C 端绑卡与卡支付 P1；三项合规进开城门禁 |
| [0083](./0083-parking-payment.md) | 停车寄生两服务：车场/在场归 fulfillment、缴费单归 trade；复用 payment；金额恒等式服务端校验；抵扣月票 P2 |
| [0084](./0084-realname-verification.md) | 实名四态 + 第三方端口；不可用时拒绝交易而非放行；证件密文 + 哈希、注销保留哈希 |
| [0085](./0085-payment-password.md) | 首发只做设置/修改/找回；校验端点就绪但只给购物卡 P1；开关控制暴露面 |
| [0086](./0086-cart.md) | 购物车服务端为准 + 匿名态合并；不存价格、复用 Price；限购加购软校验下单硬校验 |
| [0087](./0087-bulk-price-adjustment.md) | 改价可批量（≤200 SKU/类目比例）+ 预检审批定时生效可回滚；退款发券改配置改权限仍禁批量 |
| [0088](./0088-slot-committable-capacity.md) | 已并入 ADR-0066（编号保留以维持引用） |
| [0089](./0089-staff-roles.md) | 已并入 ADR-0073（编号保留以维持引用） |
| [0090](./0090-erp-outbound-writeback.md) | 履约出库回写 ERP：只回写事实、幂等 + 重试 + 死信重放、失败不阻断 |
| [0091](./0091-free-shipping-threshold.md) | 已并入 ADR-0072（编号保留以维持引用） |
| [0092](./0092-invoice-p1-seam.md) | 发票首发只留 invoice_request 结构 + 双端同文案键；可开票金额=订单实付 |
| [0093](./0093-delivery-slicing-and-sequence.md) | 五切片垂直薄片：S1 最小交易闭环→S2 资金异常→S3 会员增长→S4 多城外卖→S5 长尾；数据先于交易，每片四项 DoD |
| [0094](./0094-error-model-kratos-v3-official.md) | 错误模型回 Kratos v3：公开错误用 Kratos errors、根因用标准库；客户端分支的业务 reason 进 error_reason enum（不强制全部），文件内守卫；接入层透传不归一；无 reason CI 守卫 |
| [0095](./0095-data-naming-and-lifecycle-conventions.md) | 表名单数、保留字加服务前缀、主键 IDENTITY；跨服务存不可变 ID；不软删；主库不设只读报表角色；比率 numeric(6,4) |
| [0096](./0096-inbound-timeout-and-retry.md) | 入站超时 3s/10s、同幂等键最多 2 次；可重试 = 429/5xx + Retry-After，带 reason 的 4xx 不可重试；与出站 ADR-0028 分开 |
| [0097](./0097-structured-config-tables.md) | 配置两类形态：标量键沿用五类；多行/多维规则落服务侧结构化表，配置中心只存版本指针；禁自由 JSON |
| [0098](./0098-protovalidate-cel.md) | 校验用 protovalidate：规则 `buf.validate` CEL 写 proto、运行时执行；不生成 Validate 代码；删除 PGV，模板收敛为两份 |
| [0099](./0099-go-tool-directive-for-generators.md) | 工具链版本纪律收口至 `tools.md`：wire 与 Go proto 插件版本由 go.mod 的 `tool` 指令决定，其余在 mise.toml（编号保留以维持引用） |
