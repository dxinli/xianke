# 运营后台页面清单

> 来源：ADR-0074。本文是 `bff-staff` RPC 与权限点的**验收清单**：每个页面声明所需权限点与依赖 RPC；未被执行清单引用的 RPC 视为孤儿接口，CI 阻断。

### 灰度门禁看板（内部页）

与经营看板分开的 5 个门禁指标：超卖笔数、资损笔数、履约准时率、客诉率、对账差异率（阈值与口径见 ADR-0077）。每次放量审批必须引用当档 5 个数；未达标即按「暂停放量/立即回滚」处理。

## 组织方式

九个任务域，每个域对应一类人日常要完成的一类活。页面只在桌面 Web（≥1280px）提供，不做移动端适配。

跨域通用形态（所有列表页与详情页一致）：

- 列表页：固定筛选（≤4）+ 排序白名单 + 分页；批量操作上限 200 条、二次确认；无自定义列与保存视图。
- 详情页：主对象 + 关联抽屉（BFF 一次聚合摘要，抽屉按需二次请求）；不直接改字段与状态，只点动作按钮。
- 动作按钮：一个 `service` 方法 + 一个权限点 + 一条审计 + 一个幂等键；高危动作额外「二次确认 + 原因必填」，且禁止批量。

## 1. 订单处理

| 页面 | 做什么 | 权限点 | 依赖 RPC |
| --- | --- | --- | --- |
| 订单列表 | 按门店/状态/时间/手机号查订单 | `order.list` | `bff-staff.ListOrders` |
| 订单详情 | 主对象 + 支付/退款/库存/审计抽屉；动作：取消、改约、改地址（拣货前）、重推履约、补发通知 | `order.detail`、`order.cancel`、`order.reschedule`、`order.notify.resend` | `bff-staff.GetOrder`、`trade.CancelOrder`、`trade.Reschedule`、`platform.ResendNotification` |
| 异常订单 | 支付异常、部分履约、超时未取、离线冲突 | `order.abnormal.list` | `bff-staff.ListAbnormalOrders` |
| 短拣与缺货 | 行级缺货记录与退款结果 | `order.shortpick.list` | `bff-staff.ListShortPicks` |
| 送货单 | 线下小票核验、驳回、服务费退费、配送进度 | `delivery.note.handle` | `bff-staff.ListDeliveryNotes`、`trade.ReviewDeliveryNote`、`trade.RefundServiceFee` |
| 发票申请（M15，P1 预留） | 线上开票登记与状态回填；首发只提示门店线下开票 | `order.invoice.request` | `trade.RequestInvoice`（M15 新增） |

## 2. 售后处理

| 页面 | 做什么 | 权限点 | 依赖 RPC |
| --- | --- | --- | --- |
| 售后列表 | 按类型/状态/SLA 到期查 | `after_sale.list` | `bff-staff.ListAfterSales` |
| 售后详情 | 主对象 + 凭证/质检/退款/工单抽屉；动作：审核通过、驳回（原因必填）、登记收货、录质检结论、发起退款 | `after_sale.review`、`after_sale.receive`、`after_sale.qc`、`after_sale.refund` | `bff-staff.GetAfterSale`、`trade.ReviewAfterSale`、`trade.ReceiveReturn`、`trade.RecordQc`、`trade.CreateRefund` |
| 退货质检 | 待质检队列 + 结论录入（可二次销售/报损/退回供应商） | `after_sale.qc` | `trade.RecordQc` |

## 3. 门店作业监控

- **停车在场查询**：车牌掩码、在场时长、缴费流水；只读。

| 页面 | 做什么 | 权限点 | 依赖 RPC |
| --- | --- | --- | --- |
| 门店作业看板 | 各店在途拣货、待核销、待交接、异常数 | `store.ops.board` | `bff-staff.GetStoreOpsBoard` |
| 门店详情 | 主数据 + 营业状态 + 时段容量 + 设备绑定抽屉 | `store.detail` | `bff-staff.GetStore`、`fulfillment.GetStore` |
| 营业状态操作 | 开店/闭店/暂停接单（原因必填） | `store.status.change` | `fulfillment.ChangeBusinessStatus` |
| 设备换绑 | 白名单设备换绑审批 | `store.device.rebind` | `fulfillment.RebindDevice` |
| 巡店任务 | 计划、检查项、整改单 | `store.inspect.*` | `platform.*Inspection*` |
| 门店日报与差异 | 日报查看、差异台账与调账审批 | `store.daily.view`、`store.diff.approve` | `bff-staff.GetStoreDaily`、`platform.ApproveStoreDiff` |

## 4. 商品与价格

- **批量改价**：预检报告（影响 SKU/均价变化/低于成本价行）→ 审批 → 定时生效 → 回滚；`price.batch_adjust` / `price.batch_revert`；单批 ≤200 SKU。

| 页面 | 做什么 | 权限点 | 依赖 RPC |
| --- | --- | --- | --- |
| 商品列表 | SPU/SKU 检索、上下架 | `sku.list`、`sku.publish` | `catalog.*Sku*` |
| 门店可售 | 门店 × SKU 可售开关与价格 | `sku.store_availability.edit` | `catalog.UpdateStoreSku` |
| 改价申请 | 店长申请的审批（>5% 走财务） | `sku.price.approve` | `platform.ApprovePriceChange` |
| 主数据导入 | 上传 → 预检报告 → 审批 → 导入 job | `import.submit`、`import.approve` | `platform.SubmitImport`、`platform.ApproveImport` |
| 批次与临期 | 批次列表、临期待办 | `stock.batch.view`、`stock.expiry.todo` | `trade.ListBatches` |
| 盘点与报损 | 盘点单与报损单审批 | `stock.stocktake.approve`、`stock.loss.approve` | `trade.ApproveStocktake`、`trade.ApproveLoss` |

## 5. 活动与营销

| 页面 | 做什么 | 权限点 | 依赖 RPC |
| --- | --- | --- | --- |
| 活动列表/详情 | 定义、参与商品、预算、活动库存、互斥组 | `activity.list`、`activity.edit`、`activity.publish` | `member.*Activity*` |
| 券模板 | 券模板、发放渠道、预算 | `coupon.template.edit` | `member.*CouponTemplate*` |
| 发券任务 | 定向/批量发券（低危批量除外，属高危） | `coupon.grant` | `member.GrantCoupon` |
| 会员与积分 | 等级阈值、积分规则查看 | `member.config.view` | `member.GetMemberConfig` |

## 6. 配置与权限

| 页面 | 做什么 | 权限点 | 依赖 RPC |
| --- | --- | --- | --- |
| 配置中心 | 键值编辑、发布、版本回退、发布记录 | `config.view`、`config.publish`、`config.rollback` | `platform.*Config*` |
| 灰度开关 | 城市/门店/白名单档位 | `grayscale.edit` | `platform.UpdateFeatureFlags` |
| 角色与授权 | 角色权限点、人员范围绑定、到期时间 | `rbac.role.view`、`rbac.assignment.edit` | `platform.*Role*` |
| 字典与文案 | 码表、文案键与文案值 | `dict.edit`、`copy.edit` | `platform.*Dict*`、`platform.*Copy*` |
| 审计查询 | 按对象/人/动作三类入口 | `audit.view`（敏感字段默认脱敏） | `platform.QueryAudit` |

## 7. 对账与财务

| 页面 | 做什么 | 权限点 | 依赖 RPC |
| --- | --- | --- | --- |
| 对账批次 | 按渠道 × 业务日的批次与差异率 | `recon.batch.view` | `platform.ListReconBatches` |
| 差异台账 | 单边账挂账、处理、重跑 | `recon.diff.handle`、`recon.rerun` | `platform.HandleReconDiff` |
| 渠道账单 | 原件下载、解析结果 | `recon.bill.view` | `trade.DownloadBill` |
| 月结包 | 生成、冻结、调整分录 | `finance.close.run`、`finance.adjust` | `platform.RunFinanceClose`、`platform.PostAdjustment` |
| 骑手日结 | 日结单查看与导出 | `rider.settlement.view` | `fulfillment.ListRiderSettlements` |
| 购物卡台账 | 发行批次、卡状态、余额台账、存管对账 | `prepaid.card.view`、`prepaid.card.issue` | `member.ListPrepaidCards`、`platform.SubmitApproval` |

## 8. 客服工单

- **实名审核查询**：状态、原因码、掩码证件；只读 + 审计。

| 页面 | 做什么 | 权限点 | 依赖 RPC |
| --- | --- | --- | --- |
| 工单列表 | 按类型/优先级/SLA 到期 | `ticket.list` | `platform.ListTickets` |
| 工单详情 | 主对象 + 关联订单/售后/审计抽屉；动作：回复、升级、关闭、发起补偿 | `ticket.reply`、`ticket.escalate`、`ticket.close`、`compensation.create` | `platform.*Ticket*`、`platform.CreateCompensation` |
| 补偿审批 | 按额度分档审批 | `compensation.approve` | `platform.ApproveCompensation` |

## 9. 经营看板

| 页面 | 做什么 | 权限点 | 依赖 RPC |
| --- | --- | --- | --- |
| 城市/门店看板 | T+1 指标（口径键来自 `metric_def`） | `dashboard.view` | `platform.QueryMetrics` |
| 实时三数 | 当日下单/支付成功/超时取消 | `dashboard.realtime` | `platform.QueryRealtimeCounters` |
| 报表 | 固定报表 + 参数白名单 + 异步导出 | `report.run`、`report.export` | `platform.RunReport` |
| 客户端质量 | 错误 Top20、版本分布、白屏率 | `client.quality.view` | `platform.QueryClientQuality` |

固定 **13 个指标、三层维度**（集团 / 城市 / 门店，同一批指标换维度过滤；不做自定义看板）。键与口径见 `metric_def`，ADR 见 `docs/adr/0077-dashboard-metrics-and-reports.md`。

| 分组 | 指标键 |
| --- | --- |
| 交易 | `order.created` / `order.paid` / `order.pay_success_rate` / `order.timeout_cancel` |
| 商品 | `sales.gmv_paid` / `sales.aov` / `refund.amount` / `refund.rate` |
| 履约 | `fulfill.pick_duration_avg` / `fulfill.delivery_timeout` / `fulfill.short_pick_rate` |
| 门店 | `store.open_count` / `store.oos_sku_count` |

周报（每周一 09:00，上周 × 城市对比 + 环比）与月报（月结后，引月结包）自动生成并推送，**不支持订阅式自定义报告**。

## 不在后台做的事

- 门店现场作业（拣货、核销、称重、打印）——只在门店 Android。
- 明文数据导出——走审批 + 水印 + 24h 签名链接，不提供「直接下 CSV」。
- 任意 SQL / 拖拽建模——不做（ADR-0057）。
- 高危批量（退款、改价、发券、改配置、改权限）——禁止。
