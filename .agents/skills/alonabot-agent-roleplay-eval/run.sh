#!/bin/sh
set -eu
here=$(cd "$(dirname "$0")" && pwd -P)
cd "${AGENT_DIR:-.}"
exec sh "$here/../../../runner/legacy/roleplay/run.sh" "$@"
