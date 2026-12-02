# 启动配置归 Kratos，业务配置走 platform 快照 + 60 秒版本轮询

两件事分开：**启动配置**（监听地址、DSN、依赖地址、日志级别）由 Kratos 的 `config` 包从 `configs/config.yaml` + 环境变量加载，进程启动读一次；**业务配置键**（阈值、开关、文案、名单、城市/门店灰度）来自 `platform` 配置中心，进程内维护一份快照，每 60 秒拉一次版本号，变了才重载。

## 为什么不靠框架热更新

Kratos v3 确实提供热更新能力：`config.Config` 接口有 `Watch(key, Observer)`，`config/file` 带 `fsnotify` watcher，watcher 合并 KV 后回调观察者。但它服务的是**启动配置**，而且我们线上镜像把 `configs/` 打进镜像、不挂载可写卷——框架 watcher 在我们的部署形态里没有可监听的文件。业务配置则是运行时变更、要版本、要审计、要可回滚、要按城市/门店命中，这些都不在框架配置的职责里（ADR-0020 已把键的形状锁死）。

## 生效方式

- `platform` 是唯一写入口：每次变更生成一个不可变版本并写 PG + 同事务审计；当前生效版本由单独指针指向，回滚只改指针。见 `docs/adr/0020-config-schema.md` 的键校验。
- 各服务快照：`(version, payload)` 缓存在内存，每 60 秒（抖动只提前不延后，54–60 秒）用 gRPC 一元 `GetVersion` 比对版本，变了才 `GetPayload(version)` 全量重载并校验 schema；校验失败**保留旧快照**并告警，不因一次坏配置打死服务。
- 下发协议固定为 gRPC（HTTP/2 + protobuf），因为服务间已经是 Kratos gRPC；`MUST NOT` 引入 watch、server streaming、WebSocket、长轮询或 MQ 广播，变更信号只有版本号。
- 灰度命中在快照重载时按「城市/门店/白名单」预处理成查表结构，运行期只查表，不做字符串匹配。
- 与 ADR-0020 的关系：这里只解决「怎么发到进程」，键的类型/范围/禁用规则仍由 0020 管。

## 环境变量与嵌套配置

Kratos 的 `env` source 只负责把环境变量变成扁平根 key：`env.NewSource("XIANKE_")` 去掉前缀与一个可选下划线，`XIANKE_DATA_DATABASE_SOURCE` 成为根 key `DATA_DATABASE_SOURCE`，下划线不会转成点路径。嵌套字段由 `configs/config.yaml` 里的 `${KEY:default}` 占位符在 source 合并后统一展开，例如 `${DATA_DATABASE_SOURCE:}`、`${CLIENTS_FULFILLMENT_ENDPOINT:127.0.0.1:9004}`。

因此「环境变量覆盖嵌套配置」不是靠变量名映射，而是靠占位符；`MUST NOT` 在 `cmd/main.go` 里手写 `applyEnv` 或用 `os.Getenv` 逐字段覆盖。非敏感默认值留在 YAML，secret 只由环境变量提供。试点 `staff` / `fulfillment` 已按此执行；其余单元的脚手架仍生成 `applyEnv`，待生成器统一时迁移。

## Considered Options

- **MQ 广播推送**：生效更快，但要处理广播消费组、漏消息、重连重放，又一套机制要维护，收益只有几十秒。
- **引入 Nacos / Apollo / Consul**：现成的配置中心有推送、命名空间、审批流，但要单独部署、备份、升级、排障，且与平台的权限、审计、版本回滚是两套模型；单人维护下新增一个可独立部署单元不划算。
- **依赖 Kratos watcher 监听挂载文件**：要求每台机挂卷、改部署形态，且绕开了版本、审计与灰度，等于把配置中心架在文件系统上。
- **每次请求都读配置中心**：多一跳且配置中心成关键路径，延迟与可用性都不划算。

## Consequences

- 配置变更最长 60 秒生效；文档与运维手册按这个口径写（需求要求「1 分钟内生效」，满足）。
- 配置中心是 `platform` 的内部模块，不引入外部配置中心框架；它不提供 watch/推送，只提供版本、发布、回滚、审计与读取 RPC。
- 每个服务必须能回答「配置中心不可用时怎么办」：用最后一份快照继续跑，并进告警。
- 快照重载必须幂等、可回退；回退靠把版本号指回旧版本，而不是改代码。
