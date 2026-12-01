#!/usr/bin/env bash
# 安装/校验本地工具链。版本唯一事实源：
#   - 生成器与 golangci-lint：mise.toml（mise 负责安装，二进制缓存在 mise 数据目录）
#   - Go：go.mod 的 toolchain 行（不由 mise 管理；这里只校验实际选中的版本）
#
# 用法：
#   bash script/install-tools.sh          # 装 mise（缺失时）+ mise.toml 里全部工具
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

ensure_mise() {
  command -v mise >/dev/null 2>&1 && return 0
  [ "$CHECK" = 1 ] && die "mise 未安装；跑 make setup（或 bash script/install-tools.sh）安装"
  echo "安装 mise（https://mise.run）..."
  curl -fsSL https://mise.run | sh
  command -v mise >/dev/null 2>&1 \
    || die "mise 装完仍不在 PATH；把 ~/.local/bin 加进 PATH 后重试"
}

# mise.toml 是工具清单的唯一事实源：脚本不抄工具名，也不解析 `mise ls` 的表格列。
# `--missing` 由 mise 自己判断「配置请求的版本没装」；输出为空 = 齐，非空 = 缺。
# 它同时覆盖「装了但版本不对」：pin 的版本没装也会列出来（pin 别的版本不算已装）。
missing_tools() {
  mise ls --current --no-global --missing --no-header
}

check_all() {
  check_go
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
  return 0
}

if [ "$CHECK" = 1 ]; then
  ensure_mise
  check_all || die "工具链与 mise.toml 不一致；跑 make setup 修复"
  echo "工具链 OK（工具与 mise.toml 一致，Go 与 go.mod 一致）"
  exit 0
fi

check_go
ensure_mise
echo "安装 mise.toml 里的工具（已装则跳过）..."
mise install
mise ls --current --no-global
check_all || die "安装后仍不一致，见上面的 MISSING"
echo "工具链 OK"
