#!/usr/bin/env bash
# 错误 reason 守卫（ADR-0094）：业务错误的 reason 必须来自生成的 ErrorReason 枚举，
# 禁止在调用点手写字符串——拼写错误会让客户端分支悄悄失效。
set -euo pipefail

root="$(cd "$(dirname "$0")/.." && pwd)"
cd "$root"

helper='errors\.(BadRequest|Unauthorized|Forbidden|NotFound|Conflict|TooManyRequests|ClientClosed|Internal|ServiceUnavailable|GatewayTimeout)\([[:space:]]*"'
raw_new='errors\.Newf?\([[:space:]]*[0-9]+[[:space:]]*,[[:space:]]*"'

fail=0
for pattern in "$helper" "$raw_new"; do
  if hits="$(grep -rnE "$pattern" app --include='*.go')"; then
    echo "error-reason: 检测到手写 reason 字符串，改用 v1.ErrorReason_X.String()（ADR-0094）：" >&2
    echo "$hits" >&2
    fail=1
  fi
done

if [ "$fail" -ne 0 ]; then
  exit 1
fi
echo "error-reason-check: OK"
