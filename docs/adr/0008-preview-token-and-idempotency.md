# 试算凭证放 Redis、幂等键放 PG

`preview_token` 存 Redis（10 分钟 TTL、一次性、用后即删，防重放）；`idempotency_key` 存 PG（24 小时、唯一键 `(caller_type, caller_id, key)`——`caller_type` 取 `user` / `staff` / `open_api` / `system`，`caller_id` 分别是 `user_id` / 后台操作人 id / `AppKey` / 服务名；`scope` 只做授权，不进唯一键；请求摘要 + 响应快照 + 状态）。同一 key 的并发请求撞唯一约束时不报错，而是等待首个请求完成并返回同一份响应；首个请求失败则释放占位允许重试。

## Considered Options

- **都放 PG**：`preview_token` 属于高频写、短命、可丢的数据，放权威库要靠清理任务兜底，污染订单库。
- **都放 Redis**：幂等键丢失的后果是重复下单，是资损；不能把资损风险绑在可丢存储上。

## Consequences

- 两者丢失的代价不同，这是分开存的唯一理由：`preview_token` 丢了只是让用户重新试算，`idempotency_key` 丢了是资损。
- 支付回调的幂等**不走这套组件**：回调的幂等键是渠道给的 `transaction_id`，用唯一索引即可。
