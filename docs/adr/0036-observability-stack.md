# 观测栈形态：自建一套，与业务隔离

观测栈自己跑：Prometheus + Grafana + Loki + Alertmanager，用**独立的 compose project** 跑在其中一台主机上（不在业务 compose 里），限制资源、独立网络，业务容器只暴露 `/metrics` 并把日志打成 JSON 到 stdout 由 Promtail 采集。

选择自建而不是云托管 APM/日志，理由是三点：① 数据库与 MQ 已托管，应用与观测自己跑，口径一致，排障时知道每一层是谁的；② 按量计费的日志/APM 在峰值日（单城 10 倍流量）账单不可预期；③ 指标与日志留在自己的网络里，PII 脱敏规则由我们在采集端控制，不用为「数据出境」再做一次合规审查。

代价：升级、磁盘水位、Grafana 面板维护都归自己。因此只采三条黄金信号需要的东西（见 `docs/adr/0015-observability-and-alerting.md`），不做全量 tracing 采样——链路追踪只在 staging 开，生产按 1% 采样，避免 Loki/Tempo 变成第二套数据库。

告警路由按级别走不同通道：P0 短信、P1 IM webhook（飞书/钉钉）、P2 日报；每条告警必须带可执行动作。

## Considered Options

- **云托管 APM/日志服务**：少运维，但按量计费、数据出境要审，且与「库和 MQ 托管、应用自己跑」的口径不一致。
- **只上 Prometheus + Grafana，不做日志聚合**：省一台服务，但排查支付回调与离线冲突时只能上机器 `docker logs`，多人/多机不可用。
- **生产全量 tracing**：信息最全，但存储成本与采样链路复杂度对单人运维不划算；改为生产 1% 采样、staging 全开。
- **把观测容器塞进业务 compose**：少一个 project，但观测故障会拖垮业务调度，且资源限额互相污染。
