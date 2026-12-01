# Domain Docs

How the engineering skills should consume this repo's domain documentation when exploring the codebase.

## Before exploring, read these

- **`GLOSSARY.md`** at the repo root, or
- **`GLOSSARY-MAP.md`** at the repo root if it exists: it points at one `GLOSSARY.md` per context. Read each one relevant to the topic.
- **`docs/adr/`**: read ADRs that touch the area you're about to work in. In multi-context repos, also check `src/<context>/docs/adr/` for context-scoped decisions.

If any of these files don't exist, **proceed silently**. Don't flag their absence; don't suggest creating them upfront. The `/domain-modeling` skill (reached via `/grill-with-docs` and `/improve-codebase-architecture`) creates them lazily when terms or decisions actually get resolved.

## File structure

This repo is **single-context**:

```
/
├── GLOSSARY.md
├── docs/adr/
│   ├── 0001-event-sourced-orders.md
│   └── 0002-postgres-for-write-model.md
└── src/
```

A multi-context layout (presence of `GLOSSARY-MAP.md` at the root) is not in use here:

```
/
├── GLOSSARY-MAP.md
├── docs/adr/                          ← system-wide decisions
└── src/
    ├── ordering/
    │   ├── GLOSSARY.md
    │   └── docs/adr/                  ← context-specific decisions
    └── billing/
        ├── GLOSSARY.md
        └── docs/adr/
```

## Use the glossary's vocabulary

When your output names a domain concept (in an issue title, a refactor proposal, a hypothesis, a test name), use the term as defined in `GLOSSARY.md`. Don't drift to synonyms the glossary explicitly avoids.

If the concept you need isn't in the glossary yet, that's a signal: either you're inventing language the project doesn't use (reconsider) or there's a real gap (note it for `/domain-modeling`).

## Flag ADR conflicts

If your output contradicts an existing ADR, surface it explicitly rather than silently overriding:

> _Contradicts ADR-0007 (event-sourced orders), but worth reopening because…_

## ADR 的推翻与改写

ADR 是可推翻的历史，但**写法随阶段变**：

- **实现开始前（骨架未落地）**：推翻旧结论就**就地改写原 ADR**，让每一篇读起来都是当前事实。不新增「修正型 ADR」，不写状态头，不保留「曾经这样定」的正文。心智负担只有一份。
- **整篇被吸收**：原 ADR 缩成三行 stub（原标题 + 「已并入 ADR-00XX」+ 一句摘要），**编号保留**以维持引用稳定；不删文件、不重排编号。
- **实现开始后**：ADR 与已发布行为绑定，新决策另开 ADR，并在旧篇写清「哪部分被取代」。
- 无论哪种：被否方案留在「Considered Options」不抹掉推理；正文里与新结论冲突的句子必须当场改写；退役术语进 `script/docs-check/retired.txt`。
- `bash script/docs-check.sh`（CI 里是 `make docs-check`）守五条：编号连续、索引齐全、引用可解析、stub 不超过 8 行、退役术语不复现。
