#!/bin/sh
set -eu
case ${1:-} in
    live|roleplay) mode=$1; shift ;;
    *) echo 'usage: run.sh live|roleplay plan|run [selection] [repeat] [adapted-card] [original-card]' >&2; exit 2 ;;
esac
root=$(cd "$(dirname "$0")/../../.." && pwd -P)
cd "${AGENT_DIR:?set AGENT_DIR to the Agent worktree}"
exec sh "$root/runner/legacy/$mode/run.sh" "$@"
