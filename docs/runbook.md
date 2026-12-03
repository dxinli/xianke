# Runbook：降级矩阵、配置键总表、定时任务与上线检查

本文件是**操作侧的唯一权威**：出事时只看这一份。架构决策在 `docs/adr/`，这里的每行都指向对应 ADR。

- 降级开关全部走配置中心（`platform`），60s 快照生效（ADR-0042）；紧急时让实例立即拉一次版本，仍走版本、校验与审计（ADR-0045）。
- 配置键命名：`<域>.<对象>.<属性>`；`feature.*` 是功能开关、`dep.*` 是依赖开关、`alert.*` 是阈值、其余是业务数值。键形状与发布约束见 `docs/agents/rules/configuration.md`。
- 数值键的默认值/范围/Owner 以各服务 `configs/schema.yaml` 为准（发布校验用同一份）；需求基线在 `REQ-CFG-01`（附录 E）；本表只补**系统侧**新增键与生效归属。

## 1. 降级矩阵（`OP-deg`）

「未就绪」= 开城前没接上；「运行期不可用」= 已上线但依赖挂了。两种表现不同，别混。

### 1.1 外部依赖

| 依赖 | 开关键 | 未就绪 | 运行期不可用 | 对外返回 | 开城门禁 |
| --- | --- | --- | --- | --- | --- |
| 门店 ERP/POS 库存与销售同步 | `dep.erp.enabled` | 不开城（库存只能手工维护，零超卖不保证） | 门店进降级标记：**库存只减不增**、差异挂账、计入放量门禁 | 下单照常，展示可能滞后；后台标「同步异常」 | 是 |
| 微信/支付宝小程序平台账号与类目资质 | 无（发布侧） | 该端不上线 | 无运行期概念 | — | 是（按端） |
| 支付渠道商户号（微信/支付宝） | `dep.pay.wechat.enabled` / `dep.pay.alipay.enabled` | 不开城 | 单渠道不可用 → 切备用渠道；两渠道都不可用 → 只允许「稍后支付」 | `PAY_CHANNEL_UNAVAILABLE` + 文案键 | 是（按渠道） |
| 实名二要素核验 | `dep.identity.enabled` | 不开城 | **禁止新下单**（已支付订单不受影响）；允许提交实名但进「审核中」 | `REALNAME_SERVICE_UNAVAILABLE`；下单 `REALNAME_REQUIRED` | 是 |
| 短信通道与模板报备 | `dep.sms.enabled` | 不开城（验证码发不出） | 验证码链路不可用（绑手机号、支付密码找回）；已登录会话不受影响；站内信照常 | `SMS_UNAVAILABLE` + 站内信兜底提示 | 是 |
| 地图与 POI | `dep.map.enabled` | 不开城（围栏与可达性算不了） | 围栏与可达性校验失败 → **按超区拦截** | `DELIVERY_OUT_OF_RANGE` + 「稍后重试」 | 是 |
| 停车场计费/道闸 | `feature.parking.cities` / `feature.parking.stores` | 该城市/门店不启用停车（能力标签关，C 端不展示入口） | 只读展示、**禁止新缴费**；抬杆与抵扣核销降人工 | `PARKING_DEGRADED` | 否（仅启用停车的城市/门店为是） |
| 消息模板与公众号 | `dep.msgpush.enabled` | 不阻断交易 | 仅站内信 + 短信兜底（四类转短信，`sms.daily_cap` 内） | 无错误，静默降级 | 否 |
| 内容安全审核 | `feature.ugc.enabled` | 评价与 UGC 入口不上线 | 同「未就绪」（先审后发，无审核即不发） | 入口隐藏 | 否（P1） |
| 客服渠道（企微/支付宝客服） | `feature.cskf.enabled` | 支付宝端只保留电话客服 | 入口降级为电话 + 站内工单 | 入口隐藏 | 否 |
| 税控与电子发票 | `feature.invoice.online.enabled` | 线上开票不上线，双端提示「门店线下开票」 | 同未就绪 | 文案键 `invoice.offline` | 否（P1） |
| WMS 仓储 | `dep.wms.enabled` | 退入库人工登记、调拨不启用 | 人工登记兜底 | 无错误 | 否（P1） |
| 第三方运力平台 | `dispatch.carrier.enabled` | 纯自营运力，缩减时段容量 | 切回自有运力，不承诺超时 | 无错误，展示口径变化 | 否（P1） |

> 表中大写码（如 `PAY_CHANNEL_UNAVAILABLE`）是客户端会分支的业务 `reason`，需在对应服务的 `api/<svc>/v1/error_reason.proto` 登记；传输/内部错误可用文件内错误守卫的稳定 reason，不必登记。错误文案随 `message` 发布，只有非错误 UI 提示才走文案键（ADR-0094）。

### 1.2 内部依赖

| 依赖 | 开关键 | 表现 | 对外返回 | 依据 |
| --- | --- | --- | --- | --- |
| PG 主库不可写 | 无（自动） | 全部写路径失败，交易停摆；读走只读连接仍可用 | `SYSTEM_BUSY` + 重试提示 | ADR-0013 |
| PG 慢/锁等待 | 无 | 语句超时 60s、锁等待 3s 先失败 | 同上 | ADR-0010 |
| Redis 不可用 | 无（不降级） | **拒绝**：会话/scope/幂等/限流都依赖它，宁停不脏 | `SYSTEM_BUSY` | ADR-0027/0029 |
| RocketMQ 不可用 | 无（自动） | 交易继续（outbox 同事务落库），消息积压，恢复后按序重放 | 无错误 | ADR-0013 |
| 下游服务超时 | `dep.<svc>.enabled` | 只幂等重试 ≤2 次、熔断按「依赖+操作」 | 降级读缓存或报「稍后重试」 | ADR-0028 |
|接入层不可用 | 无 | 端上展示静态降级页（小程序内置兜底页） | 兜底页 + 客服电话 | ADR-0061 |

## 2. 配置键总表（`OP-cfg`）

### 2.1 系统开关类（本仓库自有）

| 键 | 类型 | 默认 | 作用 | ADR |
| --- | --- | --- | --- | --- |
| `city.enabled` | bool | false | 城市开城总闸 | 0045 |
| `feature.<x>.cities` / `.stores` | list | [] | 功能按城市/门店放量 | 0045 |
| `feature.<x>.user_bucket` | 0–100 | 0 | 功能按用户哈希分桶（客户端能力下发） | 0045 |
| `dep.<name>.enabled` | bool | true | 外部依赖开关（见 OP-deg） | 0028 |
| `dep.<svc>.enabled` | bool | true | 内部服务降级开关 | 0028 |
| `alert.metric.<key>.threshold` | 数值 | 按指标 | 看板阈值告警 | 0077 |
| `min_version.<client>` | string | 当前基线 | 小程序/后台/H5 最低版本 | 0043 |
| `min_version.store_app` | int | 当前基线 | 门店 APK 最低 versionCode | 0061 |
| `dispatch.carrier.enabled` | bool | false | 第三方运力 | 0060 |
| `feature.parking.cities` / `.stores` | list | [] | 停车能力标签 | 0083 |
| `feature.ugc.enabled` | bool | false | 评价与 UGC（P1） | 0060 |
| `feature.invoice.online.enabled` | bool | false | 线上开票（P1） | 0092 |
| `feature.prepaid_card.pay_password` | bool | false | 卡支付校验（P1） | 0085 |

### 2.2 业务数值类（`REQ-CFG-01` 的落地归属）

| 键 | 归属服务 | 生效方式 | 备注 |
| --- | --- | --- | --- |
| `svc_fee.strategy` / `.tiers` / `.card_discount` / `.launch_promo` | `trade` | 快照进 `delivery_note.fee_snapshot` | 纯函数 `ServiceFee` | 
| `delivery.fee_tiers` / `delivery.free_threshold` / `delivery.max_distance` | `catalog`（规则表）+ `trade`（快照） | 门店级 `shipping_rule` | 落地为表，键是逻辑名（ADR-0072/0097） |
| `amount_packaging` | `catalog` | 门店级 | 与免运门槛基数同源 |
| `slot.capacity_factor` / `slot.hold_minutes` | `trade` | 即时 | 可承诺量 = `min(人力 × factor, 运力)`（ADR-0066） |
| `order.pay_timeout` | `trade` | 即时 | 超时取消任务读它 |
| `order.cancel_auto_pass` / `order.modify_cutoff` | `trade` | 即时 | 改单截止按状态枚举 |
| `pay.free_password_limit` / `.daily_limit` | `member` | 即时 | P1 卡支付启用后生效 |
| `pickup.timeout_hours` | `trade` | 即时 | 自提超时退款 |
| `picking.timeout_minutes` | `fulfillment` | 即时 | 拣货超时只提醒 + 建工单 |
| `substitute.confirm_minutes` | `trade` | 即时 | 缺货替换确认窗口 |
| `goods.expiry_warn_days` / `expiry.alert_days` | `fulfillment`（待办） | 即时 | 临期待办，不自动降价 |
| `weigh.subsidy_cap` / `.daily_cap` | `trade` | 即时 | 称重贴补上限，计门店成本 |
| `inventory.low_stock_threshold` | `catalog` | 即时 | 「库存紧张」展示 |
| `coupon.max_per_order` / `coupon.reissue_valid_days` | `member` | 即时 | 返等值券有效期 |
| `points.exchange_rate` / `.deduct_cap_ratio` / `.expire_months` | `member` | 按批次 | 过期走批次 |
| `member.tier_threshold` / `.tier_discount` / `.free_shipping_times` / `.free_shipping_daily_times` / `.blackcard_budget` | `member` | 年度/月度 | 成长值年度结算 |
| `parking.rule_table` / `.monthly_pass` / `.grace_minutes` | `fulfillment`（车场）+ `trade`（计费） | 即时 | 抵扣为 P2 留缝 |
| `newcomer.gift` / `marketing.budget` | `member` | 按活动 | 预算耗尽自动停用 |
| `refund.comp_limit_amount` / `.daily_limit` | `platform`（审批）+ `member`（发放） | 即时 | 补偿单额度 |
| `aftersale.fresh_hours` | `trade` | 即时 | 生鲜可退时效 |
| `sms.daily_cap` | `platform` | 即时 | 短信兜底上限 |
| `card.max_face_value` / `.max_balance_per_id` / `.max_purchase_daily` / `.max_pay_per_order` | `member` | 即时 | 按身份证累计 |
| `stats.min_sample_size` | `platform` | 即时 | 准出门禁最小样本 |
| `erp.sync.max_anomaly_days` | `catalog` | 即时 | 连续不一致转「同步异常」 |
| `recon.diff_rate_threshold` | `platform` | 即时 | 0.01%，只生成待办 |
| `archive.retention_days` | 各服务 | 即时 | 终态单据搬 archive |

> 新增数值键必须同时补：默认值 + 范围 + Owner + 关联 ADR，否则 CI 失败（附录 E.1-2）。

> **结构化逻辑键**：`svc_fee.tiers`、`delivery.fee_tiers`、`member.tier_threshold`/`.tier_discount`/`.free_shipping_times`/`.free_shipping_daily_times`、`parking.rule_table`/`.monthly_pass`、`newcomer.gift`、`goods.expiry_warn_days` 是多行/多维规则，配置中心只登记逻辑名，具体行落各服务结构化表（ADR-0097）；表带版本与生效时间，发布=写表+切指针，回滚=切回旧指针。

## 3. 定时任务清单（`OP-cron`）

所有定时任务都在服务进程内，**用 PG 租约选主**（`job_lease`，30s 续约）——多副本只跑一份，不引入独立 worker（ADR-0014/0031）。

| # | 任务 | 周期 | 归属 | 幂等键 | 失败处理 | ADR |
| --- | --- | --- | --- | --- | --- | --- |
| 1 | outbox 中继（发 MQ） | 持续，1s | 各服务 | `event_id` | 重试，超限进死信 + 告警 | 0013 |
| 2 | 未支付超时取消 | 每分钟 | `trade` | `order_id` | 重试 3 次告警 | 0011/0016 |
| 3 | 自提超时退款 | 每 10 分钟 | `trade` | `order_id` | 转工单 | 0059 |
| 4 | 支付查单补偿 | 30s 起查，5 分钟封顶 | `trade` | `payment_id` | 进人工 | 0068 |
| 5 | 退款查单补偿 | 每 30 分钟，24h 封顶 | `trade` | `refund_id` | 转工单 | 0068 |
| 6 | 审批 SLA 升级/驳回 | 每分钟 | `platform` | `approval_id` | 告警 | 0044 |
| 7 | 工单 SLA 预警/升级 | 每分钟 | `platform` | `ticket_id` | 告警 | 0047 |
| 8 | 活动预算预占对账 | 每 10 分钟 | `member` | `reservation_id` | 释放悬挂预占 + 告警 | 0050 |
| 9 | 券过期提醒 | 每日 09:00 | `member` | `coupon_id` | 静默 | 0076 |
| 10 | 券/积分过期处理 | 每日 00:30 | `member` | `batch_id` | 断言 + 告警 | 0054 |
| 11 | 成长值年度结算 | 1 月 1 日 02:00 | `member` | `year` | 可重跑（幂等） | 0054 |
| 12 | 各服务日结导出 | 每日 01:00 | 各服务 → `platform` | `(svc, biz_date)` | 失败重试后告警 | 0026 |
| 13 | 门店日报生成 | 业务日切换后 | `fulfillment` | `(store_id, biz_date)` | 重跑幂等 | 0056 |
| 14 | 渠道账单拉取 + 对账 | 每日 02:00 / 03:00 | `platform` | `(channel, biz_date)` | 缺文件只告警 | 0026/0068 |
| 15 | 月结包 + 冻结上月 | 每月 1 日 04:00 | `platform` | `(year_month)` | 冻结后不可重跑 | 0071 |
| 16 | 归档搬运（终态） | 每日 05:00 | 各服务 | `(table, id)` | 单事务分批，失败续跑 | 0012 |
| 17 | 库存流水断言 | 每日 06:00 | `trade` | `(store_id, sku_id)` | 差异告警，不自动修 | 0062 |
| 18 | 账本余额断言 | 每日 06:10 | `trade` | `(account_id)` | 告警 | 0011 |
| 19 | 审计索引计数校验 | 每日 06:20 | `platform` | `biz_date` | 告警 | 0069 |
| 20 | 看板汇总 T+1 | 每日 05:30 | `platform` | `(metric_key, biz_date)` | 重跑幂等 | 0077 |
| 21 | 临期待办生成 | 每日 07:00 | `fulfillment` | `(sku_id, batch_id)` | 静默 | 0062 |
| 22 | 死信扫描 | 每 10 分钟 | 各服务 | `message_id` | 告警 + 人工重放 | 0013 |
| 23 | 配置版本轮询 | 60s | 各服务客户端 | `version` | 用旧快照 + 告警 | 0042 |
| 24 | 备份校验 | 每周日 03:00 | 运维（脚本） | `backup_id` | 告警 | 0065 |

> 新增定时任务必须：进本表 + 声明幂等键 + 声明失败处理；没有幂等键的任务不允许上线。

## 4. 上线前检查表（`OP-launch`，开城剧本最后一步）

- ICP 备案、类目资质、隐私政策、用户协议、预付卡章程与存管账户（ADR-0063）
- 支付渠道商户号 + 回调地址白名单 + 证书（按渠道）
- 实名、短信、地图、ERP 四类依赖就绪（附录 D 开城门禁 = 是）
- `min_version.*` 与端上实际版本一致
- 降级开关默认值 = 「全开」（`dep.*` true）而不是「全关」
- 监控与告警通道验证一次（发一条测试 P0）

## 5. 扩容决策表（`OP-scale`）

| 信号 | 阈值 | 动作 |
| --- | --- | --- |
| CPU 峰值 | > 60% 持续一周 | 先查慢查询与索引，再考虑加机器 |
| PG 连接 | > 70% | 查连接泄漏与长事务 |
| 慢查询总耗时 | 周环比 > 50% | review `pg_stat_statements` top10 |
| 日订单 | 环比 > 30% 连续两周 | 评估归档节奏与分区评审（> 1000 万行开 ADR） |

顺序固定：**先代码与索引 → 再缓存 → 最后加机器**（ADR-0065）。

## 6. 季度演练（`OP-drill`）

| 演练 | 频率 | 通过标准 |
| --- | --- | --- |
| PG 恢复 | 每季度 | 从备份恢复到可用实例 ≤ 2 小时，对账差异 0 |
| 降级演练 | 每季度 | 关掉 `dep.erp.enabled` + 一个支付渠道，交易仍可完成 |
| 对账异常 | 每季度 | 构造单边账，系统只生成待办、不自动改账 |
