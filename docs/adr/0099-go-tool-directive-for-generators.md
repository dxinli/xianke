# 工具生成器版本收回 go.mod 的 `tool` 指令（已并入工具链安装规范）

结论（编号保留以维持引用稳定，正文不再维护）：wire 与 Go proto 插件（`protoc-gen-go` / `protoc-gen-go-grpc` / `protoc-gen-go-http`）的版本只由 `go.mod` 的 `tool` 指令决定，`make gen` 用 `go tool` 执行；`buf` / `sqlc` / `goose` / `protoc-gen-openapi` / `golangci-lint` 的版本在 `mise.toml`。安装与版本纪律见 [`docs/agents/rules/tools.md`](../agents/rules/tools.md)。
