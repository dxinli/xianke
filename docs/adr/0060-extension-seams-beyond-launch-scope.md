# 首发外功能只留三类缝：可空扩展列、端口接口、配置命名空间；不留半成品代码

留缝只允许三类：① 表结构的**可空扩展位**（如 `order.ext_json`，不参与计算、不进计价、不参与对账）；② 服务边的**端口接口**（如运力 `carrier` 端口）；③ 配置键的**命名空间**（`feature.<x>.*`）。**不留**：带业务语义的预留字段、注释掉的代码、未注册的 RPC、假的占位页面。

具体到三个首发外功能（购物卡已进首发，见下）：评价**不建表、订单不留评价字段**，将来独立 `review` 表以 `order_id` 唯一关联，评分与 UGC 分离、商家回复另表，首发只登记 `review_entry_shown` 埋点事件名（不实现入口）。发票**不建表**，首发走财务线下，将来 `invoice` 与订单/退款关联但开票状态独立于订单状态机。购物卡**在首发范围内**（发行、状态管理、限额、存管对账，见 `docs/adr/0082-prepaid-card-launch-scope.md`）：复用 `member` 通用批次账本（`ledger` + `balance` + `batch`），只新增一种 `account_type`，**不新建第二套账本**，发行/注销走双人复核审批；C 端绑卡与卡支付仍 P1，留 `feature.prepaid_card.*` 开关。第三方运力留 `carrier` 端口（`Assign/Query/Cancel`）与 `third_party` 实现位，首发只有 `self` 一个实现，`dispatch.carrier.enabled` 默认关，**不写模拟第三方客户端**。

因为「先写一半再藏起来」是这类项目最贵的债：半年后没人记得哪段是活的、哪段是死的，而它又逼着所有读代码的人先做考古。缝的价值在于「将来改一处而不是改一片」，不在于「现在写一点」。

## Considered Options

- **想得远的都先留**：看似省将来，实则每处都是未被验证的假设。
- **一律不留、将来到处改表**：缝的成本会被推给最忙的那一天。
- **评价建空表放着**：零成本假象，实际会被误当作已完成。
- **订单加 `is_reviewed` / `invoice_status`**：把外部功能的生命周期焊进订单状态机。
- **购物卡单独建账本**：口径分叉，退款与对账要处理两套余额。
- **首发直接接一家第三方运力**：多一个外部依赖与一套对账口径，而首发并不需要。
- **运力端口也不留**：将来改派单要动调度核心。

## Consequences

- `order` 增加 `ext_json jsonb`（默认空对象），**禁止**业务逻辑读它做判定；写入需 review。
- `carrier` 端口定义在 `fulfillment` 的 `biz`，实现放 `data`/适配层；`self` 实现即现有派单逻辑。
- 配置 schema 预留 `feature.review.*` / `feature.invoice.*` / `feature.giftcard.*` / `dispatch.carrier.enabled` 命名空间，全部默认关闭且**无引用即视为未启用**。
- 埋点事件名允许先登记、后实现；登记不等于上线（事件表另有 `enabled` 标记）。
- `ledger.account_type` 枚举预留 `giftcard` 值但首发不写入；账本代码不为它增加分支。
- 任何「预留」都要在 ADR 或 `docs/spec/01-architecture.md` 的 `ARCH-evo-01` 里有一行说明用途与启用条件，否则视为死代码清理对象。
