#!/usr/bin/env bash
# 文档一致性检查：ADR 编号连续、索引齐全、引用可解析、stub 不膨胀、退役术语不复现。
# 用法：bash script/docs-check.sh   （CI 里等价于 make docs-check）
set -uo pipefail
cd "$(dirname "$0")/.."
fail=0
err() { echo "FAIL: $*"; fail=1; }

mapfile -t adrs < <(find docs/adr -maxdepth 1 -name '[0-9][0-9][0-9][0-9]-*.md' | sort)

# 1) 编号连续 + 命名格式
nums=()
for f in "${adrs[@]}"; do
  b=$(basename "$f")
  [[ "$b" =~ ^[0-9]{4}-[a-z0-9-]+\.md$ ]] || err "ADR 命名不合规: $b"
  nums+=("${b:0:4}")
done
max=${nums[-1]}
for ((i=1;i<=10#$max;i++)); do
  n=$(printf '%04d' "$i")
  [[ " ${nums[*]} " == *" $n "* ]] || err "ADR 编号缺口: $n"
done

# 2) 索引齐全（每篇 ADR 都在 docs/adr/README.md 被链接）
for f in "${adrs[@]}"; do
  b=$(basename "$f")
  grep -qF "](./$b)" docs/adr/README.md || err "architecture 索引缺: $b"
done
# 3) 索引里的链接必须存在
while read -r p; do [[ -f "docs/adr/$p" ]] || err "索引指向不存在的文件: $p"; done \
  < <(grep -oE '\./[0-9]{4}-[a-z0-9-]+\.md' docs/adr/README.md | sed 's|^\./||' | sort -u)

# 4) ADR-\d{4} 与 docs/adr/NNNN-slug.md 引用可解析
while read -r n; do [[ -f $(ls docs/adr/"$n"-*.md 2>/dev/null | head -1) ]] || err "悬空引用 ADR-$n"; done \
  < <(grep -rhoE 'ADR-[0-9]{4}' --include='*.md' --exclude-dir=scratch . | sort -u | sed 's/ADR-//')
while read -r p; do [[ -f "$p" ]] || err "悬空文件引用: $p"; done \
  < <(grep -rhoE 'docs/adr/[0-9]{4}-[a-z0-9-]+\.md' --include='*.md' --exclude-dir=scratch . | sort -u)

# 5) stub 不膨胀
for f in $(grep -rl '已并入 ADR-' docs/adr/[0-9][0-9][0-9][0-9]-*.md); do
  lines=$(wc -l < "$f")
  [[ $lines -le 8 ]] || err "stub 过长（$lines 行）: $f"
  grep -q '^## ' "$f" && err "stub 含二级小节: $f"
done

# 6) 退役术语黑名单：term<TAB>允许出现的文件（逗号分隔，空=允许 nowhere）
while IFS=$'\t' read -r term allowed; do
  [[ -z "$term" ]] && continue
  while IFS= read -r hit; do
    f=${hit%%:*}
    ok=0
    for a in ${allowed//,/ }; do [[ "$f" == *"$a"* ]] && ok=1; done
    [[ $ok -eq 1 ]] || err "退役术语「$term」复现于 $hit"
  done < <(grep -rnF "$term" --include='*.md' --exclude-dir=scratch . || true)
done < script/docs-check/retired.txt

# 7) 03-data / 04-api 必须声明「唯一权威」而不复制清单
for f in docs/spec/03-data.md docs/spec/04-api.md; do
  [[ -f "$f" ]] || continue
  grep -q '唯一权威' "$f" || err "规格缺权威声明: $f"
  grep -qE '^\| *(表|端点|字段) *名' "$f" && err "规格疑似复制清单: $f"
done

# 8) 需求章节号只允许出现在 08-rtm.md（其余一律引用 REQ 编号）
while IFS= read -r hit; do
  case "$hit" in docs/spec/08-rtm.md:*) ;; *) err "需求章节号越界引用: $hit" ;; esac
done < <(grep -rnE '需求(文档)? *(§[0-9]|[0-9]+(\.[0-9]+)? *章)' --include='*.md' --exclude-dir=scratch docs GLOSSARY.md AGENTS.md 2>/dev/null || true)

# 9) 禁止跨文档用章节号引用（形如 `xxx.md` §3）
while IFS= read -r hit; do err "跨文档章节号引用: $hit"; done \
  < <(grep -rnE '\.md`[^|]*§[0-9]' --include='*.md' --exclude-dir=scratch docs AGENTS.md 2>/dev/null || true)

# 10) REQ 编号必须已登记且不重复
while IFS= read -r r; do
  grep -qF "| $r |" docs/spec/08-rtm.md || err "未登记 REQ: $r"
done < <(grep -rhoE 'REQ-[A-Z0-9]+-[0-9]+' --include='*.md' --exclude-dir=scratch . | sort -u)
dup=$(grep -oE '\| REQ-[A-Z0-9]+-[0-9]+ \|' docs/spec/08-rtm.md | sort | uniq -d)
[[ -z "$dup" ]] || err "08-rtm 重复 REQ: $dup"

# 11) AGENTS.md 的 ADR 范围必须等于实际最大编号
agents_max=$(grep -oE '0001[^0-9]{1,3}[0-9]{4}' AGENTS.md | head -1 | grep -oE '[0-9]{4}$')
[[ -n "$agents_max" && "$agents_max" == "$max" ]] || err "AGENTS.md 的 ADR 范围 0001–${agents_max:-?} 与实际最大 $max 不一致"

# 12) 条款计数必须与正文一致
check_count() {
  local file=$1 pat=$2 declared actual
  declared=$(grep -oE '共 [0-9]+ 条' "$file" | tail -1 | grep -oE '[0-9]+')
  [[ -z "$declared" ]] && return 0
  actual=$(grep -oE "$pat" "$file" | sort -u | wc -l | tr -d ' ')
  [[ "$declared" == "$actual" ]] || err "$file 声称 $declared 条，实际 $actual 条"
}
check_count docs/spec/03-data.md 'DATA-[a-z]+-[0-9]{2}'
check_count docs/spec/04-api.md 'API-[a-z]+-[0-9]{2}'
check_count docs/spec/09-security.md 'SEC-[a-z]+-[0-9]{2}'

# 说明：索引一句话摘要、合并 ADR 的标题与数字需人工复核；脚本只查链接、stub 与上述机械项。

if [[ $fail -eq 0 ]]; then echo "docs-check: OK（${#adrs[@]} 篇 ADR）"; else exit 1; fi
