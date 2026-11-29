# 发票：首发不做线上开票，双端一致「门店线下开票」，只留 `invoice_request` 结构设计

需求 §5.5 与模块表：M15 线上开票为 **P1**，首发 C 端与后台的行为**完全一致**——提示"请联系门店线下开票"。

- 首发**不建** `invoice` 表、不做开票服务对接、不在订单上加 `invoice_status`（ADR-0060 已否过）。
- 只留**结构设计**（写在 ADR 里，不写迁移）：`invoice_request`（`order_id`、`title_type`（个人/企业）、`title`、`tax_no`、`amount`（= 订单实付）、`status`（待开/已开/已驳回）、`file_key`、`requested_by`、`requested_at`），M15 上线时新增表并接开票服务，**不改订单表结构**。
- 双端文案同一个键 `copy.invoice.offline_hint`（ADR-0034），避免两端说法不一。
- 金额口径：可开票金额 = 订单实付（含运费与打包费，不含券与积分抵扣部分），退款后按剩余可开票金额；这条口径现在就定，避免 M15 时再吵。

## Context

ADR-0060 只写了"发票首发外、走财务线下"，没有落 P1 留缝与双端一致性。需求里发票既出现在 C 端订单详情，也出现在后台订单详情，两边文案不一致会让客服被反复问。

## Considered Options

- **只留结构设计 + 统一文案（采纳）**：M15 增量小，首发零成本。
- 首发就建空表：ADR-0060 已否（空表是死代码）。
- 首发做电子发票对接：P1 范围被提前，工作量与合规成本都不小。
- 两端各自提示：文案漂移。
- 现在不定金额口径：M15 时返工。

## Consequences

- `docs/agents/rules/contracts-and-clients.md` 补一条"发票提示双端同键"。
- 可开票金额口径写进 `GLOSSARY.md`「可开票金额」。
- M15 立项时只需：新增 `invoice_request` 迁移 + 开票服务端口 + 后台页面（`docs/admin-pages.md` 订单域预留一行）。
