#!/usr/bin/env bash
# 安装/校验本地工具链到 .tools/（gitignored），版本全部来自 tools/toolchain.env。
#
# 用法：
#   bash tools/install-tools.sh          # 安装缺失项（已匹配则跳过）
#   bash tools/install-tools.sh --check  # 只校验，不安装；有不一致则非零退出
#
# 为什么要有这个脚本：`.tools` 曾经是「我手工敲命令装出来的」，版本只存在于 shell 历史里，
# 于是 CI 的 go-version 与生成器版本跟本地对不上，且没人能复现。工具链必须是一条可重放的命令。
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
# shellcheck disable=SC1091
. "$ROOT/tools/toolchain.env"

TOOLS="$ROOT/.tools"
BIN="$TOOLS/bin"
CHECK=0
[ "${1:-}" = "--check" ] && CHECK=1

export GOPATH="$TOOLS/gopath"
export GOBIN="$BIN"          # go install 的落点必须显式指定，否则会写到 $GOPATH/bin
export GOMODCACHE="$TOOLS/gomodcache"
export GOCACHE="$TOOLS/gocache"
export XDG_CACHE_HOME="$TOOLS/cache"
export BUF_CACHE_DIR="$TOOLS/cache/buf"
export GOPROXY="${GOPROXY:-https://goproxy.cn,direct}"

fail=0
ok()  { printf 'ok      %s\n' "$1"; }
bad() { printf 'MISSING %s (%s)\n' "$1" "${2:-}"; fail=1; }

check_go() {
  local got
  got="$("$TOOLS/go/bin/go" version 2>/dev/null | awk '{print $3}' | sed 's/^go//' || true)"
  if [ "$got" = "$GO_VERSION" ]; then ok "go $GO_VERSION"; else bad "go $GO_VERSION" "当前 ${got:-未安装}"; fi
}

install_go() {
  local got
  got="$("$TOOLS/go/bin/go" version 2>/dev/null | awk '{print $3}' | sed 's/^go//' || true)"
  [ "$got" = "$GO_VERSION" ] && return 0
  local os arch url tmp
  os="$(uname -s | tr '[:upper:]' '[:lower:]')"
  arch="$(uname -m)"; case "$arch" in x86_64) arch=amd64;; aarch64|arm64) arch=arm64;; esac
  url="https://go.dev/dl/go${GO_VERSION}.${os}-${arch}.tar.gz"
  tmp="$(mktemp -d)"; trap 'rm -rf "$tmp"' RETURN
  echo "下载 $url"
  curl -fsSL "$url" -o "$tmp/go.tgz"
  rm -rf "$TOOLS/go"
  mkdir -p "$TOOLS/go"
  tar -xzf "$tmp/go.tgz" -C "$TOOLS/go" --strip-components=1
}

check_bin() { # name version；版本从 Go build info 读（sqlc/wire 没有 --version 参数）
  local name="$1" want="$2" got
  if [ -x "$BIN/$name" ]; then
    got="$("$TOOLS/go/bin/go" version -m "$BIN/$name" 2>/dev/null | awk '$1=="mod"{print $3; exit}')"
    if [ -z "$got" ]; then
      got="$("$BIN/$name" --version 2>&1 | head -1 || true)"
    fi
    if [ "$got" = "$want" ] || [ "${got#v}" = "${want#v}" ]; then ok "$name $want"; return 0; fi
    bad "$name $want" "$got"; return 0
  fi
  bad "$name $want" "未安装"
}

check_all() {
  check_go
  check_bin buf "$BUF_VERSION"
  check_bin sqlc "$SQLC_VERSION"
  check_bin goose "$GOOSE_VERSION"
  check_bin wire "$WIRE_VERSION"
  check_bin golangci-lint "$GOLANGCI_LINT_VERSION"
  for p in protoc-gen-go protoc-gen-go-grpc protoc-gen-go-http protoc-gen-go-errors; do
    [ -x "$BIN/$p" ] && ok "$p" || bad "$p" "未安装"
  done
  return 0
}

install_all() {
  install_go
  mkdir -p "$BIN"
  export PATH="$TOOLS/go/bin:$BIN:$PATH"
  go install "google.golang.org/protobuf/cmd/protoc-gen-go@${PROTOC_GEN_GO_VERSION}"
  go install "google.golang.org/grpc/cmd/protoc-gen-go-grpc@${PROTOC_GEN_GO_GRPC_VERSION}"
  go install "github.com/bufbuild/buf/cmd/buf@${BUF_VERSION}"
  go install "github.com/sqlc-dev/sqlc/cmd/sqlc@${SQLC_VERSION}"
  go install "github.com/pressly/goose/v3/cmd/goose@${GOOSE_VERSION}"
  go install "github.com/google/wire/cmd/wire@${WIRE_VERSION}"
  go install "github.com/go-kratos/kratos/cmd/protoc-gen-go-http/v3@${KRATOS_PLUGIN_VERSION}"
  go install "github.com/go-kratos/kratos/cmd/protoc-gen-go-errors/v3@${KRATOS_PLUGIN_VERSION}"
  go install "github.com/golangci/golangci-lint/v2/cmd/golangci-lint@${GOLANGCI_LINT_VERSION}"
}

if [ "$CHECK" = 1 ]; then
  check_all
  if [ "$fail" = 1 ]; then
    echo "工具链与 tools/toolchain.env 不一致；跑 bash tools/install-tools.sh 修复" >&2
    exit 1
  fi
  echo "工具链 OK（与 tools/toolchain.env 一致）"
  exit 0
fi

install_all
check_all
if [ "$fail" = 1 ]; then
  echo "安装后仍不一致，见上面的 MISSING" >&2
  exit 1
fi
echo "工具链 OK"
