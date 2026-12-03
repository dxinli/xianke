# ADR-0094 错误模型：公开错误用 Kratos errors、根因用标准库

**对外错误是 Kratos `*errors.Error`（code/reason/message），根因是普通 Go 错误。** `reason` 是客户端分支的稳定身份，`code` 是 HTTP 状态，`message` 是随服务发布的中文用户文案。客户端会按它分支的业务 reason 登记在 `api/<svc>/v1/error_reason.proto` 的朴素 enum；参数、鉴权、限流、内部、依赖不可用等传输类 reason 可以是文件内错误守卫里的稳定字面量，不强制进 enum。接入层原样透传下游错误，不做归一改写。校验规则走 `buf.validate` CEL，由运行时 protovalidate 执行（ADR-0098）。

## 背景

Kratos v3 的错误模型是 `code` + `reason` + `message` + `metadata`：`*Error` 实现 `GRPCStatus()`，把 `reason`/`metadata` 放进 `google.rpc.ErrorInfo`，对端用 `FromError` 还原；`code` 直接取 HTTP 状态。官方 errors 文档明确分成两类：

- **公开错误**：用 Kratos `errors` helper 构造，`transport` 自动转换，gRPC/HTTP handler 不手工编码。
- **普通 Go 根因**：repository 与外部 client 的错误是实现细节；用 `stderrors.Is`/`stderrors.As` 判断，`WithCause` 保留根因，在 biz 或 service 边界稳定成公开错误。

本文是这条规则的唯一正文；其他文档只引用，不复制。

## 决定

1. **对外错误只用 Kratos errors**：用 `NotFound`/`BadRequest`/`Forbidden`/`Unauthorized`/`TooManyRequests`/`InternalServer`/`ServiceUnavailable`/`GatewayTimeout` 等 helper，或 helper 构造的文件内命名错误守卫。`MUST NOT` 把裸 `errors.New("...")`/`fmt.Errorf(...)` 直接作为对外错误返回。
2. **reason 来源按用途分**：
   - 客户端会按它分支的业务拒绝：登记在每服务 `error_reason.proto` 的 `ErrorReason` enum，调用点用 `v1.ErrorReason_X.String()`；enum 由 `protoc-gen-go` 生成，值只增不改名、不复用编号，废弃值保留并注释 `deprecated`。
   - 参数、鉴权、限流、内部、依赖不可用等传输类错误：可以是不进 enum 的稳定 reason 字面量，放在文件内错误守卫里，不要求生成。
3. **错误守卫跟着源文件走**：每个返回错误的源文件在本文件顶部定义自己的守卫（`var ErrX = errors.Xxx(...)`），文件内多处错误返回引用守卫，不在同一文件里把同一语义的错误散落成多处直接 helper 调用。守卫的 reason 可以是 enum 值或稳定字面量。启动配置/装配错误直接 `fmt.Errorf` 返回并终止进程，不参与跨层 `errors.Is`，不强制套守卫。
4. **判断错误**：公开契约用 Kratos `errors.Is/Code/Reason`；目标类型在编译期已知时用标准库 `errors.AsType` 提取错误（Kratos errors 包未代理 `AsType`，写 `stderrors.AsType[T](err)`），不用 `errors.As` + 预声明变量；普通 Go 根因（`pgx.ErrNoRows`、`context`、外部库 sentinel）用标准库 `errors.Is/As`。同一文件同时 import 两者时，Kratos errors 保持包名 `errors`，标准库取别名 `stderrors`。
5. **分类与 HTTP 码**：
   - 业务规则拒绝 → `ErrorReason` + 对应 helper。
   - 数据范围/归属失败 → 该服务的 `*_NOT_FOUND`（404），不返回 403、不泄露存在性；`403` 只表示角色缺少权限点，服务端另记 `authz_denied` 审计与计数（SEC-authz-04）。
   - 缺少权限点 → `Forbidden`（403）；未认证 → `Unauthorized`（401）。
   - 参数校验 → 框架 validate 中间件产出 `400 VALIDATOR`。
   - 限流 → `TooManyRequests`（429）。
   - 内部/未预期 → `InternalServer`（500）+ `WithCause`。
   - 依赖不可用/超时 → `ServiceUnavailable`（503）/`GatewayTimeout`（504）+ `WithCause`。
6. **分层职责**：
   - `biz`：定义并返回对外错误；业务拒绝用 `ErrorReason`；仓储/client 的未预期错误用 helper + `WithCause` 稳定，保留根因。
   - `data`：只把已知基础设施错误翻译成 biz 错误（如 `ErrStoreNotFound`）或原样上抛；`MUST NOT` 发明业务 reason。
   - `service`：只做协议转换，原样返回错误，不再分类。
   - 接入层中间件：参数校验、鉴权、限流等横切错误。
7. **接入层原样透传**：下游业务错误（带 reason 的 Kratos error）的 reason/code/message 不改写；BFF 自己做出的拒绝才用 `staff` 的 `ErrorReason`（同名字符串视为同一契约）。
8. **传输失败不归一**：下游 gRPC 传输失败（没有 `ErrorInfo`）经 `FromError` 得到 503/504/500 和空 reason，message 取 status 文本；这是 Kratos 的官方行为，接入层不额外映射。客户端按 `code` 判断可重试性（ADR-0096），按 `reason` 分支业务错误。
9. **message**：用户可见中文，随服务发布；不引入数字业务码、`message_key` 或错误文案表；内部细节只进 `WithCause`，不写进 message。
10. **不使用** `protoc-gen-go-errors`、`(errors.code)`、vendor 选项 proto、`--exclude-path`；`error_reason.proto` 保持朴素 enum，由 `protoc-gen-go` 生成。不设 reason 字面量 CI 守卫；reason 的稳定性靠 review、测试与 `buf breaking`。

## 后果

- 客户端按 `reason` + `code` 分支，直接展示 `message`；业务错误的 reason 稳定，传输失败的 reason 可能为空。
- 改错误文案 = 发版；`platform` 文案表只保留**非错误**文案（活动、通知模板、字典 label）。
- 不需要为每种依赖写错误归一中间件；DB、Redis、gRPC、HTTP 的错误都在 data/biz 边界按同一职责处理。
- 根因用标准库错误链保留，`WithCause`/`%w` 不丢失；同文件出现两种 errors 时标准库别名 `stderrors`，避免读错。
- 少一条工具链：不需要 `protoc-gen-go-errors`，也没有 vendor 选项 proto；校验不生成代码（ADR-0098）。

## 状态

Accepted。
