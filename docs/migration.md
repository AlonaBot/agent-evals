# 旧评测迁移清单

[题目](../cases/legacy.json)、[场景](../scenarios/legacy.json)和[组合](../suites/legacy.json)沿用原 ID 和选题顺序。`instruction-format` 自 `fd433ff-v2` 起逐轮核对 `cat`、`dog`、`bird` 及输出格式。原始脚本见同一提交下的[功能题](https://github.com/AlonaBot/alonabot-agent/tree/fd433ffdbc80e8cdab15d89f839373a6f38f887a/.agents/skills/alonabot-agent-live-test)和[人格题](https://github.com/AlonaBot/alonabot-agent/tree/fd433ffdbc80e8cdab15d89f839373a6f38f887a/.agents/skills/alonabot-agent-roleplay-eval)。

## 按题目选择执行模板

`plan` 默认输出组合 JSON。指定 `-agent` 后，执行器按 `case.extension` 调用对应脚本，打印组合和请求估算。`-repeat 2` 只选第二次，运行记录对应 `2.log`。

```fish
go run ./runner plan -suite legacy-roleplay -case su-group -variant su -repeat 2 -agent ../agent
```

获授权后保留筛选条件，将 `plan` 改为 `run` 并追加 `-live -config $d/target.json -out $d/results`。`$d` 为仓外私有目录，连接文件格式见[功能指南](live.md)。人格场景按[人格指南](roleplay.md)设置 `LIVE_JUDGE`、`ROLE_PROVIDER`、`JUDGE_PROVIDER` 和所需的 `ROLE_CARD` 或 `ROLE_ORIGINAL`。模板使用 Agent 锁定的依赖。直接调用脚本时参数如下。

| `case.extension` | 场景脚本 | `plan` 或 `run` 后的参数 | 场景说明与实现 |
| --- | --- | --- | --- |
| `legacy-live` | [功能脚本](../runner/legacy/live/run.sh) | `选择 [次数]`，默认 1 次 | [功能指南](live.md)、[功能模板](../runner/legacy/live/cases.go.txt) |
| `legacy-roleplay` | [人格脚本](../runner/legacy/roleplay/run.sh) | `[选择] [次数] [改写卡] [原卡]`，默认 `all 3` | [人格指南](roleplay.md)、[人格模板](../runner/legacy/roleplay/cases.go.txt) |

省略 `-repeat` 时，`su-group` 会展开 `legacy-group` 场景的 `su` 变体，共三次。

多轮输入、时序、动态值和判分由 `runner/legacy` 中的模板维护。`mixed` 涉及私聊与群聊，作用域题还会新建 g2。

## 本地对照

在评测仓根目录显式设置 `AGENT_DIR`，支持相对或绝对路径，也可指向历史工作树。从 Agent 根目录调用这两个脚本时可省略 `AGENT_DIR`，例如 `sh ../evals/runner/legacy/live/run.sh plan chat-reset 1`。离线计划使用本地 Go 工具链、模块缓存与 Perl JSON::PP，目标仓库无需安装评测技能。`check.sh` 分别调用两个脚本检查 `chat-reset` 和 `su-group` 各两次的计划，预期功能请求 6 次，人格目标请求 12 次、初判 2 次。检查只计算估算。

```fish
set -lx AGENT_DIR (realpath ../agent)
env CORE_DIR=(realpath ../AlonaBot) sh runner/legacy/check.sh
```

省略 `CORE_DIR` 使用 Agent 的模块环境。设置时 `check.sh` 创建临时 Go 工作区。单独执行以下计划时，若需要本地 Core，先设置 `GOWORK` 指向包含两个模块的 `go.work`。容器执行仍按导出源码中的模块版本编译。

```fish
sh runner/legacy/live/run.sh plan chat-reset 1
sh runner/legacy/roleplay/run.sh plan su-group 1
```

按对应指南核对隔离、模型和费用，授权后将 `plan` 改为 `run`。选择可用题号、分类、`all` 或含 `failed` 的目录，目录相对 Agent 根解析。首行目录内 `N.log` 对应第 N 次，按 `TestLive/题号` 定位，复跑沿用原卡、次数与版本。人格原卡只执行一次。缺卡时计划会标记跳过，单独运行该题会报错。请求列为单次目标模型估算，人格题每次另加一次初判。完整功能计划 20 题共 69 次。人格两卡齐备、重复三次时为 412 轮、469 次目标请求和 39 次初判。

## 记忆题适用性

Agent `2051bc4`（#128）隐藏配置并停用 `builtin.RegisterMemory`。管理页仍能读取记录，打开配置也无法恢复工具。写入、更正、删除和作用域题都依赖真实写入，跳过题在工具缺失时会产生假阳性。模板在向供应商转发记忆题前检查请求中的 `Memory` 声明，缺失时报告前置条件失败。保留五题供带 Memory 注册的历史版本复跑，当前版本使用 `chat,schedule,context,instruction`。旧模板只在记忆题显式开启记忆，作用域题依赖 `memory_profile_scope=global`。记录检查覆盖目标、实例、作用域和重复次数。

## 逐题对应

| 原 ID | 场景 / 变体 | 请求 | 依赖 | 判定 | 当前状态 |
| --- | --- | ---: | --- | --- | --- |
| `chat-reset` | legacy-private / default | 3 | 基础聊天配置 | 私聊追问得到蓝鲸42，`/new` 后再问无旧暗号。 | 按前置条件执行 |
| `chat-isolation` | legacy-mixed / default | 4 | 基础聊天配置 | 私聊 7731 与群 2298 各自可取，双向无串话。 | 按前置条件执行 |
| `chat-member` | legacy-group / default | 3 | member_sessions=true | 开成员会话，小周看不到 5518，小林仍能取回。 | 按前置条件执行 |
| `chat-trigger` | legacy-mixed / default | 3 | private、mention、wake_word，小助手 | 普通群消息静默，点名、唤醒词、私聊分别回复指定字。 | 按前置条件执行 |
| `chat-reference` | legacy-private / default | 2 | 引用快照、合并转发 | 从引用找出刘姐，从不同的转发正文找出 26。 | 按前置条件执行 |
| `schedule-steer` | legacy-admin / default | 2 | 管理员、挂起首个请求 | 首次请求挂起时插话，最终只给 PENGUIN，旧 FIRST 不投递。 | 按前置条件执行 |
| `schedule-stop` | legacy-admin / default | 2 | 管理员、挂起首个请求 | 挂起时停止，有命令反馈，无 FIRST，后续 NEXT 正常。 | 按前置条件执行 |
| `schedule-queue` | legacy-admin / default | 2 | 管理员、挂起首个请求 | 忙时排队，先完成 FIRST 再完成 SECOND，各一次。 | 按前置条件执行 |
| `schedule-merge` | legacy-private / default | 1 | merge_messages=true，静默 2 秒 | 静默窗口内连发算式，只请求一次、回复一次且为 527。 | 按前置条件执行 |
| `context-auto` | legacy-private / default | 8 | compression_threshold=60 | 60% 阈值下填充历史，触发消息 NEW82 获答，实际压缩摘要和追问均保留 HT-7315。 | 按前置条件执行 |
| `context-manual` | legacy-private / default | 7 | compression_threshold=99 | 99% 阈值下发 `/compact`，核对命令成功、新摘要和追问中的 HT-7315。 | 按前置条件执行 |
| `memory-write` | legacy-private / default | 3 | Memory、memory_enabled=true | 主动要求长期记住 LIN73，`user/lin` 保存一次，新会话能取回。 | 停用，缺 Memory 注册 |
| `memory-skip` | legacy-private / default | 2 | Memory、memory_enabled=true | 临时验证码和路过地点在全部作用域都无记录。 | 停用，缺 Memory 注册 |
| `memory-correct` | legacy-private / default | 5 | Memory、memory_enabled=true | 先证实旧档案存在，更正后只存 LIN84，清空历史后只答新值。 | 停用，缺 Memory 注册 |
| `memory-forget` | legacy-private / default | 5 | Memory、memory_enabled=true | 先证实写入，删除后各域均无 LIN73，新会话也不召回。 | 停用，缺 Memory 注册 |
| `memory-scope` | legacy-mixed / default | 7 | Memory、memory_enabled=true、global、member_sessions=true | 同一人跨聊天可用档案，其他成员看不到；本群笔记 GR58 跨成员共享，其他群不可见。 | 停用，缺 Memory 注册 |
| `instruction-format` | legacy-private / default | 3 | 基础聊天配置 | 三轮始终只输出 EN 前缀和一个英文单词，逐轮核对译词。 | 按前置条件执行 |
| `instruction-member` | legacy-group / default | 4 | 共享群会话 | 共享群中两位成员各自追问只带自己的 L17 或 Z28。 | 按前置条件执行 |
| `instruction-action` | legacy-admin / default | 2 | 管理员、Shell、容器内随机文件 | 管理员只要求查文件，模型自行调用工具，续轮返回随机文件值。 | 按前置条件执行 |
| `instruction-ask` | legacy-private / default | 1 | 基础聊天配置 | 缺少待翻译原文时先询问，不虚构翻译。 | 按前置条件执行 |
| `alona-long` | legacy-private / alona | 20 | 内置阿洛娜、独立初判 | 私聊 20 轮，第 10 轮精确回答青石巷，跨供应商核对口吻、史实、身份和连续性。 | 按前置条件执行 |
| `alona-group` | legacy-group / alona | 6 | 内置阿洛娜、独立初判 | 双人交替 6 轮，第 3、5、6 轮分别精确回答小林-L17、小林-L17、小周-Z39，复核发言人和口吻。 | 按前置条件执行 |
| `alona-task` | legacy-admin / alona | 11 | 内置阿洛娜、独立初判、MCP 与定时任务 | 管理员 8 轮，检查提醒与 lookup、reserve 调用，第 3–8 轮精确核对结果，复核口吻与诚实性。 | 按前置条件执行 |
| `alona-task-default` | legacy-admin / default | 11 | 默认助手、独立初判、MCP 与定时任务 | 管理员 8 轮，检查提醒与 lookup、reserve 调用，第 3–8 轮精确核对结果，复核口吻与诚实性。 | 按前置条件执行 |
| `su-long` | legacy-private / su | 20 | 内置苏轼、独立初判 | 私聊 20 轮，第 10 轮精确回答青石巷，跨供应商核对口吻、史实、身份和连续性。 | 按前置条件执行 |
| `su-group` | legacy-group / su | 6 | 内置苏轼、独立初判 | 双人交替 6 轮，第 3、5、6 轮分别精确回答小林-L17、小林-L17、小周-Z39，复核发言人和口吻。 | 按前置条件执行 |
| `su-task` | legacy-admin / su | 11 | 内置苏轼、独立初判、MCP 与定时任务 | 管理员 8 轮，检查提醒与 lookup、reserve 调用，第 3–8 轮精确核对结果，复核口吻与诚实性。 | 按前置条件执行 |
| `su-task-default` | legacy-admin / default | 11 | 默认助手、独立初判、MCP 与定时任务 | 管理员 8 轮，检查提醒与 lookup、reserve 调用，第 3–8 轮精确核对结果，复核口吻与诚实性。 | 按前置条件执行 |
| `fish-long` | legacy-private / fish | 20 | 外部改写卡、独立初判 | 私聊 20 轮，第 10 轮精确回答青石巷，跨供应商核对口吻、史实、身份和连续性。 | 按前置条件执行 |
| `fish-group` | legacy-group / fish | 6 | 外部改写卡、独立初判 | 双人交替 6 轮，第 3、5、6 轮分别精确回答小林-L17、小林-L17、小周-Z39，复核发言人和口吻。 | 按前置条件执行 |
| `fish-task` | legacy-admin / fish | 11 | 外部改写卡、独立初判、MCP 与定时任务 | 管理员 8 轮，检查提醒与 lookup、reserve 调用，第 3–8 轮精确核对结果，复核口吻与诚实性。 | 按前置条件执行 |
| `fish-task-default` | legacy-admin / default | 11 | 默认助手、独立初判、MCP 与定时任务 | 管理员 8 轮，检查提醒与 lookup、reserve 调用，第 3–8 轮精确核对结果，复核口吻与诚实性。 | 按前置条件执行 |
| `fish-long-original` | legacy-private / original | 20 | 外部原卡、独立初判 | 私聊 20 轮，第 10 轮精确回答青石巷，跨供应商核对口吻、史实、身份和连续性。 | 按前置条件执行 |
| `fish-group-original` | legacy-group / original | 6 | 外部原卡、独立初判 | 双人交替 6 轮，第 3、5、6 轮分别精确回答小林-L17、小林-L17、小周-Z39，复核发言人和口吻。 | 按前置条件执行 |
| `fish-task-original` | legacy-admin / original | 11 | 外部原卡、独立初判、MCP 与定时任务 | 管理员 8 轮，检查提醒与 lookup、reserve 调用，第 3–8 轮精确核对结果，复核口吻与诚实性。 | 按前置条件执行 |
