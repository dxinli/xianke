# 三维状态机用代码内的转移表

`order.status` / `fulfillment_status` / `refund_status` 三个维度各有一张**代码内转移表**（`from → to` + 守卫条件），状态值以 DB `ENUM` 入库（ADR-0070）。所有状态变更只经 `trade` 的 `Transition` 入口，在同一事务里写 `order_status_log` 与 outbox。

## Considered Options

- 数据库状态机表（运行时查表、运维可改）：把业务规则挪进数据，改错一个格子就是生产事故，且没有编译期与测试期保护。
- 事件溯源：订单由事件重建，重放、快照、版本迁移都要自己造，对单人维护过重。

## Consequences

- 表驱动测试枚举全部 `(from, to)` 组合，非法边必须有测试证明被拒——6.8 的写序规则（先 fulfillment 60 再 order、驳回回精确值、终态不可流转）靠这个结构性保证，而不是靠自觉。
- **禁止任何代码直接 `UPDATE ... SET status`**；新增状态必须先改转移表与测试。
