# 09 安全设计规格

> **权威**：本文是安全策略与审计要求的**当前事实**（`SEC-*` 条款）；依据与取舍在 ADR-0064（安全基线）、ADR-0069（审计）、ADR-0041（身份）、ADR-0073（权限）。与 ADR 冲突时以本文为准并回头改 ADR。

> **边界**：本文件是**安全策略与审计要求**的系统级规格，跨服务生效。字段级校验规则在 `.proto`/迁移；权限点与后台页面的对应关系在 `docs/admin-pages.md`；具体告警阈值在 `docs/runbook.md` 与 [`docs/agents/rules/test.md`](../agents/rules/test.md)。单个功能的鉴权细节写进该功能的 issue，不回写本文。

本规格的目标不是「列一遍安全措施」，而是**让安全不依赖记忆**：每条要求都落在机器能检查的位置（编译期、CI、默认值、DB 权限），因为单人 + AI 维护的系统里最危险的不是想不到，而是想到了却在某次改动里绕过去了（ADR-0064）。

## 0.1 阅读与编号约定

- 规范用语：`MUST`（必须）/ `MUST NOT`（禁止）/ `SHOULD`（应当，偏离需在 ADR 记理由）/ `MAY`（可选）。不带这些词的是说明。
- 条款编号 `SEC-<区>-<序号>`，区 = `id` 身份 / `authz` 授权 / `in` 输入输出 / `money` 资金 / `data` 数据分级 / `audit` 审计 / `ops` 平台运维 / `det` 检测响应。编号只增不复用。
- 变更本文件的任何 `MUST` 必须同时改对应 ADR 与 `docs/agents/rules/platform-and-identity.md`。

## 1. 资产与威胁模型

**SEC-ctx-01** `MUST`：以下六类资产纳入设计评审，新增功能若触及任一类别，必须在 issue 的 Implementation Decisions 里写清「谁可以访问、怎么留痕」：

| 资产 | 位置 | 失效后果 |
| --- | --- | --- |
| 资金（支付/退款/补偿/购物卡/积分） | `trade`、`member` 账本 | 资损，不可自动修复 |
| 库存与时段 | `trade`、`catalog` | 超卖，赔付与口碑 |
| 个人数据（手机号、地址、身份证影像、支付凭证） | `member`、`platform` | 合规与诈骗 |
| 凭证（令牌、会话、支付密码、密钥、AppKey） | Redis、env/KMS | 账户接管 |
| 后台权限（角色、范围、审批权） | `platform` | 内部越权与舞弊 |
| 可用性（下单链路、支付回调） | 全链路 | 收入中断 |

**SEC-ctx-02** `MUST NOT`：不做「只靠人记得」的控制。任何安全要求必须至少满足一条：编译期强制（如 scope 进 Repo 签名，ADR-0027）、CI 可检（如 SQL 拼接扫描、敏感动作调用点扫描）、默认安全值（如掩码默认开）、DB 权限兜底（如 `audit_log` 只授 `INSERT`，ADR-0069）。

**SEC-ctx-03** `SHOULD NOT`：不引入 WAF/网关级业务鉴权替代应用内校验——网关不理解 `store_id`、订单归属与券预占，只能做 IP/频率类粗粒度拦截（ADR-0030）。

## 2. 身份与会话

- **SEC-id-01** `MUST`：用户侧只发**不透明令牌**（随机串），JWT 自包含声明一律不用；令牌与 `user_id`/端/设备在 Redis 映射，服务端可即时吊销（ADR-0041）。
- **SEC-id-02** `MUST`：access 短（≤2 小时）、refresh 长（≤30 天）且**一次性轮换**；refresh 重放即判定家族泄露，整族作废并要求重新登录（ADR-0041）。
- **SEC-id-03** `MUST`：敏感操作（改手机号、改支付密码、查看完整手机号/地址、明文导出、超管授权、退款审核、权限变更、配置发布、购物卡操作）前必须**二次确认**（重输密码或短信验证码），并写审计 `*.view_sensitive` / `*.grant`（ADR-0041、ADR-0064）。
- **SEC-id-04** `MUST`：支付密码 6 位数字、只存 `argon2id` 哈希；连续错误 5 次锁 30 分钟，锁定事件进审计（ADR-0085）。
- **SEC-id-05** `MUST`：实名状态四态（待提交/审核中/通过/驳回），未通过时**拦截**下单、支付、购买月票、绑定购物卡、购买提货券、开票；退款仅退到非原路账户时拦截；停车缴费豁免，酒类另做年龄校验；身份证号密文存储 + 哈希列用于查重，影像进敏感桶（ADR-0084）。
- **SEC-id-06** `MUST`：令牌不进 URL、不进日志、不进错误响应；日志字段必须先在注册表登记语义，未登记字段丢弃并告警（ADR-0061）。

## 3. 授权与数据范围

- **SEC-authz-01** `MUST`：授权模型固定八角色 + 操作级权限点 + 角色模板 × 范围实例；`MUST NOT` 支持自定义角色（ADR-0073）。
- **SEC-authz-02** `MUST`：每个对外方法必须声明权限点，**漏声明 = 默认拒绝**；公开端点（`/healthz`、回调、开放接口、S0 `ping`）显式声明 `perm: public` 或 `auth: signature` / `auth: appkey-hmac`；权限点在 `platform` 集中定义、只增不删（ADR-0073）。
- **SEC-authz-03** `MUST`：后台每次查询/写入的第一个参数是 `scope`（含 `store_ids`/`city_ids`/`user_id`/权限位图），由 `platform` 签发并签名；服务端校验签名与过期（快照 ≤60s，过期拒绝），`MUST NOT` 信任客户端自报（ADR-0027、ADR-0042）。
- **SEC-authz-04** `MUST`：按 id 取/改单据的接口过两道校验——scope 覆盖 + **归属校验**（用户↔订单、门店↔拣货任务、订单↔退款单）；跨 scope 或跨归属一律返回 **404**，`MUST NOT` 返回 403（不泄露存在性），并记审计 + 计数告警（同一账号 5 分钟内 ≥20 次归属失败进 P1，ADR-0064）。
- **SEC-authz-05** `MUST`：授权只有 `platform_admin` 可做，且**禁止自授权**（不能给自己加角色或扩范围）；授权变更即时生效并写审计（ADR-0073）。
- **SEC-authz-06** `MUST NOT`：不用 RLS 代替应用层 scope——行级策略难测试、迁移期易漏；scope 强制在 Repo 签名上，漏传编译不过（ADR-0027）。
- **SEC-authz-07** `MUST`：客服默认只有 `city` 只读；跨城访问需一次性授权（带 `expires_at` 与理由），每次跨城访问写审计（ADR-0047、ADR-0069）。

## 4. 输入、输出与文件

- **SEC-in-01** `MUST`：所有入参在服务器中间件过 protovalidate（规则在 proto 的 `buf.validate` CEL，长度/范围/枚举/必填）；`biz` 不假设输入可信（ADR-0064、ADR-0098）。
- **SEC-in-02** `MUST`：SQL 全参数化（sqlc 生成与手写 pgx 均 `$n`）；`MUST NOT` 字符串拼 SQL；排序字段与列名只走白名单 `querybuilder`；CI 扫拼接模式（ADR-0022、ADR-0064）。
- **SEC-in-03** `MUST`：富文本按白名单标签服务端清洗后存储，前端按结构化节点渲染，`MUST NOT` 直接 `v-html`/`innerHTML`（ADR-0052、ADR-0064）。
- **SEC-in-04** `MUST`：上传只走预签名直传 + 回源校验（类型/大小/尺寸/可选摘要）；服务端**永不代理文件流量**；敏感影像独立桶、独立凭证（ADR-0031、ADR-0061）。
- **SEC-in-05** `MUST`：开放接口 `AppKey + HMAC-SHA256(方法+路径+body 摘要+timestamp+nonce)`；timestamp 窗口 **5 分钟**，nonce 在 Redis 去重 **10 分钟**；过期或重放返回统一错误码并计数（ADR-0055、ADR-0064）。
- **SEC-in-06** `MUST`：写接口靠 `idempotency_key`（PG 24h、`(caller_type, caller_id, key)` 唯一；用户侧 `caller_type=user`、后台 `caller_type=staff`）防重复提交；开放接口用 `request_id`、支付回调用渠道 `transaction_id`，不混用；`MUST NOT` 让客户端实现时间戳签名（ADR-0041 的不透明令牌已覆盖伪造风险，ADR-0008、ADR-0055、ADR-0064）。
- **SEC-in-07** `MUST`：手机号、详细地址、身份证、银行卡默认**掩码**（手机号中间四位、地址到街道、证件全掩）；掩码规则集中一处，`MUST NOT` 各 handler 自行实现（ADR-0064）。
- **SEC-in-08** `MUST`：明文导出是审批动作（`approval.biz_type=export_plain`）：单独审批 + 水印 + **15 分钟**签名链接 + 下载写审计；客服只读视图不提供明文导出（ADR-0031、ADR-0064）。

## 5. 资金与交易完整性

- **SEC-money-01** `MUST`：金额一律 `bigint` 分；`MUST NOT` 浮点参与任何金额运算（ADR-0006）。
- **SEC-money-02** `MUST`：账本 append-only，余额是物化值；每日断言「账本求和 = 余额列 = Σ 批次剩余」，不一致进 P1（ADR-0011）。
- **SEC-money-03** `MUST`：支付回调必须验签，验签失败拒绝且不落成功状态；渠道状态未知一律置 `pending_confirm`，由查单补偿推进，`MUST NOT` 按「无回调=失败」处理（ADR-0068）。
- **SEC-money-04** `MUST`：支付单以渠道 `transaction_id` 唯一索引幂等；同一订单同时只有一张 `active_payment_id`，新支付单创建前先 close 旧单（ADR-0038）。
- **SEC-money-05** `MUST`：退款与补偿按额度分档审批（≤50 主管 / ≤200 城市经理 / >200 财务），审批单与资金动作分离，审批通过才可执行（ADR-0047）。
- **SEC-money-06** `MUST`：生产环境禁止直接 SQL 改业务数据；人工干预只走注册过的**运维动作目录**（幂等键 + 二次确认 + 审计 + 事后核对），`MUST NOT` 提供「万能改数脚本」（ADR-0058）。
- **SEC-money-07** `MUST`：金额恒等式在服务端算（如停车「入场+计费−抵扣−实付=0」），任一不成立拒绝提交并告警（ADR-0083）。

## 6. 数据分级、加密与保留

- **SEC-data-01** `MUST`：数据分级四档——`公开`（商品/门店）/ `内部`（订单明细、库存）/ `敏感`（手机号、地址）/ `高敏`（身份证影像、支付凭证、银行卡）。分级决定掩码、审计与保留期。
- **SEC-data-02** `MUST`：高敏字段落库必须密文（应用层加密，密钥来自 env/KMS）+ 需要查重的加哈希列；`MUST NOT` 明文存身份证影像路径或支付凭证。
- **SEC-data-03** `MUST`：保留期、归档条件与删除/匿名化动作以 [`docs/agents/rules/data.md`](../agents/rules/data.md) 的 `DATA-keep-01`–`DATA-keep-05` 为准；删除写系统审计 `audit.purge`，匿名化写 `audit.anonymize`。
- **SEC-data-04** `MUST`：备份加密、恢复演练季度一次；`MUST NOT` 把生产备份恢复到非隔离环境（ADR-0016）。
- **SEC-data-05** `MUST`：跨服务只传**必要字段**，PII 不出所属服务边界（如 `trade` 只存收货地址快照，不存身份证）。

## 7. 审计要求

**SEC-audit-01** `MUST`：以下四类动作**必须**写审计——状态迁移（含审批决策）、金额与账本变动、权限与配置变更（含灰度、密钥开关）、敏感数据查看（明文导出/全量手机号/跨城）。纯读列表不写。

**SEC-audit-02** `MUST`：审计在**业务同事务**内写（失败一起回滚），通过 `pkg/audit.Record(ctx, tx, entry)`；签名不提供「无事务」调用方式，`MUST NOT` 用中间件事后补日志（ADR-0069）。

**SEC-audit-03** `MUST`：每服务一张 `audit_log`（append-only、无外键），字段固定：

| 字段 | 含义 |
| --- | --- |
| `id` / `created_at` | 主键与时间 |
| `actor` | `user_id` 或 `system` |
| `scope` | 操作时的数据范围快照 |
| `action` | `verb.resource`（如 `order.cancel`、`refund.approve`） |
| `object_type` / `object_id` | 目标对象 |
| `before` / `after` | 仅变更字段（JSONB），查询时按字段语义掩码 |
| `reason` | 人工动作的理由（强制） |
| `request_id` | 串联日志与链路 |

**SEC-audit-04** `MUST`：`<svc>_app` 角色对 `audit_log` 只有 `INSERT`/`SELECT`，`MUST NOT` 有 `UPDATE`/`DELETE`；应用层不提供删改接口。防篡改靠 DB 权限，**不做哈希链**（ADR-0069）。

**SEC-audit-05** `MUST`：`platform` 维护 `audit_index`（`service`/`object_type`/`object_id`/`audit_id`/`created_at`），由各服务 outbox 事件回填，`MUST NOT` 跨库写；索引可重建，不作为事实源（ADR-0069）。

**SEC-audit-06** `MUST`：每日校验「各服务当日 `audit_log` 行数 = outbox `audit.recorded` 事件数」，不一致进日报 + P1 告警（ADR-0069）。

**SEC-audit-07** `MUST`：查询只有三个固定入口——按对象时间线、按操作人时间线、按动作类型 + 时间范围；全部只读、受 scope 约束、导出默认脱敏、超 5 万行走异步任务（ADR-0031、ADR-0069）。

**SEC-audit-08** `MUST`：前端只记**提交成功**的动作（不记点击/停留/滚动）；敏感页面（退款审核、权限变更、购物卡操作）额外记一条「查看详情」事件，用于回答「谁看过这条数据」（ADR-0069）。

**SEC-audit-09** `MUST`：审计保留期与删除/匿名化动作按 [`docs/agents/rules/data.md`](../agents/rules/data.md) 的 `DATA-keep-01` 与 `DATA-keep-03` 执行，分别写 `audit.purge` / `audit.anonymize`。

## 8. 平台、运维与供应链

- **SEC-ops-01** `MUST`：CI 跑 `govulncheck` + 前端 `pnpm audit`；高危阻断、中危进 issue；高危修复窗口 7 天，逾期升 P1（ADR-0064）。
- **SEC-ops-02** `MUST`：镜像最小化 + 非 root + 只读根文件系统；容器 `MUST NOT` 挂 docker socket 或宿主目录（ADR-0064）。
- **SEC-ops-03** `MUST`：全站 TLS（nginx 终结）+ HSTS + CSP 白名单；cookie `HttpOnly`/`Secure`/`SameSite=Lax`（ADR-0064）。
- **SEC-ops-04** `MUST`：密钥（支付、AppKey、DB 口令、对象存储）只从 env/KMS 读，`MUST NOT` 进代码或镜像；季度轮换，轮换期内双密钥并存，走运维动作目录 + 审计（ADR-0058、ADR-0064）。
- **SEC-ops-05** `MUST`：日志字段必须先注册语义（含是否 PII），未注册字段丢弃并告警；`pkg/log` 脱敏钩子复用同一份注册表（ADR-0061）。
- **SEC-ops-06** `MUST`：依赖开关 `dep.<name>.enabled` 变更写审计；外部依赖新增必须同时补 `ARCH-deg-01` 的降级表、`docs/runbook.md` 的 OP-deg 与开关说明（ADR-0028）。
- **SEC-ops-07** `MUST`：数据库角色分离——迁移用 `owner`、应用用 `<svc>_app`（无 DDL 权）、审计只 `INSERT`/`SELECT`；`MUST NOT` 应用用 owner 连接（ADR-0024、ADR-0069）。

## 9. 检测、响应与演练

- **SEC-det-01** `MUST`：以下事件必须产生告警——越权 404 聚集、审计行数与事件数不一致、账本断言失败、支付回调验签失败率突增、密钥/权限变更、开放接口重放计数、`pending_confirm` 超阈值（ADR-0064、ADR-0068、ADR-0069）。
- **SEC-det-02** `MUST`：安全事件按事故分级处理（P0/P1/P2），响应流程与通知渠道见 `docs/runbook.md` 与 `docs/incidents/README.md`（ADR-0058）。
- **SEC-det-03** `MUST`：季度演练至少覆盖一次「凭证泄露处置」（吊销令牌族 + 轮换密钥 + 审计回溯）与一次「越权探测」响应（ADR-0058）。
- **SEC-det-04** `SHOULD`：留存攻击面清单（对外端点 × 鉴权方式 × 限流档），随 API 变更更新；端点以 `api/<svc>/v1/*.proto` 为唯一权威，清单在 API 变更单里维护，不在规格复制端点。

## 10. 与其它规格的边界

| 内容 | 归属 |
| --- | --- |
| 字段级校验规则、枚举、必填 | `.proto` + 迁移（[`docs/agents/rules/api.md`](../agents/rules/api.md)、[`docs/agents/rules/data.md`](../agents/rules/data.md) 只索引） |
| 权限点 ↔ 后台页面 ↔ RPC 的对应 | `docs/admin-pages.md`（验收清单） |
| 容量、SLO、限流阈值、告警阈值 | `02-nfr.md`、`docs/runbook.md` |
| 测试如何验证本文件条款 | [`docs/agents/rules/test.md`](../agents/rules/test.md)（每条 `SEC-*` 至少一条测试或 CI 检查） |
| 架构级鉴权拓扑与信任边界 | `ARCH-sec-01`–`ARCH-sec-04` |

## 11. 条款索引

`SEC-ctx-01..03` · `SEC-id-01..06` · `SEC-authz-01..07` · `SEC-in-01..08` · `SEC-money-01..07` · `SEC-data-01..05` · `SEC-audit-01..09` · `SEC-ops-01..07` · `SEC-det-01..04`。共 56 条。

**待决（进入 `02-nfr.md` 或 issue 时定）**：告警具体阈值（404 聚集窗口与次数、`pending_confirm` 阈值）、密钥轮换的自动化程度（手工 runbook vs 脚本）、日志保留期与 Loki 容量的关系。
