# 定时任务用 PG 租约抢占，不引调度服务

每个服务进程内起 ticker（每分钟）扫自己的 PG 任务表，用 `UPDATE ... SET lease_until = now() + interval '...' WHERE next_run_at <= now() RETURNING *` 配合 `SKIP LOCKED` 抢占待执行任务。任务必须幂等可重入；租约过期自动被别的进程回收；任务表记录 `next_run_at`、`lease_until`、`last_result`、重试次数。

## Considered Options

- **独立调度服务**（如 xxl-job、Temporal）：多一个可独立部署单元，单人维护成本与其带来的收益不成比例。
- **服务器 crontab / systemd timer**：两台机器会双跑；换机、重装即丢任务；且任务与业务数据不在同一事务视图里。
- **Kratos 自带定时能力**：框架只提供进程生命周期（`BeforeStart`/`AfterStop`）；**即使 v3 内置了 cron，那也只是「触发」，不是「互斥」**——互斥必须由共享存储承担，而我们已经有 PG。

## Consequences

- 任务最小粒度为 1 分钟；需要秒级精度的场景（支付查单兜底）改用「支付回调后主动查一次 + 每 15 秒短周期」的进程内循环，不入任务表。
- 所有定时任务都必须写成幂等；重复执行不得产生第二笔退款、第二条积分流水。
- 任务积压（`next_run_at` 落后超过阈值）是告警信号之一。
