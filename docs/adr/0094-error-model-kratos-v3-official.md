# ADR-0094 错误模型：回到 Kratos v3 官方形态，reason 是唯一业务身份

**每个服务一个朴素的 `error_reason.proto`**：`ErrorReason` 只是普通 enum（无 import、无选项、无 vendor），由 `protoc-gen-go` 生成 Go 常量；调用点用 `errors.NotFound(v1.ErrorReason_STORE_NOT_FOUND.String(), "门店不存在")` 构造。`reason` 是客户端分支的唯一业务身份，`code` 是 HTTP 状态，`message` 是用户可见文案（随服务发布）。删除 `protoc-gen-go-errors`、`(errors.code)`、`api/errors/errors.proto`、为 vendor 文件服务的 `--exclude-path`、数字业务码与 `message_key`；校验规则走 `buf.validate` CEL，由运行时 protovalidate 执行，与错误模型无关（ADR-0098）。

## 背景

Kratos v3 已把错误模型轻量化：`errors` 包提供 `NotFound`/`BadRequest`/`New`/`WithCause` 等 helper，`code` 直接取 HTTP 状态；官方 layout（`go-kratos/kratos-layout`）的错误码就是一个普通 enum：

```proto
// api/todo/v1/error_reason.proto
enum ErrorReason {
  TODO_UNSPECIFIED = 0;
  TODO_NOT_FOUND = 1;
  TODO_INVALID_ARGUMENT = 2;
}
```

本项目在 ADR-0023 / ADR-0034 里按 v2 的写法选了 `protoc-gen-go-errors`，并为此引入了 vendor 的选项 proto、`(errors.code)` 状态码、`--exclude-path` 和 `message_key`。实际跑通后发现这些全是 v2 遗留：

- v3 的 `Status.code` 是 HTTP 状态，**不能唯一标识业务错误**；同一个 404 可以对应多个 reason，所谓"数字业务码"没有承载点。
- `message_key` 恒等于 `error.<reason>` 时可由 reason 推导，再传一遍不增加信息；而官方 v3 的 `message` 本身就是用户可见文案。
- 生成器只在 enum 值上产出 `IsXxx`/`ErrorXxx`，而 v3 的 helper 已经覆盖了状态码选择；为了这几个函数维护一条独立工具链，收益为负。

## 决定

1. **每个服务一个** `api/<svc>/v1/error_reason.proto`，`ErrorReason` 是朴素 enum；`MUST NOT` import 任何选项 proto，`MUST NOT` 在值上写 `(errors.code)`。
2. `protoc-gen-go` 生成 enum 常量；调用点 `errors.NotFound(v1.ErrorReason_X.String(), "中文文案")`，**禁止手写 reason 字面量**。
3. `reason` = 稳定业务身份（客户端按它分支）；`code` = HTTP 状态（由 helper 决定）；`message` = 用户可见文案，中文，随服务发布。
4. 业务规则拒绝才进 `ErrorReason`；参数、鉴权、限流、内部错误用传输层 helper（`InvalidArgument`/`Unauthenticated`/`PermissionDenied`/`TooManyRequests`/`InternalServer`），两者不混。**例外：数据范围与归属失败伪装成 `404`**——用该服务自己的 `*_NOT_FOUND` reason（如 `ORDER_NOT_FOUND`），`MUST NOT` 返回 `403`（不泄露存在性）；`403` 只表示角色缺少权限点；服务端另记 `authz_denied` 审计与计数（SEC-authz-04）。
5. enum 值只增不改名、不复用编号；废弃值保留并注释 `deprecated`。
6. 接入层**原样透传**下游的 reason/code/message，不翻译、不改写；BFF 自己做出的业务拒绝才用 `staff` 的 `ErrorReason`（同名字符串视为同一契约）。
7. 删除 `api/common/v1/error.proto`、`api/errors/errors.proto`、`buf.gen.yaml` 的 `protoc-gen-go-errors` 条目，以及为 vendor 选项 proto 服务的 `--exclude-path`；`buf.yaml` 的 `ENUM_VALUE_PREFIX` except 保留（官方 layout 的 `TODO_NOT_FOUND` 同样不是 `ERROR_REASON_` 前缀）。纯枚举文件不再需要任何 `exclude_paths`：校验不生成代码（ADR-0098）。
8. CI 守卫：`app/` 下调用 `errors.NotFound/BadRequest/...` 时禁止把 reason 写成字符串字面量，必须用生成的 `v1.ErrorReason_X.String()`；`make lint` 的脚本负责拦字面量，是否用 `.String()` 由 review 把关（grep 不做语义校验）。
9. **分层错误职责**（Kratos 官方 errors 指南）：`biz` 定义并返回对外错误（业务拒绝用 `ErrorReason`，未预期错误用 helper 并 `WithCause` 保留根因）；`data` 只把基础设施错误翻译成 biz 错误（如 `ErrStoreNotFound`）或原样上抛，`MUST NOT` 发明 reason；`service` 只做协议转换并原样返回错误，不再分类；参数校验、鉴权、限流等横切错误由接入层中间件产生。

## 后果

- 客户端按 `reason` + HTTP `code` 分支，直接展示 `message`；不再查本地化文案包。
- 改错误文案 = 发版；`platform` 文案表只保留**非错误**文案（活动、通知模板、字典 label），ADR-0034 的埋点部分不受影响。
- 少一条工具链：不再需要 `protoc-gen-go-errors`，也没有 vendor 选项 proto；校验不生成代码，纯枚举文件无需排除列表，也不会再出现“漏加路径多一个空桩”的评审负担（ADR-0098）。Kratos v3 官方 `make api` 也只配 `protoc-gen-go`，`error_reason.proto` 保留为 reason 契约（不是生成器配置的输入）。
- reason 字符串的稳定性靠 review + CI + `buf breaking`（改名/删除会被契约检测拦住）；没有生成器兜底，拼写错误只能靠测试发现。
- 与网上大量 v2 示例不同，新人需要知道 v3 已经改了；本 ADR 是这条规则的唯一正文。

## 考虑过的替代

- **保留 v2 生成器**：多一个工具、多一份 vendor、多一层 `--exclude-path`；换来 `IsXxx`/`ErrorXxx` 几个函数，而 v3 的 helper 已经够用。
- **保留 `common/v1` 共享枚举**：跨服务少重复，但违背官方"每服务一个"的形状；共享 reason 应靠透传，不靠复制。真出现跨服务共享的基础码时，再单独评估是否引入共享 module。
- **保留 `message_key` + 文案表**：能让改文案不发版，但错误文案是低频、强上下文的；为它维护一张按端/城市下发的表，收益低于复杂度。非错误文案继续走文案表。

## 状态

Accepted，2026-12-01。部分取代 ADR-0023 第 3 条与 ADR-0034 的错误码/错误文案部分。
