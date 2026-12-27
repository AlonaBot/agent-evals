#!/bin/sh
set -eu
# 强制添加的文件仍会进入索引，逐项按仓库自己的忽略规则检查。
paths=$(git ls-files --cached --ignored --exclude-from=.gitignore)
if [ -n "$paths" ]; then
  printf 'Remove private or generated files from the index:\n%s\n' "$paths" >&2
  exit 1
fi
# 外部配置即使改名也可能含有上游凭据。仅打印路径。
if git grep --cached -IlE '"(api_key|access_token|authorization)"[[:space:]]*:[[:space:]]*"[^"[:space:]]' -- '*.json' '*.jsonl'; then
  echo 'Review private fields in tracked JSON files.' >&2
  exit 1
else
  test "$?" -eq 1
fi
