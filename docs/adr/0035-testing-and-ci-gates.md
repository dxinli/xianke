# 测试分层与 CI 门禁

单人 + AI 维护，测试预算必须花在「改坏了能被自动发现」的地方，而不是「模拟用户点一遍」。所以测试分三层，越往下越便宜、越往上越少：

- **`biz` 纯单元测试**：状态机全部 `(from,to)` 表驱动、`Price` 与分摊、守卫函数、状态转移前置条件。不连库、不起容器，`go test ./...` 秒级返回。
- **`data` 集成测试连真 PG**：`docker compose` 起 `postgres:17`，`make test-it`；每个测试包一个独立 database，先跑本服务 goose 迁移再跑用例。不用 mock 库——SQL 的正确性只能在真 PG 上验证（条件更新、唯一约束、生成列、分区）。
- **端到端只留 staging 冒烟**：核心链路约 10 条（试算→下单→支付回调→接单→拣货→核销/送达→退款→对账），在 staging 跑，不进每次 PR 的门禁。端到端最贵最脆，只用来证明「装配没断」，不用来证明「逻辑对」。

集成测试的数据隔离：每用例在事务内执行、结束回滚；需要真并发时序的用例（超卖、状态竞争、券预占）单独起库串行跑，不能靠事务隔离糊过去。

性能用 k6 守：三条链路（试算 / 下单 / 支付回调）打 staging 单机，门禁口径为「峰值 QPS × 1.2 下 P99 达标」（试算 300ms、下单 500ms、回调 1s）。结果写进 `docs/runbook.md` OP-scale 的扩容决策表，作为「单机扛全量峰值」这条假设的证据。

CI 门禁八项（按改动路径过滤，不跑全量）：`go build ./...` + `go vet`；`lint（golangci-lint + boundary + shellcheck）`；`go test ./... -race`；`make gen && git diff --exit-code`（生成物漂移）；`buf breaking --against '.git#branch=main'`（契约破坏）；镜像构建 + `docker compose config` 校验；前端各自 `typecheck` + `lint`；`make docs-check`（文档一致性）。

## Considered Options

- **只做端到端**：真实但慢、定位差，单人维护跑不动，失败信息也指不到具体函数。
- **testcontainers 起库**：自动化程度高，但 CI 要 docker socket，且与已有的 compose 设施重复；测试库用 compose 起一次、按包分库更省。
- **每用例 `TRUNCATE` 清库**：简单但慢，且容易漏清分区表与序列。
- **不做压测、上线看监控**：省事，但「单机必须扛全量峰值」这条假设永远没有被验证过。
- **CI 只跑 build**：快，但生成物漂移、proto 破坏、lint 全靠人眼。
