# 03 数据规格

> **权威**：表、字段、索引与约束以 `app/service/<svc>/migrations/` 的 goose 迁移为唯一 schema 源；sqlc 生成类型是查询侧唯一映射。数据模型约束正文在 [`docs/agents/rules/data.md`](../agents/rules/data.md)（`DATA-*`），本文件只声明数据权威与边界，不复制规则或清单。

> **边界**：单个功能新增表/字段写在自己的迁移里，不回写本文件；改变数据约定改 [`docs/agents/rules/data.md`](../agents/rules/data.md)，不回写本文件。

## 1. 唯一 schema 源

- 迁移是表、字段、约束与索引的唯一 schema 源；归档库同样以迁移为准。
- 本文件不列任何表、字段、索引清单；清单由迁移本身承载。
- 查询侧类型以 sqlc 生成为唯一映射，不手写第二套模型。

## 2. 与其它规格的边界

| 内容 | 归属 |
| --- | --- |
| 表、字段、约束、索引 | `app/service/<svc>/migrations/` |
| 归档库表结构 | `app/service/<svc>/migrations/archive/` |
| 查询与生成类型 | sqlc 配置 + 生成代码 |
| 数据模型规则（库/角色、命名、迁移、查询、保留） | [`docs/agents/rules/data.md`](../agents/rules/data.md) |
| 数据权威归属（谁可写哪类数据） | `ARCH-auth-02` |
| 审计字段与保留要求 | `SEC-audit-01`–`SEC-audit-09`、[`docs/agents/rules/data.md`](../agents/rules/data.md) |
| 容量与增长假设 | `02-nfr.md` |

## 3. 本项目 scope schema

数据规则用 `scope_<dim>_id` 抽象；本项目绑定如下，与 `ARCH-auth-02` 的数据权威表、`ADR-0027` 的 `city_ids` / `store_ids` / `category_ids` 一致：

| dim | column | 层级 | 用途 |
| --- | --- | --- | --- |
| `city` | `city_id` | 1 | 城市范围 |
| `store` | `store_id` | 2 | 门店范围 |
| `category` | `category_id` | filter | 品类过滤 |

结构化配置表的 `scope_type` 取 `global` / `city` / `store`；`scope_id` 对应该层级的 id。
