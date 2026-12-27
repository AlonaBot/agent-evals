#!/bin/sh
# 从相同的 Agent 工作树对照独立入口与转发入口。仅执行离线计划。
set -eu
root=$(cd "$(dirname "$0")/../.." && pwd -P)
if [ -n "${CORE_DIR:-}" ]; then
    work=$(mktemp -d)
    trap 'rm -rf "$work"' EXIT
    core=$(cd "$CORE_DIR" && pwd -P)
    agent=$(cd "${AGENT_DIR:?set AGENT_DIR to the Agent worktree}" && pwd -P)
    (cd "$work" && GOWORK=off go work init "$core" "$agent")
    export GOWORK=$work/go.work
fi
cd "${AGENT_DIR:?set AGENT_DIR to the Agent worktree}"
export AGENT_DIR=$PWD AGENT_EVALS_DIR=$root
for spec in live-test roleplay-eval; do
    script=.agents/skills/alonabot-agent-$spec/run.sh
    case $spec in
        live-test) id=chat-reset ;;
        roleplay-eval) id=su-group ;;
    esac
    direct=$(sh "$root/$script" plan "$id" 2)
    forwarded=$(sh "$script" plan "$id" 2)
    for output in "$direct" "$forwarded"; do
        printf '%s\n' "$output" | grep " plan $id "
    done
    test "$(echo "$direct" | grep -E ' plan |^attempts=')" = "$(echo "$forwarded" | grep -E ' plan |^attempts=')"
done
