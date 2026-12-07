# 系统级规格（docs/spec）

规格分两层，按**生命周期**切，不按篇幅切：

- **系统级**（本目录）：定义架构约束与横切约定，**永不“做完”**，被所有工作反复引用。放仓库，能 diff、能进 CI 校验。
- **epic / feature 级**：描述一个具体行为或一刀切片，**做完即关闭**。走 issue（`to-spec` 产出，`to-tickets` 拆），不落本目录。

一句话规则：**会关闭的进 issue，不会关闭的进这里。**

## 每个文件写什么、不写什么

每份规格的开头都是同一形态：`> **权威**` 说清它为什么是当前事实、冲突时以谁为准；`> **边界**` 说清它不写什么、那些去哪找。下表是汇总。

| 文件 | 写什么 | 不写什么（去哪找） |
| --- | --- | --- |
| [`01-architecture.md`](./01-architecture.md) | 服务划分与职责、数据权威归属、关键链路的顺序与事务边界、降级原则、演进缝与触发条件 | 单功能字段与页面（issue）；表结构与接口字段（迁移 / proto）；降级动作与阈值（`runbook.md`） |
| [`02-nfr.md`](./02-nfr.md) | 指标基线：容量、P99、SLO、RTO/RPO、保留期索引、限流档位——**目标值 + 测量方法 + 越界后果** | 架构结论（`01`）；单功能性能断言（issue） |
| [`03-data.md`](./03-data.md) | **权威声明**（迁移是唯一 schema 源）+ 数据权威与规格边界 | 数据模型规则（`docs/agents/rules/data.md`）；任何表 / 字段 / 索引清单（权威在 `app/service/<svc>/migrations/`） |
| [`05-fsd/`](./05-fsd/) | 端划分与导航、设计语言与组件基线、状态/空态/错误态通则、埋点与文案键规则 | 单页面交互与视觉稿（issue / 设计稿） |
| [`07-plan.md`](./07-plan.md) | S0–S5 切片、依赖顺序、每片 DoD、规格条款到切片的映射 | 片内 ticket 拆分（issue） |
| [`08-rtm.md`](./08-rtm.md) | `REQ-*` 编号的**唯一注册处**、需求→切片→条款→测试的追溯矩阵、状态定义；全仓引用需求只许用 `REQ` 编号 | 需求原文（`docs/需求文档.md`）、条款正文（`docs/spec/`、`docs/agents/rules/`） |
| [`09-security.md`](./09-security.md) | 安全策略与审计要求：身份、授权与范围、输入输出、资金完整性、数据分级、审计四类必审计与字段、运维、检测演练 | 字段级校验（proto / 迁移）；权限点与页面映射（`admin-pages.md`）；告警阈值（`02` / `runbook.md`） |
| [`10-config.md`](./10-config.md) | 两类配置的边界、schema 形状与生成、版本/发布/回滚、gRPC 版本轮询、快照失败行为、作用域与灰度 | 表结构与字段（`platform` 迁移）；键目录（`runbook.md`）；页面与权限点（`admin-pages.md`）；操作步骤（`runbook.md`） |

状态：`01` `02` `03` `05`（`05-fsd/README.md`）`07` `08` `09` `10` 已写；`04` 已删除，API 契约与约束见 [`docs/agents/rules/api.md`](../agents/rules/api.md)；`06` 已删除，测试与 CI 约束见 [`docs/agents/rules/test.md`](../agents/rules/test.md)；数据模型规则见 [`docs/agents/rules/data.md`](../agents/rules/data.md)。`08` 的模块级映射已建，逐条展开随各切片开工补齐。

## 三条权威原则

- **与 ADR 的关系**：ADR 是理由库，规格是当前事实。冲突时改规格并回头改 ADR（`docs/agents/domain.md`），为什么这样定、否决了什么在 [`docs/adr/`](../adr/)，spec 只引编号。
