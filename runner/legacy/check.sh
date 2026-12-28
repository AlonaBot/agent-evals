#!/bin/sh
# 用统一入口离线核对功能和人格的选题、重复次数及请求估算。
set -eu
root=$(cd "$(dirname "$0")/../.." && pwd -P)
script=$root/.agents/skills/alonabot-agent-eval/run.sh
agent=$(cd "${AGENT_DIR:?set AGENT_DIR to the Agent worktree}" && pwd -P)
export AGENT_DIR=$agent GOPROXY=off
if [ -n "${CORE_DIR:-}" ]; then
    work=$(mktemp -d)
    trap 'rm -f "$work/go.work" "$work/go.work.sum"; rmdir "$work"' EXIT
    core=$(cd "$CORE_DIR" && pwd -P)
    goroot=$(cd "$agent" && GOWORK=off go env GOROOT)
    (cd "$work" && GOWORK=off "$goroot/bin/go" work init "$core" "$agent")
    export GOWORK=$work/go.work
fi

check_plan() {
    output=$(sh "$script" "$1" plan "$2" 2) || { printf '%s\n' "$output" >&2; exit 1; }
    printf '%s\n' "$output" | grep -F " plan $2 ~$3"
    printf '%s\n' "$output" | grep -F "scenarios=1 estimated_requests=$3"
    printf '%s\n' "$output" | grep -Fx "$4"
}
check_plan live chat-reset 3 'attempts=2 total_estimate=6'
check_plan roleplay su-group 6 'attempts=2 original=1 turns=12 target_requests=12 judge_requests=2'
