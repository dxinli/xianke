# 平台底座、身份与安全约束
会话、权限与数据范围、审批、工单、事件定时、审计、隐私与安全基线。
> 本文件是这类约束的**唯一正文**；`AGENTS.md` 只留路由。每条末尾的 ADR 链接指向决策原文，改约束先改 ADR 或同步改 ADR。

## 身份与会话

- `access_token` 是**不透明串**，会话（user/scope/device/过期）存 Redis，校验即一次 Redis 读；**不签 JWT**，撤销即时生效、不分发密钥。见 `docs/adr/0041-identity-and-sessions.md`。
- `access_token` 2 小时、`refresh_token` 30 天；refresh **单次使用并轮换**，按设备家族链记在 PG，旧 token 被重放即**撤销整个家族**并告警。
- 门店端与 C 端同一会话模型，`scope=staff` 且会话绑 `device_id`，换绑后旧会话立即失效；后台同样走这套会话。
- 退款审核、权限变更、配置发布、购物卡操作、查看完整手机号/地址、明文导出要求**重新输入密码二次确认**，不靠缩短会话 TTL。
- Redis 不可达时**拒绝**请求，不回退为「信任令牌」。

## 权限与数据范围

- 权限 = 角色 × 数据范围（城市/门店/品类交集，默认最小）。接入层从 `platform` 取权限上下文，以**签名 scope 头**下发；服务端校验签名与新鲜度（TTL 60s）后用。见 `docs/adr/0027-data-scope-propagation.md`。
- 数据范围**落在 Repo 签名**：所有后台查询第一个参数是 `scope`，sqlc 查询写 `store_id = ANY($n)` / `city_id = ANY($n)`；不传 scope 编译不过。**不用 PG RLS**。
- 绕过 Repo 直写 SQL 的地方（临时报表、异步导出）是越权缺口，必须 review；导出同样受 scope 约束。
- 服务间调用带 `caller_service` + 可选 scope（platform 签发短期 token）；**无用户上下文的调用只能访问内部/聚合接口，不能直接查单据表**。
- 缓存键必须含 scope 维度，跨 scope 复用视为泄漏。
- 权限变更 ≤ 1 分钟生效；权限上下文接口不可用时**拒绝**而不是放行。

## 角色与权限矩阵

- **八类作业角色**（代码枚举，不可自定义）：`ops`（运营：商品/活动/内容/券，不动资金不改状态）/ `cs_agent`（客服）/ `finance`（财务）/ `city_manager`（城市经理）/ `platform_admin`（管理员）/ `store_clerk`（店员）/ `store_manager`（店长）/ `rider`（骑手，只见本人配送单）。C 端四态（游客/登录/实名/会员）是**账号状态不是角色**；**区域是数据范围属性不是角色**，无「督导」「只读」角色（只读=权限点组合）。见 `docs/adr/0073-roles-and-permission-matrix.md`。
- **权限点是操作级**（`resource.action`）：清单与角色映射在 `platform` 代码里，`perm_def.id` 只增不改；每个对外方法在 proto 声明权限点、在接入层映射表登记，**校验由接入层中间件按 operation 集中执行**，`service`/`biz` 不判权限，漏声明 CI 失败（默认拒绝）。后台菜单由权限点反推。
- **角色模板 + 范围实例**：数据范围（城市/区域/门店/品类交集）在 `role_assignment` 按人绑定，默认最小可跨城；`expires_at` 到期由定时任务失效并写审计。
- **高敏操作声明允许角色集**（`sensitive_op`），默认单角色；不在集合里的角色接口与 OpenAPI 都不暴露。
- 授权只有 `platform_admin` 能做：二次确认 + 审计 + 通知，**禁止自授权**（提交与审批非同一人），变更 60s 内生效。
- **不引入 casbin 等策略引擎**：固定角色下动态策略价值为零、管不了行级范围、会成为第二份事实源。若将来出现自定义角色 + 按租户独立策略，再在 `platform` 内做集中判定，各服务只消费签发的快照。

## 审批与超时

- 审批统一在 `platform`：一张 `approval` 表（`biz_type`/`biz_no`/`level`/`approver_role`/`status`/`comment`/`sla_due_at`），业务表只存 `approval_id`；级次与角色由配置声明（改价 >5% 财务 + 城市经理；购物卡发行/注销双人复核；设备换绑店长审批）。见 `docs/adr/0044-approvals-and-timeouts.md`。
- 审批动作写 `approval_log` + 审计；同一业务单任一时刻只有一个进行中的审批。
- 超时由 PG 定时任务每分钟扫 `sla_due_at`，按配置执行（退款审核 24h 升级主管、48h 默认驳回；工单 SLA 超时升级），动作写审计并通知；禁止靠人工盯。

## 消息与工单

- 短信、订阅消息、站内信一律由 `platform` 统一发；业务服务只写 outbox 事件（`order.paid`、`refund.succeeded`、`picking.assigned`…），不直连网关/订阅消息 API。见 `docs/adr/0040-notifications-and-tickets.md`。
- 兜底按类别：关键类（支付成功、退款到账、派单、核销码、超时取消）订阅消息失败转短信；非关键只落站内信。
- 工单在 `platform`，由事件自动建单（异常订单、离线冲突、退款驳回满 3 次、SLA 超时），带 `source_type`/`source_id`/`sla_due_at`；SLA 用 PG 租约定时扫，超时升级到主管并写审计。

## 工单与补偿

- 工单必须带**类型枚举**（异常订单/离线冲突/配送异常/退款争议/系统告警/其他），每类声明必填字段与必带关联键；自由文本不能建单，正文只作补充。见 `docs/adr/0047-ticket-sla-and-compensation.md`。
- SLA 按「类型 × 优先级」两级定义响应与解决时限，默认值在代码、覆盖值在配置；到期前 1 小时预警，到期由 PG 租约定时升级并写 `ticket_log` + 审计。
- 升级固定两级（一线客服 → 主管 → 城市经理），级次与角色由配置声明；同单最多升两级，仍未处理进日报与城市经理看板。
- 补偿是**独立实体** `compensation`，与工单、退款都不复用；按金额分档审批（≤50 客服主管、≤200 城市经理、>200 财务），单人单日额度走配置；发放走幂等通道并写审计，**不改订单金额**。
- **工单不改订单/退款状态**：需要改单或退款时调用既有入口，工单只记录动作与结果；工单详情展示订单只读摘要。
- 客服默认 city 级只读、可操作范围按角色；跨城访问是一次性可审计授权，导出仍受 scope 约束。

## 事件、定时与告警

- 事件投递**至少一次**：消费端按 `event_id` 幂等，同聚合事件带 `aggregate_version`；发现版本跳跃时回查接口拉全量，不猜不补齐；超限进死信表可重放。见 `docs/adr/0013-at-least-once-events.md`。
- 定时任务用 **PG 租约**（`SKIP LOCKED` + `lease_until`）抢占执行，不引独立调度服务；任务必须幂等可重入；任务积压进告警。见 `docs/adr/0014-timers-with-pg-lease.md`。
- 告警三条黄金信号：核心链路（下单/支付回调/退款）、资金与库存不变量（对账差异、超卖、负库存、退款失败堆积）、作业堆积（outbox 滞后、定时任务超期、离线冲突）。每条告警必须带可执行动作。见 `docs/adr/0015-observability-and-alerting.md`。
- 只读合成探针每分钟探读接口与支付预检，**不产生真实订单**。
- PG 走托管 PITR + 每日全量 + 跨 AZ 主备，季度恢复演练；outbox 保留期 ≥ 备份窗口，恢复后重放对齐。见 `docs/adr/0016-backup-and-restore.md`。

## 审计与操作留痕

- 审计是**白名单式全覆盖**：状态迁移、金额与账本变动、权限与配置变更、敏感数据查看四类必写；纯读不写；审计由服务在**自己的业务事务里**写，不靠中间件事后补。见 `docs/adr/0069-audit-and-operation-trail.md`。
- 每服务一张 `audit_log`（append-only，`actor/scope/action/object_type/object_id/before/after/reason/request_id`），`platform` 另有 `audit_index` 汇总索引供跨服务按对象查；汇总表由 outbox 回填，**不做跨库写**。
- 不可篡改靠 **DB 权限**：`audit_log` 只授 `INSERT`，应用层不提供删改接口，每日校验「行数 = outbox 事件数」；**不做哈希链**。
- 查询只有三个入口（按对象 / 按操作人 / 按动作类型），只读 + scope 约束 + 默认脱敏 + 超 5 万行异步；保留 1 年，删除本身也写审计。
- 前端只记**提交成功的动作**（带幂等键与请求摘要），不记点击/停留；敏感页面额外记「查看详情」。

## 隐私与密钥

- 密钥只走环境变量/云 KMS，**不入库、不进日志、不进镜像**；读取只有 `conf` 一个入口，业务代码不得直接 `os.Getenv` 取密钥。见 `docs/adr/0061-store-peripherals-distribution-and-privacy.md`。
- 日志用 `pkg/log` 的**结构化字段白名单** + 脱敏钩子（手机号中间四位、身份证、详细地址、银行卡掩码）；字段必须先注册语义（`pii`/`secret`/`internal`），**未注册字段丢弃并计数告警**；CI 扫描 `log.` 字面量键名，未注册即失败。
- 注销归 `member`：停用 + 30 天冷静期（可撤销、可提前提醒）→ 期满发 `account.purge`，各服务按保留策略 `anonymize` 自己的 PII；**订单金额、账本、对账按法定留存保留**（收货人信息掩码）。
- 冷静期内不可下单、不可领券；注销与匿名化写审计，审计本身不含被删 PII。

## 安全基线

- 按 id 取/改单据必须过两道校验：**scope 覆盖**（签发 scope 是否含该单据的 `store_id`/`city_id`/`user_id`）与**归属**（C 端订单属当前用户、拣货任务属该门店），禁止只凭 id 直查；越界返回 **404 不 403** 并写审计，同账号短时大量归属 404 计探测告警（ADR-0064）。
- 输入四条：`service` 层前的服务器中间件用 protovalidate 校验（规则在 proto，`biz` 不信输入）；SQL 全参数化（CI 扫描拼接，排序/列名只走白名单）；富文本白名单 + 服务端清洗；上传只走预签名 + 回源校验，服务端不代理文件流量。
- 防重放：用户侧靠不透明令牌 + `idempotency_key`（PG 24h）；开放接口 `HMAC-SHA256(方法+路径+body 摘要+timestamp+nonce)`，timestamp 窗口 5 分钟、nonce Redis 10 分钟；回调走渠道验签。
- 敏感数据默认掩码（手机号中间四位、地址到街道、身份证/银行卡全掩）；看全量需重输密码 + 审计（`viewer_id`/对象/字段/原因）；导出默认脱敏，明文导出走审批 + 水印 + 24h 链接，客服只读视图无明文导出。
- 安全基线四件：CI 跑 `govulncheck` + `pnpm audit`（高危阻断、中危进 ISSUE）；镜像最小化 + 非 root + 只读根、不挂 docker socket/宿主目录；TLS + HSTS + CSP 白名单 + cookie `HttpOnly/Secure/SameSite`；密钥季度轮换（双密钥并存）走运维动作 + 审计。

## 实名认证

- `member.realname` 四态：待提交 / 审核中 / 通过 / 驳回（原因码：信息不一致 / 证件过期 / 重复绑定 / 风控拒绝）；驳回可重提，连续 3 次转工单。见 `docs/adr/0084-realname-verification.md`。
- 二要素校验走**端口** `IdentityProvider.Verify`（超时 3s、熔断、失败分类）；**第三方不可用时允许提交但进审核中，交易仍按未实名拦截**——拒绝优于放行，不做「先放行后补审」。
- 姓名与身份证号 **AES-GCM 密文 + SHA-256 哈希**；展示只给掩码；注销删密文、**保留哈希与状态**；看全量走二次确认 + 审计。
- 「产生交易」的写入口（下单/支付/购买月票/绑定购物卡/购买提货券/开票）在 `service` 层声明 `require_realname` 并拒绝；退款仅退到非原路账户时要求实名；停车缴费豁免，酒类另做年龄校验；浏览、加购、领券不受限。

## 支付密码

- 首发只做**设置/修改/找回**（6 位、`argon2id` 哈希 + salt、连错 5 次锁 30 分钟、短信重置后旧密码立即失效 + 审计）。见 `docs/adr/0085-payment-password.md`。
- **校验端点实现但不暴露**：`VerifyPayPassword` 只给购物卡线上支付（P1）用，开关 `feature.prepaid_card.pay_password` 默认关；不做生物识别自研、不做免密额度（渠道侧能力）。
- 审计与日志**不得出现密码任何形式**；锁定期间改密与找回仍可用。
