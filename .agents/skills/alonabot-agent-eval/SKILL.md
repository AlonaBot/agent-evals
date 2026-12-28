---
name: alonabot-agent-eval
description: 评测 AlonaBot Agent 的群聊交付、动态多人互动、聊天与工具功能、记忆和人格。用于选择题库、估算请求、离线回放、授权实测、判分复核、失败复跑和版本对照归档。
---

# AlonaBot Agent 评测

从评测仓库根目录执行。先确认被测 Agent、Core 和 SDK 版本及工作树差异，按任务选择下表的一条路径。先看计划，再确认题号、重复次数、目标模型、人格及预算。真实请求需明确授权，费用包括群友、工具续轮、重试和评审。

| 任务 | 入口 | 查阅 |
| --- | --- | --- |
| 固定回归与变体 | `go run ./runner plan -suite delivery` 或 `-suite delivery-variants` | [题库格式](../../../docs/format.md)、[执行与复测](../../../docs/execution.md) |
| 动态群友 | `go run ./runner plan -suite delivery-dynamic` | [模拟规则](../../../docs/simulation.md) |
| 旧功能与记忆 | `run.sh live` | [选题、隔离、断言与复跑](references/live.md) |
| 旧人格与办事对照 | `run.sh roleplay` | [卡片、初判与人工复核](references/roleplay.md) |

## 固定与动态评测

1. 固定 `delivery` 共 9 题 15 轮。用 `-case`、`-scenario`、`-variant`、`-repeat` 缩小计划，保留原组合与序号。动态探索按可见历史和允许动作生成群友发言，单独统计，离线用脚本回放。
2. 按执行指南准备私有配置。用 `go run ./runner run` 复用计划选择，显式传 `-agent`、`-config`、`-out`。省略 `-core` 使用锁定依赖。先用 `replay` 验证，再按授权选择 `-live`。每轮检查实际动作、逐项回执、可见终态和媒体原件。
3. 按[判分规则](../../../docs/grading.md)保留客观否决。异常回执伴随可见正文时核查是否谎报成功，按实际动作和消息 ID 用 `go run ./runner review` 复核。区分能力缺失、执行错误与证据不足，保留首次结果和复测关联。
4. 按[归档指南](../../../docs/reports.md)审核公开摘要，核对版本与可比分母，用 `go run ./cmd/report -check` 验证。凭据、原始记录、卡片和真实对话留在私有目录。

## 旧功能与人格评测

显式设置 `AGENT_DIR`。两个模式共享[运行脚本](run.sh)，模式后的参数和旧模板判定沿用[迁移清单](../../../docs/migration.md)。相对路径从 Agent 根目录解析。

```fish
set -lx AGENT_DIR (realpath ../agent)
set eval_script .agents/skills/alonabot-agent-eval/run.sh
sh $eval_script live plan chat-reset 1
sh $eval_script roleplay plan su-group 1
```

按对应指南核对隔离环境和授权后，将 `plan` 换成 `run`，其余参数保持一致。按脚本首行目录查看 `summary`、`failed` 和原始日志，复跑用原目录替换选择参数。功能与人格分别沿用各自的判据和复核记录。
