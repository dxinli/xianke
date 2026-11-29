# 履约状态写入：只经 trade.Transition，不碰别人的库

门店接单、拣货完成、核销、送达这些动作发生在 `fulfillment`，但订单的 `fulfillment_status` 只有一个写入口：`trade.Transition`。

`fulfillment` 完成本地动作后，同步调用 `trade.Transition(order_id, from, to, actor, idempotency_key)`；`trade` 校验转移表与守卫（例如「未支付不能接单」「已归档不能迁移」），同事务写 `order_status_logs` 与 outbox。守卫不通过时 `Transition` 返回结构化拒绝码，`fulfillment` 把这次本地动作记为冲突（进异常列表），**不重试到成功为止**。

`fulfillment` 自己的拣货任务、配送单状态留在自己的库里，与订单状态靠事件对齐；两套状态各自有自己的状态机，不共享一张表。

链路上从 BFF 起算是两跳（`bff-staff` → `fulfillment` → `trade`），符合 ADR-0002 的同步链上限。

## Considered Options

- **`fulfillment` 直接写 trade 库**：省一次调用，但违反「不读不写别人的库」，并且让状态机出现第二个写入口——`order_status_logs` 与 outbox 都可能被绕过。
- **`fulfillment` 发事件、`trade` 消费后迁移**：完全解耦，但门店点「接单」后界面上要等事件到达才变，失败时也无法向店员返回明确原因。
- **`fulfillment` 自己维护订单履约状态副本**：读快，但两份状态迟早不一致，且「唯一判据」失效。

## Consequences

- `Transition` 必须支持幂等键，门店离线补传会重复调用（ADR-0009）。
- 冲突要能被人看见：店员端「异常/冲突」列表 + 可转工单，不能只写日志。
- 为控制同步链长度，`bff-staff` 不得串联第三个服务；需要更多数据走聚合接口或异步。
