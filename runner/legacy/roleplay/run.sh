#!/bin/sh
set -eu
LIVE_CASES=$(cd "$(dirname "$0")" && pwd -P)
export LIVE_CASES
# 在检查相对卡片路径前进入 Agent，传给共用脚本的路径须为绝对路径。
if [ -n "${AGENT_DIR:-}" ]; then
    cd "$AGENT_DIR"
    export AGENT_DIR="$PWD"
fi
export LIVE_FISH='' LIVE_ORIGINAL=''
if [ -f "${4:-}" ] && [ -s "$4" ]; then export LIVE_FISH=1; fi
if [ -f "${5:-}" ] && [ -s "$5" ]; then export LIVE_ORIGINAL=1; fi
export ROLE_CARD=${4:-} ROLE_ORIGINAL=${5:-}
exec sh "$LIVE_CASES/../live/run.sh" "${1:?plan or run}" "${2:-all}" "${3:-3}"
