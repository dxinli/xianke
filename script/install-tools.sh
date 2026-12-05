#!/usr/bin/env bash
# 安装/校验本地工具链。版本唯一事实源：
#   - wire 与 Go proto 插件：go.mod 的 tool 指令（版本与库同源，ADR-0099）
#   - 其余 Go 生成器与 golangci-lint：mise.toml（mise 负责安装，二进制缓存在 mise 数据目录）
#   - Go：go.mod 的 toolchain 行（不由 mise 管理；这里只校验实际选中的版本）
#   - Node / pnpm：本机安装，不纳入 mise（和 Go 一样）；Node 版本见
#     clients/packages/types/package.json 的 engines，pnpm 依赖见 pnpm-lock.yaml
#   - TS 生成器 protoc-gen-es：clients/packages/types 的 devDependency，由 pnpm 安装
#
# 用法：
#   bash script/install-tools.sh          # 装 mise（缺失时）+ mise.toml 工具 + pnpm install
#   bash script/install-tools.sh --check  # 只校验，不安装；缺任何一项非零退出
#
# 为什么要有这个脚本：工具链必须是「一条可重放的命令」，版本不能只活在 shell 历史里。
# mise 把版本锁在 mise.toml、把已装版本缓存起来，重复执行不会重装。
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

CHECK=0
[ "${1:-}" = "--check" ] && CHECK=1

# 本机 proxy.golang.org 不可达；CI 不跑这个脚本（走 mise-action，用默认 proxy）。
export GOPROXY="${GOPROXY:-https://goproxy.cn,direct}"
# mise 官方安装脚本落在 ~/.local/bin，当前 shell 未必已经加载。
export PATH="$HOME/.local/bin:$PATH"

die() { echo "$*" >&2; exit 1; }

# Go 是前置条件：mise 的 go: 后端要用它编译工具，而它的版本由 go.mod 决定。
# 比的是「实际选中的 toolchain」（GOTOOLCHAIN 会按 go.mod 自动下载），不是 go 命令自身版本。
# `tr -d '\r'`：go.mod 在 Windows/autocrlf 检出下是 CRLF，不剥掉会把 "\r" 算进版本号。
check_go() {
  command -v go >/dev/null 2>&1 \
    || die "未找到 go；先安装 Go（版本见 go.mod 的 toolchain 行，Go 会按 go.mod 自动选 toolchain）"
  local want got
  want="$(awk '$1=="toolchain"{print $2; exit}' go.mod | tr -d '\r')"
  [ -n "$want" ] || die "go.mod 缺少 toolchain 行；Go 版本必须被 go.mod 约束"
  got="$(go env GOVERSION 2>/dev/null | tr -d '\r' || true)"
  if [ "$got" != "$want" ]; then
    die "Go 版本不匹配：go.mod 要求 $want，当前选中 ${got:-未知}；检查 GOTOOLCHAIN 设置"
  fi
  printf 'ok      %s\n' "$got"
}

# 从 go.mod 的 tool 指令读工具包路径——不另抄一份工具清单，新增工具自动纳入校验。
# 认两种写法：单行 `tool pkg/path` 与块 `tool ( ... )`；块内每行一个包路径、不带版本。
go_tool_packages() {
  awk '
    /^tool[ \t]*\(/ { inblock = 1; next }
    inblock && /^\)/ { inblock = 0; next }
    inblock { sub(/[ \t]*#.*$/, ""); gsub(/[ \t]/, ""); if ($0 != "") print; next }
    /^tool[ \t]+[^(]/ { sub(/^tool[ \t]+/, ""); sub(/[ \t]*#.*$/, ""); if ($0 != "") print }
  ' go.mod
}

# `go tool -n <包路径>` 只解析、不执行，退出码非零即不可用。
# 用完整包路径探测，同名工具歧义时也不受影响。
check_go_tools() {
  local pkg count=0
  while IFS= read -r pkg; do
    [ -n "$pkg" ] || continue
    count=$((count + 1))
    go tool -n "$pkg" >/dev/null 2>&1 \
      || { printf '工具无法解析：go tool %s（go.mod 的 tool 指令）\n' "$pkg" >&2; return 1; }
  done < <(go_tool_packages)
  printf 'ok      go.mod tool 指令：%d 个工具全部可解析\n' "$count"
}

ensure_mise() {
  command -v mise >/dev/null 2>&1 && return 0
  [ "$CHECK" = 1 ] && die "mise 未安装；跑 make setup（或 bash script/install-tools.sh）安装"
  echo "安装 mise（https://mise.run）..."
  curl -fsSL https://mise.run | sh
  command -v mise >/dev/null 2>&1 \
    || die "mise 装完仍不在 PATH；把 ~/.local/bin 加进 PATH 后重试"
}

# Node/pnpm 与 Go 一样由本机提供，不进 mise。这里只校验可用性与最低版本；
# 依赖版本由 pnpm-lock.yaml 锁定，protoc-gen-es 版本由 types/package.json 锁定。
check_node() {
  command -v node >/dev/null 2>&1 \
    || die "未找到 node；Node 不通过 mise 管理，请本机安装（最低版本见 clients/packages/types/package.json 的 engines）"
  command -v pnpm >/dev/null 2>&1 \
    || die "未找到 pnpm；pnpm 不通过 mise 管理，请本机安装（依赖见 clients/packages/types/pnpm-lock.yaml）"
  # Node 最低版本唯一来源：types/package.json 的 engines.node（如 ">=24"），不在这里硬编码。
  local want
  want="$(node -e 'const e=require(process.argv[1]).engines||{};const m=String(e.node||"").match(/>=\s*(\d+)/);process.stdout.write(m?m[1]:"")' \
    "$ROOT/clients/packages/types/package.json" 2>/dev/null || true)"
  [ -n "$want" ] \
    || die "无法从 types/package.json 的 engines.node 解析 Node 最低版本"
  local major
  major="$(node -p 'process.versions.node.split(".")[0]' 2>/dev/null || true)"
  [ -n "$major" ] && [ "$major" -ge "$want" ] \
    || die "Node 版本过低：package.json engines.node 要求 >=${want}，当前 $(node -v 2>/dev/null || echo 未知)；Node 不通过 mise 管理"
  printf 'ok      node %s / pnpm %s（本地安装，不走 mise）\n' "$(node -v)" "$(pnpm -v)"
}

# 校验 pnpm 已把 protoc-gen-es 装进 types 包，且版本与 package.json 声明一致。
check_js_tool() {
  local bin want got
  bin="$ROOT/clients/packages/types/node_modules/.bin/protoc-gen-es"
  want="$(node -e 'const fs=require("fs");const p=JSON.parse(fs.readFileSync(process.argv[1],"utf8"));process.stdout.write(p.devDependencies["@bufbuild/protoc-gen-es"])' "$ROOT/clients/packages/types/package.json")"
  [ -x "$bin" ] || return 1
  got="$("$bin" --version 2>/dev/null | awk '{print $2}' | sed 's/^v//')"
  [ "$got" = "$want" ] || return 1
  printf 'ok      protoc-gen-es %s（types/package.json）\n' "$got"
}

# pnpm 是 Node 侧唯一的安装入口；Node/pnpm 本身不装，只装仓库声明的依赖。
install_js() {
  echo "安装 clients/packages/types 的 Node 依赖（pnpm install）..."
  (cd "$ROOT/clients/packages/types" && pnpm install --frozen-lockfile)
}

# mise.toml 是工具清单的唯一事实源：脚本不抄工具名，也不解析 `mise ls` 的表格列。
# `--missing` 由 mise 自己判断「配置请求的版本没装」；输出为空 = 齐，非空 = 缺。
# 它同时覆盖「装了但版本不对」：pin 的版本没装也会列出来（pin 别的版本不算已装）。
missing_tools() {
  mise ls --current --no-global --missing --no-header
}

check_all() {
  check_go
  check_go_tools
  check_node
  local missing
  if ! missing="$(missing_tools)"; then
    printf '读取 mise.toml 失败（mise ls --missing 出错）\n' >&2
    return 1
  fi
  if [ -n "$missing" ]; then
    printf '工具链缺少（mise ls --missing）：\n%s\n' "$missing"
    return 1
  fi
  printf 'ok      mise.toml 的工具全部已安装\n'
  if ! check_js_tool; then
    printf 'TS 生成器缺失或版本不一致：跑 make setup（会执行 pnpm install）\n' >&2
    return 1
  fi
  return 0
}

if [ "$CHECK" = 1 ]; then
  ensure_mise
  check_all || die "工具链与 mise.toml / go.mod / types/package.json 不一致；跑 make setup 修复"
  echo "工具链 OK（mise 与 mise.toml 一致，Go 与 go.mod 一致，go tool 可解析，protoc-gen-es 与 types/package.json 一致）"
  exit 0
fi

check_go
check_node
ensure_mise
echo "下载 go.mod 依赖（含 tool 指令的模块）..."
go mod download
echo "安装 mise.toml 里的工具（已装则跳过）..."
mise install
mise ls --current --no-global
install_js
check_all || die "安装后仍不一致，见上面的 MISSING"
echo "工具链 OK"
