# 04 API 规格

> **权威**：**接口定义只以 `api/<svc>/v1/*.proto` 为准**；生成物（`*.pb.go`、`*_http.pb.go`、`*.pb.validate.go`、`docs/openapi/openapi.yaml`、错误码、`clients/packages/types`）是客户端与服务的唯一契约。本文件声明接口层的**约定与边界**，**不含端点、字段、错误码清单**——清单由 proto 与生成物承载。

> **边界**：新增/修改端点写在 proto 里，不回写本文件；只有「改变约定」才改这里。

## 0.1 阅读与编号约定

- 规范用语 `MUST`/`MUST NOT`/`SHOULD`/`MAY`；条款编号 `API-<区>-<序号>`（`def` 定义 / `err` 错误 / `auth` 鉴权 / `idem` 幂等 / `page` 分页 / `ver` 版本 / `gen` 生成）。
- 改动任何 `MUST` 时必须同时改对应 ADR 与 `docs/agents/rules/contracts-and-clients.md`。

## 1. 定义与生成

- **API-def-01** `MUST`：接口先写 proto（`api/<svc>/v1/`），再生成服务端与客户端；`MUST NOT` 手写路由或手写 HTTP 结构体（ADR-0002）。
- **API-def-02** `MUST`：一个 `.proto` 对应一个服务的一个版本目录；文件按资源拆分（`order.proto`、`refund.proto`），`MUST NOT` 单文件放全服务端点。
- **API-def-03** `MUST`：HTTP 映射显式声明（`google.api.http`），路径 `/v1/<resource>`，动作型 RPC 用 `:verb` 后缀（如 `/v1/orders/{order_no}:cancel`）。
- **API-def-04** `MUST`：请求/响应消息不复用领域内部结构；字段命名与 `GLOSSARY.md` 对齐，`MUST NOT` 出现同义异名（`store_id` vs `shop_id`）。
- **API-gen-01** `MUST`：生成物入库，CI 跑 `make gen && git diff --exit-code`；生成失败的 proto 视为未提交。
- **API-gen-02** `MUST`：`buf.yaml` 负责 lint 与 breaking（against main），`buf.gen.yaml` 负责生成 Go/TS/validate/openapi；破坏性变更 CI 阻断（ADR-0002）。
- **API-gen-03** `MUST`：客户端类型只从 `clients/packages/types` 取，`MUST NOT` 各端手抄接口结构。

## 2. 错误码

- **API-err-01** `MUST`：错误码是每服务 `api/<svc>/v1/error_reason.proto` 里的 `ErrorReason` enum，由 `protoc-gen-go` 生成 Go 常量；调用点用 `errors.NotFound(v1.ErrorReason_X.String(), "文案")` 构造，`MUST NOT` 手写 reason 字符串或裸 `errors.New` 作为对外错误（ADR-0094）。
- **API-err-02** `MUST`：`reason` 是唯一业务身份（客户端按它分支），`code` 是 HTTP 状态（由错误构造函数决定），`message` 是用户可见文案（随服务发布）；`MUST NOT` 引入数字业务码或 `message_key`（ADR-0094）。
- **API-err-03** `MUST`：enum 值只增不改名、不复用编号；废弃值保留并注释 `deprecated`（ADR-0094）。
- **API-err-04** `MUST`：参数、鉴权、限流与内部错误用传输层 helper（`InvalidArgument`/`Unauthenticated`/`PermissionDenied`/`TooManyRequests`/`Internal`），只有业务规则拒绝进 `ErrorReason`，两者不混（ADR-0094）。
- **API-err-05** `MUST`：接入层原样透传下游的 `reason`/`code`/`message`，`MUST NOT` 翻译或改写；只有 BFF 自己做出的业务拒绝才用 `staff` 的 `ErrorReason`（ADR-0094）。

## 3. 鉴权与请求头

- **API-auth-01** `MUST`：用户侧令牌走 `Authorization: Bearer <opaque>`；后台 sidecar 走 `X-Scope`（签名 + 过期）与 `X-Request-Id`（ADR-0027、ADR-0041）。
- **API-auth-02** `MUST`：每个对外方法在 proto 注释里声明权限点（`perm: order.cancel`），漏声明默认拒绝；后台方法必须带 `scope` 参数（ADR-0073）。
- **API-auth-03** `MUST`：`X-Request-Id` 贯穿接入层→ 服务 → 日志 → outbox → 审计，缺失由入口生成，`MUST NOT` 丢弃。
- **API-auth-04** `MUST`：客户端版本门禁在接入层统一校验（`min_version.<client>`），低于下限返回固定错误码 + 升级引导（ADR-0043）。

## 4. 幂等与重试

- **API-idem-01** `MUST`：所有写接口接受 `idempotency_key`，服务端 PG 24h 去重（`(scope, key)` 唯一），重复请求返回首次结果（ADR-0008）。
- **API-idem-02** `MUST`：客户端只对「幂等键相同 + 明确可重试错误码」重试，最多 2 次；`MUST NOT` 对超时未知结果的请求换新幂等键重试（ADR-0028）。
- **API-idem-03** `MUST`：支付与退款类接口的超时上限 10s，其余 3s；超时返回可重试错误码而非挂起（ADR-0028）。

## 5. 分页、过滤与导出

- **API-page-01** `MUST`：列表用 keyset 分页（`page_token` + `page_size`），`page_size` 默认 20、上限 100；`MUST NOT` 提供深 `OFFSET`。
- **API-page-02** `MUST`：过滤参数白名单化（枚举/固定字段），`MUST NOT` 接受任意字段名排序或过滤（ADR-0022）。
- **API-page-03** `MUST`：导出 ≤5 万行同步流式，超过走异步任务 + 24h 签名链接（ADR-0031）。

## 6. 版本与兼容

- **API-ver-01** `MUST`：只有 `v1`；只增不破——加字段、加 RPC 允许，删字段、改类型、改语义禁止（ADR-0043）。
- **API-ver-02** `MUST`：废弃走「proto 标 `deprecated` + 保留 ≥1 个发布周期 + 以客户端版本下线数据为依据」再删（ADR-0043）。
- **API-ver-03** `MUST`：后端先行、前端滞后（expand 先上），`MUST NOT` 后端与客户端同窗口发布破坏性变更（ADR-0043）。

## 7. 与其它规格的边界

| 内容 | 归属 |
| --- | --- |
| 端点、字段、枚举、错误码 | `api/<svc>/v1/*.proto`（**唯一权威**）+ 生成物 |
| 鉴权与权限点语义 | `SEC-authz-01`–`SEC-authz-07`、`docs/admin-pages.md` |
| 数据库字段映射 | `03-data.md`（约定）与迁移 |
| 客户端展示与交互 | `05-fsd/`、issue |
| 契约测试与门禁 | `06-test.md` |

## 8. 条款索引

`API-def-01..04` · `API-gen-01..03` · `API-err-01..05` · `API-auth-01..04` · `API-idem-01..03` · `API-page-01..03` · `API-ver-01..03`。共 25 条。
