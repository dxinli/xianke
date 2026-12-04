# 04 API 规格

> **权威**：**接口定义只以 `api/<svc>/v1/*.proto` 为准**；生成物（`*.pb.go`、`*_http.pb.go`、`docs/openapi/openapi.yaml`、错误码、`clients/packages/types`）是客户端与服务的唯一契约。本文件声明接口层的**约定与边界**，**不含端点、字段、错误码清单**——清单由 proto 与生成物承载。

> **边界**：新增/修改端点写在 proto 里，不回写本文件；只有「改变约定」才改这里。

## 0.1 阅读与编号约定

- 规范用语 `MUST`/`MUST NOT`/`SHOULD`/`MAY`；条款编号 `API-<区>-<序号>`（`def` 定义 / `gen` 生成 / `err` 错误 / `auth` 鉴权 / `idem` 幂等与重试 / `page` 分页与导出 / `lim` 限流 / `in` 服务间 / `cb` 回调 / `ver` 版本）。
- 改动任何 `MUST` 时必须同时改对应 ADR 与 `docs/agents/rules/contracts-and-clients.md`。

## 1. 定义与生成

- **API-def-01** `MUST`：接口先写 proto（`api/<svc>/v1/`），再生成服务端与客户端；`MUST NOT` 手写路由或手写 HTTP 结构体（ADR-0002）。
- **API-def-02** `MUST`：一个 `.proto` 只声明一个 `service`，且该 `service` 的全部方法都在同一个文件里（protoc 不允许 `service` 跨文件）；端点按资源拆分时拆成多个 `service`（如 `OrderService`、`RefundService`），`MUST NOT` 单文件承载全服务端点。纯枚举文件（如 `error_reason.proto`）不声明 `service`，不受此条约束。
- **API-def-03** `MUST`：HTTP 映射显式声明（`google.api.http`），路径 `/v1/<resource>`，动作型 RPC 用 `:verb` 后缀（如 `/v1/orders/{order_no}:cancel`）。
- **API-def-04** `MUST`：请求/响应消息不复用领域内部结构；字段命名与 `GLOSSARY.md` 对齐，`MUST NOT` 出现同义异名（`store_id` vs `shop_id`）。
- **API-gen-01** `MUST`：生成物入库，CI 跑 `make gen && git diff --exit-code`；生成失败的 proto 视为未提交。
- **API-gen-02** `MUST`：`buf.yaml` 负责 lint 与 breaking（against main）；生成分两个模板，每份用 `inputs` 限定输入、避免跨模块产物落错目录——`buf.gen.yaml`（只取 `api` 模块 → Go/gRPC/HTTP/TS，OpenAPI 插件用 `types` 只留 `staff.v1.**`、`storefront.v1.**`）、`buf.gen.config.yaml`（只取 `app` 模块 → 启动配置 `conf.pb.go`）；两份模板都由 `make gen` 编排执行（`gen.buf` 依次跑 `buf generate` 与 `buf generate --template buf.gen.config.yaml`）。校验不生成代码：proto 写 `buf.validate.field`（CEL），运行时由 protovalidate 执行（ADR-0098）。破坏性变更 CI 阻断（ADR-0002、ADR-0023）。
- **API-gen-03** `MUST`：客户端类型只从 `clients/packages/types` 取，`MUST NOT` 各端手抄接口结构。

## 2. 错误码

- **API-err-01** `MUST`：对外错误用 Kratos `errors` helper（`NotFound`/`BadRequest`/`Forbidden`/`Unauthorized`/`TooManyRequests`/`InternalServer`/`ServiceUnavailable`/`GatewayTimeout`）。客户端会分支的业务 reason 登记在 `api/<svc>/v1/error_reason.proto` 的 `ErrorReason` enum，由 `protoc-gen-go` 生成，调用点用 `.String()`；参数/鉴权/限流/内部等传输 reason 可以是文件内错误守卫的稳定字面量，不要求进 enum。`MUST NOT` 把裸 `errors.New`/`fmt.Errorf` 作为对外错误（ADR-0094）。枚举保持朴素 enum 即可，**不需要** `protoc-gen-go-errors`：Kratos v3 官方模板同样不配该插件（[errors 文档](https://go-kratos.dev/zh-cn/docs/component/errors/)）。
- **API-err-02** `MUST`：`reason` 是客户端分支的稳定身份，`code` 是 HTTP 状态，`message` 是用户可见中文文案（随服务发布）；`MUST NOT` 引入数字业务码或 `message_key`（ADR-0094）。传输失败（没有下游 `ErrorInfo`）的 `reason` 允许为空，客户端按 `code` 判断可重试性。
- **API-err-03** `MUST`：enum 值只增不改名、不复用编号；废弃值保留并注释 `deprecated`（ADR-0094）。
- **API-err-04** `MUST`：分类——业务规则拒绝用 `ErrorReason` + 对应 helper；数据范围/归属失败用该服务的 `*_NOT_FOUND`（404，不泄露存在性）；缺权限点用 `Forbidden`（403），未认证用 `Unauthorized`（401）；参数校验由 validate 中间件产出 `400 VALIDATOR`；限流用 `TooManyRequests`（429）；内部/未预期用 `InternalServer`（500）+ `WithCause`；依赖不可用/超时用 `ServiceUnavailable`/`GatewayTimeout`（503/504）+ `WithCause`（ADR-0094）。
- **API-err-05** `MUST`：接入层原样透传下游的 `reason`/`code`/`message`，`MUST NOT` 翻译、改写或归一；只有 BFF 自己做出的拒绝才用 `staff` 的 `ErrorReason`（ADR-0094）。下游传输失败保持框架给出的 503/504 + 空 reason。
- **API-err-06** `MUST`：错误按层收敛——`biz` 定义并返回对外错误，业务拒绝用 `ErrorReason`，仓储/client 的未预期错误用 helper + `WithCause` 稳定；`data` 只把已知基础设施错误翻译成 biz 错误或原样上抛，`MUST NOT` 发明业务 reason；`service` 只做协议转换并原样返回错误，不再分类；参数校验、鉴权、限流由接入层中间件处理。错误按源文件定义守卫（`var ErrX = errors.Xxx(...)`），同一语义不在文件内散落为多处直接调用；公开契约用 Kratos `errors.Is`；目标类型编译期已知时用 `stderrors.AsType[T](err)` 提取错误（Kratos errors 未代理 `AsType`，不用 `errors.As` + 预声明变量）；普通根因用标准库 `errors.Is/As`，同文件同时 import 时标准库别名 `stderrors`（ADR-0094）。

## 3. 鉴权与请求头

- **API-auth-01** `MUST`：用户侧令牌走 `Authorization: Bearer <opaque>`；后台请求由接入层（`staff` 部署单元，**不是独立 sidecar**）注入 `X-Scope`（签名 + 过期）与 `X-Request-Id`；`storefront` 与 `staff` 按调用方身份隔离，`MUST NOT` 互相代发（ADR-0002、ADR-0027）。
- **API-auth-02** `MUST`：每个对外方法在 proto 注释里声明权限点（`perm: order.cancel`），并在接入层的代码里按传输 operation 登记同一映射，两者不一致 CI 阻断；**校验由接入层中间件集中执行**，`service`/`biz` 不做权限判断；漏声明默认拒绝（ADR-0073）。公开端点（`/healthz`、回调、开放接口、S0 `ping`）必须显式声明 `perm: public` 或 `auth: signature` / `auth: appkey-hmac`，不得留空；其余漏声明默认拒绝。**数据范围 `MUST NOT` 出现在请求体或 query**：后台方法的数据范围只来自签名 `X-Scope`，服务端把它作为 Repo 的第一个参数（ADR-0027、`09-security.md` SEC-authz-03）。
- **API-auth-03** `MUST`：`X-Request-Id` 贯穿接入层 → 服务 → 日志 → outbox → 审计，缺失由入口生成，`MUST NOT` 丢弃（`09-security.md` SEC-audit-03）。
- **API-auth-04** `MUST`：客户端版本门禁在接入层统一校验（`min_version.<client>`），低于下限返回固定 `reason` + 升级引导（ADR-0043）。

## 4. 幂等与重试

- **API-idem-01** `MUST`：幂等按调用方分四类，`MUST NOT` 一刀切——①用户侧写接口：请求体带 `idempotency_key`，PG 24h 去重、`(caller_type='user', caller_id=user_id, key)` 唯一，重复返回首次成功结果；②后台/staff 写接口：同组件，`(caller_type='staff', caller_id=staff_id, key)` 唯一；③支付回调：不用本组件，靠渠道 `transaction_id` 唯一索引；④开放接口：用 `request_id`（ADR-0008、ADR-0055）。`scope` 只做授权，不进幂等键。
- **API-idem-02** `MUST`：调用方只对「同一个 `idempotency_key` + 可重试状态」重试，最多 2 次；可重试 = `429`/`5xx`（必须带 `Retry-After`），**带 `reason` 的 4xx 一律不可重试**；超时结果未知时 `MUST NOT` 换新幂等键重试（ADR-0008、ADR-0096）。
- **API-idem-03** `MUST`：入站截止时间由接入层强制——支付与退款类 10s、其余 3s；超时返回可重试错误（`504`/`503` + `Retry-After`）而非挂起（ADR-0096）。
- **API-idem-04** `MUST`：幂等快照只对成功响应落盘（状态 + 响应体 + `code`）；业务拒绝 `MUST NOT` 落快照并立即释放占位，后续请求重新执行；同键并发时等待首个请求完结、返回同一结果。`idempotency_key` 由客户端生成，≤64 字符 `[A-Za-z0-9_-]`，服务端只校验格式、不解释语义（ADR-0008）。
- **API-idem-05** `MUST`：后台/staff 写动作（退款审核、配置发布、授权、购物卡操作、运维动作）必须带 `idempotency_key`，按 `(staff_id, key)` 去重；运维动作复用注册表的幂等键，`MUST NOT` 以「人工点击一次」为幂等依据。

## 5. 分页、过滤与导出

- **API-page-01** `MUST`：列表用 keyset 分页（`page_token` + `page_size`），`page_size` 默认 20、上限 100；`MUST NOT` 提供深 `OFFSET`。
- **API-page-02** `MUST`：过滤参数白名单化（枚举/固定字段），排序字段与列名只走白名单（同 `pkg/querybuilder`），`MUST NOT` 接受任意字段名排序或过滤（ADR-0022）。
- **API-page-03** `MUST`：导出阈值取配置 `export.sync_max_rows`（默认 5 万），`MUST NOT` 写死；超过走异步导出任务（创建返回 `job_id`、完成发站内消息、下载用 **15 分钟**签名链接直连对象存储，服务端不代理文件流量）；导出受 `scope` 约束并写审计；明文导出另需 `export_plain` 审批，CSV 每行末列 `__watermark`（`<export_id>:<staff_id>:<unix_ts>`）且首行带同信息注释（ADR-0031、`09-security.md` SEC-in-04 / SEC-in-08）。
- **API-page-04** `MUST`：批量写统一返回 `200` + `results[]`，每项含 `index`、`ok`、`reason`（失败时）与 `data`（成功时）；部分成功不整体回滚，客户端按项重试；单次批量 ≤200 条，逐项按 `(batch_id, index)` 幂等。
- **API-page-05** `MUST`：文件上传走三步——申请预签名（校验类型/大小/用途）→ 客户端直传对象存储 → `commit` 登记元数据；服务端不代理文件流；`commit` 按 `upload_id` 幂等，未 `commit` 的临时对象 24h 清理。

## 6. 限流

- **API-lim-01** `MUST`：超限返回 `429` + `Retry-After` + `reason`（`RATE_LIMITED` 或 `QUOTA_EXHAUSTED`），`MUST NOT` 用 5xx 或自定义数字码；分层与维度见 `02-nfr.md` NFR-lim-01..03（ADR-0030）。

## 7. 服务间与回调

- **API-in-01** `MUST`：服务间只走 gRPC，服务层 `MUST NOT` 暴露 HTTP；`google.api.http` 只出现在接入层 proto，公开 openapi 只由接入层生成（`buf.gen.yaml` 的 OpenAPI 插件按 `types` 白名单）。gRPC metadata 带 `caller_service`，白名单在 `platform` 声明；无用户上下文的调用只能访问内部/聚合接口，`MUST NOT` 直查单据表（ADR-0002、ADR-0073）。
  - **S0 例外**：`/v1/<svc>/ping` 是骨架期占位，`07-plan.md` 的 S0 验收以它验证 proto → wire → service → sqlc → PG；它带 `google.api.http` 但不进公开文档，S1 收口时删除服务层 HTTP 注册。
- **API-cb-01** `MUST`：第三方回调走 `/callback/<channel>`（或接入层专用的未鉴权路由），`MUST NOT` 校验用户令牌，改为验签 + 渠道 `transaction_id` 唯一索引防重，`MUST NOT` 进入 `idempotency_key` 组件；回调入口有独立限流档（ADR-0008、ADR-0028、ADR-0030）。

## 8. 版本与兼容

- **API-ver-01** `MUST`：只有 `v1`；只增不破——加字段、加 RPC 允许，删字段、改类型、改语义禁止；客户端 `MUST` 容忍未知字段（新增字段不得导致解析失败），`int64` 在 JSON 中为字符串（ADR-0002、ADR-0043）。
- **API-ver-02** `MUST`：废弃走「proto 标 `deprecated` + 保留 ≥1 个发布周期 + 以客户端版本下线数据为依据」再删（ADR-0043）。
- **API-ver-03** `MUST`：后端先行、前端滞后（expand 先上），`MUST NOT` 后端与客户端同窗口发布破坏性变更（ADR-0043）。

## 9. 与其它规格的边界

| 内容 | 归属 |
| --- | --- |
| 端点、字段、枚举、错误码 | `api/<svc>/v1/*.proto`（**唯一权威**）+ 生成物 |
| 错误模型与 HTTP 语义 | 本文 §2、ADR-0094（`code`/`reason`/`message`/`metadata`） |
| 错误文案与非错误文案 | 错误 `message` 随服务发布；非错误文案走 `platform` 文案表（ADR-0034） |
| 鉴权与权限点语义 | `SEC-authz-01`–`SEC-authz-07`、`docs/admin-pages.md` |
| 开放接口 `/open/v1` | `docs/agents/rules/contracts-and-clients.md`、ADR-0055 |
| 数据库字段映射 | `03-data.md`（约定）与迁移 |
| 客户端展示与交互 | `05-fsd/`、issue |
| 契约测试与门禁 | `06-test.md` |
| 攻击面清单 | 随端点权威（proto）在变更单里维护，不在本文复制端点 |

## 10. 条款索引

`API-def-01..04` · `API-gen-01..03` · `API-err-01..06` · `API-auth-01..04` · `API-idem-01..05` · `API-page-01..05` · `API-lim-01` · `API-in-01` · `API-cb-01` · `API-ver-01..03`。共 33 条。
