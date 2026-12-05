# 07 实施计划

> **权威**：本文是**交付顺序与骨架验收的当前事实**（`PLAN-*` 条款）：S0–S5 的切片、依赖顺序、每片 DoD、S0 骨架清单。顺序原则的理由在 [ADR-0093](../adr/0093-delivery-slicing-and-sequence.md)；改切片改本文，不改 ADR。

> **边界**：切片内的 ticket 拆分走 issue（`to-tickets`），不回写本文件；单功能的验收标准写在它的 issue；架构约束在 [`01-architecture.md`](./01-architecture.md)，测试门禁在 [`06-test.md`](./06-test.md)。

## 0. 阅读与编号约定

- 编号 `PLAN-<区>-<序号>`，区 = `pre` 前置 / `s0` 骨架 / `slice` 切片 / `dod` 完成定义。
- 切片范围用「交付 / 不含」两列写；**不含**列是承诺，擅自扩大范围视为越界。

## 1. 前置核查

**PLAN-pre-01** `MUST`：开工前锁定 Kratos v3 的版本与 API 面——对一次官方文档与源码，把 `kratos-layout` 模板里 pin 的 `protoc-gen-go-http/v3` 版本与本地生成器对齐，结论写进 `go.mod` 注释与本文件。
**PLAN-pre-02** `MUST`：S0 之前不再新增 ADR 与规格文件（规格已收口，避免边写边改）。

## 2. S0 骨架（骨架生成契约）

**PLAN-s0-01** `MUST`：以下十项全部成立才算骨架完成；缺一项不得进入 S1。

| # | 元素 | 必须成立 | 依据 |
| --- | --- | --- | --- |
| 1 | 目录 | `app/{service,interface}/<svc>/`、`api/<svc>/v1/`、`clients/*`、`clients/packages/*`、`pkg/`、`tools/`、`deploy/`、`docs/` 齐备 | `ARCH-repo-01` |
| 2 | Go 模块 | 根 `go.mod` 唯一；`depguard` 三条规则可执行且违规即红 | `ARCH-repo-02` |
| 3 | 构建入口 | 根 `Makefile` 转发到 `script/make-rules/*.mk`，自动发现 `app/service/*/` 与 `app/interface/*/`；每个单元 `Makefile` 仅一行 `include ../../../script/make-rules/unit.mk` | `ARCH-repo-03` |
| 4 | 服务骨架 | `tools/kratos-kit gen --name <svc>` 生成全量分层骨架：`cmd/main.go`、`configs/`、`internal/{conf,server,service,biz,wire}`（service 另有 `data` 与 `grpc.go`；接入层另有 `internal/data/client.go`（脚手架占位）），可起可停，无 `domain`/`model`；`data` 暂不进 wire 图，随首个仓储端口接图（`conf` 在 `fulfillment`/`staff` 已试点 `conf.proto`，`buf.gen.config.yaml` 已接入 `make gen` 生成 `conf.pb.go`；其余单元仍手写 `conf.go`） | ADR-0021/0023/0093 |
| 5 | 契约 | `api/<svc>/v1/*.proto` + buf 配置（lint/breaking + 生成 Go/TS/OpenAPI；校验规则运行时 protovalidate），生成物入库且 `make gen && git diff --exit-code` 绿 | ADR-0002 |
| 6 |接入层 | `storefront`（C 端）与 `staff`（后台/门店/骑手）两个部署单元，各自二进制 | ADR-0019 |
| 7 | 迁移 | 至少 `platform` 的 `app/service/<svc>/migrations/` 由 goose 驱动；其余服务随切片补，迁移是发布独立步骤，不在应用启动里跑 | ADR-0024 |
| 8 | 数据访问 | sqlc 配置指向 goose 迁移目录（S0 至少 `platform`）；七条写路径白名单留手写 pgx 位置 | ADR-0022 |
| 9 | 运行 | `deploy/compose/` 起 PG + Redis + 健康检查；单机可跑通一条 RPC | `ARCH-topo-01` |
| 10 | 门禁 | CI 八项（含 `make docs-check`）在骨架阶段即可全绿 | ADR-0035 |

**完成判据**：一条 hello RPC 从 `proto` → `wire` → `service` → `sqlc` → PG 真跑通，且 `make gen && git diff --exit-code`、`make test-it`、`make docs-check` 三条全绿。

## 3. 切片总览（`PLAN-scope-01`）

**PLAN-slice-01** `MUST`：垂直薄片——一条链路能跑通胜过某个服务「完整」。
**PLAN-slice-02** `MUST`：数据与规则先于交易，服务顺序 `platform` → `catalog`/`fulfillment` → `trade` → `member` → `接入层`。
**PLAN-slice-03** `MUST`：每片 ≤ 4 周；超期说明没切干净，先重切不硬拖。
**PLAN-slice-04** `MUST`：后台页面与 RPC、权限点同批交付，不搭空壳。

| 切片 | 主题 | 周期 | 关键交付 | 不含（留到后面） |
| --- | --- | --- | --- | --- |
| **S1** | 最小交易闭环 | 3–4 周 | 门店营业 → 商品可售 → 预览 → 下单 → 支付 → 拣货 → 核销/送达 + 最小后台三域 | 会员/活动/券/积分/退款/售后/送货单/停车/购物车/批量改价 |
| **S2** | 资金与异常闭环 | 3–4 周 | 退款（含部分退返券）、售后、异常订单（短拣/重复支付/称重贴补）、对账日结 + 差异台账 | 会员等级/积分、活动、停车、送货单 |
| **S3** | 增长与会员 | 3–4 周 | 等级/成长值/积分、券发行与叠加、活动与预算/活动库存、【活动与营销】域 | 停车、送货单、购物卡 C 端支付 |
| **S4** | 多城市与外卖 | 4 周 | 城市/区域/围栏、配送调度 + 骑手 H5 + 日结、时段双容量、开城剧本全流程 | 停车、送货单、批量改价 |
| **S5** | 长尾与留缝 | 按需 | 停车缴费、送货单 + 服务费、购物卡发行、实名完善、批量改价、购物车增强、批量导入工具 | — |

## 4. 各片范围与验收

**S1 最小交易闭环**
服务：`platform` 骨架（账号/角色/权限点/配置中心/字典/审计/审批）→ `fulfillment`（门店、营业状态、时段模板、设备绑定）→ `catalog`（SPU/SKU、门店可售、价格与 `price_version`、运费规则）→ `trade`（`Price`、`preview_token`、下单、`payment` 沙箱、订单三维状态机、库存条件更新、`slot_capacity` 预占）→ `fulfillment`（拣货任务、核销码）→ `接入层`（`storefront` 下单链路 + `staff` 最小三域）。
后台三域：配置与权限（含 CSV 导入）、订单处理（只读 + 动作按钮）、门店作业监控。

错误码：S1 为 `platform`/`fulfillment`/`catalog`/`trade`/`storefront` 在出现客户端要分支的业务 reason 时建 `api/<svc>/v1/error_reason.proto`（`fulfillment` 已有）；`member` 随 S3；共享 reason 靠透传，不复制；传输/内部 reason 用文件内错误守卫（ADR-0094）。
端：小程序（登录/实名/浏览/加购最小集/下单/支付/订单列表/核销码）、门店 Android（登录/待拣/拣货/核销/打印小票）。
验收：staging 跑通「导入门店与商品 → 开城 → 预览 → 下单 → 沙箱支付 → 拣货 → 核销」，订单终态可见，库存与账本对得上。
已知取舍：退款走渠道后台人工（S2 补），配送只做「自提 + 门店自送」（S4 接骑手）。

**S2 资金与异常闭环**
退款（全额/部分/返等值券）、售后四类型、短拣与部分履约、重复支付退款、称重贴补与退差、`channel_settlement` 日结、`recon_diff` 差异台账、【售后处理】【对账与财务】两域、退款审批与 SLA 定时。
验收：一笔订单能「下单 → 支付 → 部分退 → 返券 → 日结 → 差异为 0」；差异率 > 0.01% 只生成待办不自动改账。

**S3 增长与会员**
等级/成长值年度结算、积分发放与批次过期、券模板/发行/领取/核销/叠加/返券、活动定义与预算预占、活动库存、限购计数、【活动与营销】域。
验收：预算耗尽自动停用并告警；积分过期写支出且每日断言通过；叠加规则在预览与下单两处一致。

**S4 多城市与外卖**
城市与区域、门店围栏、配送调度（打分/指派/改派/异常工单）、骑手 H5 与日结、时段双容量 `min(人力容量 × slot.capacity_factor, 运力容量)`、开城剧本全流程 + 灰度四档。
验收：开城剧本全跑；档位推进四数达标；降级开关演练一次。

**S5 长尾与留缝**
停车缴费（M14）、送货单 + 服务费、购物卡发行与存管、实名与支付密码完善、批量改价、购物车增强、批量导入工具、发票 `invoice_request` 结构。

## 5. 完成定义（DoD）

**PLAN-dod-01** `MUST`：四项缺一不进下一片。

1. staging 开城剧本对应段落跑通（真数据、非 mock）。
2. k6 门禁达标（`TEST-perf-01`，阈值见 `NFR-lat-01`），以预置数据压测的第二遍为准。
3. 对账差异为 0（S2 起）；此前片以「账本每日断言通过」替代。
4. 回滚演练一次（配置回退 ≤1 分钟、代码切 tag ≤5 分钟）。

## 6. 当前状态（`PLAN-status`）

2026-11-30 S0 完成。版本锁定（`PLAN-pre-01`）：`github.com/go-kratos/kratos/v3 v3.0.0`（commit `668db92c2c001e9552594ba5a8aede8456af6d7e`），两个 v3 插件用同 commit 的 pseudo-version，升级三者必须同步。验证：`GET /v1/platform/ping?msg=hello-s0` 返回 `{"msg":"hello-s0","ping_count":N}`，走通 proto → wire → service → sqlc → PG。

S0 落地与偏差（不回改历史切片，只记事实）：

- **工具链版本分两处（2026-12-05）**：wire 与 Go proto 插件的版本收回 `go.mod` 的 `tool` 指令，`make gen` 用 `go tool` 执行（ADR-0099）；`buf`/`sqlc`/`goose`/`protoc-gen-openapi`/`golangci-lint` 仍在 `mise.toml`。此前 wire 的 CLI 与库在两个文件里各写一份版本，靠人工对齐。
- 工具链不装系统：Go 侧生成器与 golangci-lint（wire 与 Go proto 插件见 `go.mod` 的 `tool` 指令、其余见 `mise.toml`，ADR-0099）由 mise 装进自己的数据目录或由 `go tool` 构建进 GOCACHE，一条命令可复现：`make setup`（`make setup-check` 只校验）；Go 不在 mise 里，版本由 `go.mod` 的 `toolchain` 行决定（当前 1.27.4），`make setup` 校验其与 go.mod 一致；Node/pnpm 同样不在 mise 里，和 Go 一样本机安装，Node 版本见 `clients/packages/types/package.json` 的 `engines`，`make setup` 会执行该包的 `pnpm install` 并校验 `protoc-gen-es` 版本（依赖锁在 `pnpm-lock.yaml`）。CI 用 `jdx/mise-action` 读 `mise.toml` 并缓存已装工具，Go 仍由 `actions/setup-go` 按 `go.mod` 安装，Node/pnpm 由 CI 基础镜像或独立步骤提供，版本不另写。根 `Makefile` 把 mise 管理的工具目录和 `clients/packages/types/node_modules/.bin` 拼进 `PATH`，并导出 `GOPROXY=https://goproxy.cn,direct`（本机 `proxy.golang.org` 不可达）。
- 十项：目录 ✔、单 `go.mod` ✔、根 `Makefile` + `script/make-rules/unit.mk` + 每个单元一行 include ✔、五段骨架与七个 `cmd/`（五服务 + 两个接入）可起可停 ✔、buf 配置（lint/breaking + Go/TS/OpenAPI）与生成物入库 ✔、接入层两个部署单元各自二进制 ✔（路由与鉴权随 S1 接入）、`platform` 的 `migrations/` 由 goose 驱动 ✔、`platform` 的 sqlc 指向迁移目录 ✔（其余服务随切片补；写路径手写 pgx 位置已留）、compose 起 PG+Redis+健康检查 ✔、CI 八项 ✔。
- **生成器补全分层（2026-11-30）**：`tools/kratos-kit gen --name` 原先（kratos-gen 时期）只出 5 个文件（proto/Makefile/cmd/configs/compose），`internal` 全靠手写；现已对齐参考实现补全 `conf`/`biz`/`service`/`server`/`wire`（service 加 `data` 与 `grpc`，接入层加 `client`），并用它重建了 `trade`/`catalog`/`fulfillment`/`member`/`storefront`/`staff` 六个单元。
- **脚手架晚于骨架**：S0 最初几个服务是手写的，`tools/kratos-kit gen --name` 在 S0 末尾才落地（三分型 `service|storefront|staff`，`--check-all` 逐字节比对模板）。已用它补齐 `api/{trade,catalog,fulfillment,member}/v1` 占位契约与 `deploy/compose/services/*.yml`；`platform` 因先长出 `data`/`biz` 记入 `tools/kratos-kit/grown.txt`（只校验存在）。此后新服务必须先过生成器。
- **配置生成未落地（2026-12-03 更新）**：`tools/configgen` 与各服务 `configs/schema.yaml` 仍未实现；S0 当时 `internal/conf/conf.proto`、`buf.gen.config.yaml` 也未实现，现已试点 `fulfillment`/`staff`——两单元有 `internal/conf/conf.proto`，由 `buf.gen.config.yaml` 生成 `conf.pb.go`（校验走 protovalidate，ADR-0098），模板已接入 `make gen`；其余单元仍是手写 `internal/conf/conf.go` + `configs/config.yaml`。按 ADR-0023 列为 S1 目标，与 `10-config.md` 状态行一致。
- `depguard` 三条的落法：两条（`pkg/**` 不 import `app/**`；`app/**` 不 import `tools/**`）在 `.golangci.yml`；跨服务一条（`app/<layer>/<svc>/**` 不 import 兄弟 `app/*/*/internal/**`）由 `script/boundary-check.sh` 执行——depguard 无法在规则里区分「自身服务」与「兄弟服务」。`make lint` 同时跑二者。
- 时长配置用字符串（`"1s"`/`"30m"`）承载并在 `conf` 里解析：Kratos 默认解码器不认 `durationpb` 的字符串形式。
- 环境变量注入不再手写 `applyEnv`（试点 `staff` / `fulfillment`）：Kratos `env.NewSource("XIANKE_")` 把 `XIANKE_DATA_DATABASE_SOURCE` / `XIANKE_CLIENTS_FULFILLMENT_ENDPOINT` 变成扁平根 key（下划线不转点），再由 `configs/config.yaml` 的 `${DATA_DATABASE_SOURCE:}` / `${CLIENTS_FULFILLMENT_ENDPOINT:...}` 占位符填入嵌套字段；其余五个单元仍手写 `applyEnv`，待脚手架统一后迁移。
- 三绿现状：`make gen` 二次执行哈希一致（生成物幂等）；`make test-it` 真 PG 集成通过；`make docs-check` 与 `make lint` 通过。
