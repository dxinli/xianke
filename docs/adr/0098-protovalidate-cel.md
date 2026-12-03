# ADR-0098 校验用 protovalidate（buf.validate CEL）：规则在 proto，运行时执行

**校验规则写在 proto 里，用 `buf.validate.field`（CEL）；不生成任何校验代码。** 请求校验由 `pkg/validation.Middleware()` 把 protovalidate 接到 Kratos `middleware/validate`；启动配置由各 `conf.Bootstrap.Validate()` 调 `protovalidate.Validate`。删除 `protoc-gen-validate` 插件、`validate.rules` 注解与全部 `*.pb.validate.go`。

## 背景

- `protoc-gen-validate`（PGV）已进入维护模式，官方迁移方向是 [protovalidate](https://protovalidate.com/)：规则用 `buf.validate` 扩展写进 proto，由运行时库把规则编译成 CEL 执行，不再生成 `Validate()` 代码。Buf 官方示例也把 `buf.build/bufbuild/protovalidate` 作为依赖、用 `(buf.validate.field)` 标注。
- protovalidate **没有 BSR 代码生成插件** (`buf.build/bufbuild/protovalidate` 不是 plugin)；它只有 Go 运行时库 `buf.build/go/protovalidate`。所以“官方推荐用法”是运行时校验，不是换一个 protoc 插件。
- Kratos v3 的 `middleware/validate` 官方源码已经把自定义校验函数作为扩展点，注释示例就是 `protovalidate.Validate(msg)`；项目此前用 PGV 的 `validate.Validator()` 默认路径。

## 决定

1. `buf.yaml` 依赖改为 `buf.build/bufbuild/protovalidate`（随 `buf.lock` 锁定），删除 `buf.build/envoyproxy/protoc-gen-validate`；proto 引入 `buf/validate/validate.proto`。
2. 规则只写字段级约束：`(buf.validate.field).string = {min_len, max_len}`、`(buf.validate.field).required = true`、`(buf.validate.field).int32.gte` 等；需要跨字段规则时再用 `(buf.validate.message).cel`，不引入 PGV 的 `message`/`oneof` 旧语法。
3. 不生成校验代码。请求侧统一用 `pkg/validation.Middleware()`（内部 `validate.Validator(func(v any) error { return protovalidate.Validate(msg) })`）；启动配置侧每个 `conf.Bootstrap` 手写 `Validate()` 调 protovalidate。两者都是运行时读 descriptor，规则随 proto 发布。
4. `buf.gen.yaml` 收敛为 api 模块一份模板（Go/gRPC/HTTP/TS/OpenAPI），`buf.gen.config.yaml` 为 app 模块一份模板；不再有 validate/openapi 独立模板。OpenAPI 用插件级 `types` 限定 `staff.v1.**`、`storefront.v1.**`，公开文档只暴露接入层（ADR-0073）。
5. 删除 `protoc-gen-validate` 生成物与 `mise.toml`/`go.mod` 依赖；PGV 的 `validate.rules` 注解全部移除。

## 后果

- 校验错误在运行时产生，`protovalidate.Validate` 返回 `*ValidationError`，经 Kratos validate 中间件包装为 `400 VALIDATOR`；启动配置错误在 `main` 的 `bc.Validate()` 直接失败（CFG-split-01）。
- 规则错误（CEL 编译失败、字段类型不匹配）不会被 `buf lint` 全部拦住；用 `pkg/validation` 的测试覆盖“空值拒绝/合法通过”，新增规则时补同形状用例。
- 生成物少一类：proto 改动只刷新 `*.pb.go`、TS、OpenAPI；CI 的 `make gen && git diff --exit-code` 更简单，也不再需要 `inputs.exclude_paths` 跳过纯枚举文件。
- 编译期不再有 `Validate()` 方法可调用；Kratos 的中间件与 `conf.Validate` 是唯一入口，避免调用方绕过中间件直接 `req.Validate()` 的旧写法。
- 规则语义只增不破由 review 把关；`buf breaking` 检查的是描述符结构，不判断“把 min_len 从 1 调到 2”这类收紧。

## 考虑过的替代

- **保留 PGV**：生态熟悉、生成代码可读；但官方已迁移，且每加一个 proto 就多一类生成物、多一条排除纯枚举文件的规则，长期维护成本更高。
- **找第三方 protoc-gen-protovalidate**：BSR 无官方插件，社区生成器版本与运行时库容易错位；protovalidate 的设计本来就是运行时执行，生成代码反而重复实现一遍 CEL 编译。
- **继续用 `validate.Validator()` 默认接口**：要求每个请求实现 `Validate()`，等于把校验代码生成回来；与“规则唯一事实源在 proto”冲突。

## 状态

Accepted，2026-12-03。取代 ADR-0023 第 1 条中“protoc-gen-validate 生成 `*.pb.validate.go`、validate 单独模板”的部分，以及 ADR-0094 中 validate 模板 `inputs.exclude_paths` 的表述。
