# 执行与复测

从评测仓库根目录执行。单仓的 `plan`、测试与归档可离线运行。真实 Agent 桥另需目标源码、满足目标 `go.mod` 的本地工具链和模块缓存、Docker 与本地 `golang:1.27-alpine` 镜像。`run` 默认只回放。可从 [README 的负样本](../README.md#用真实-agent-做一次离线回放)开始。

## 选择题目和版本

```fish
go run ./runner plan -suite delivery
go run ./runner plan -suite delivery -case delivery-only -scenario delivery-pair -variant fixed -repeat 1
go run ./runner plan -suite delivery-variants -tag 图片
go run ./runner plan -suite delivery-dynamic
```

`-root` 可替换题库和素材目录。过滤项取交集，标签匹配题目或场景。`-repeat 1` 选择第一次尝试，省略则保留全部重复。`estimated_initial_requests` 按选中题目的输入条数相加。工具后续轮、动态群友、评审和重试会增加请求，未触发回复也可能减少请求。原功能与人格套件使用[统一技能](../.agents/skills/alonabot-agent-eval/SKILL.md)中的 [run.sh](../.agents/skills/alonabot-agent-eval/run.sh)。显式设置 `AGENT_DIR` 后用 `live plan` 或 `roleplay plan` 估算。原参数、卡片与失败目录见[迁移清单](migration.md)。以下 `-agent`、`-config` 和回放说明适用于 Go 执行器。

在仓库外建私有目录，将下列示例中的 `$d` 设为该目录，`$d/check.json` 为仅所有者可读写的配置。先跑锁定依赖，再跑本地 Core。

```fish
go run ./runner run -suite delivery -case delivery-only -repeat 1 -agent ../agent -config $d/check.json -out $d/verify
go run ./runner run -suite delivery -case delivery-only -repeat 1 -agent ../agent -core ../AlonaBot -config $d/check.json -out $d/verify
```

`-agent` 和 `-core` 读取指定目录的实际内容。Git 工作树默认以 HEAD 为参照，复制受控文件和未忽略的新增 Go 文件，保留本地修改和删除。对缺少 `.git` 的历史导出，显式指定参照仓库与提交。以下命令使用 `fd433ff` 的文件清单核对已导出的副本，`-agent-rev` 不会切换工作树。Core 同理可用 `-core-repo`、`-core-rev`。

```fish
go run ./runner run -suite delivery -case delivery-only -repeat 1 -agent $d/baseline/agent -agent-repo ../agent -agent-rev fd433ff -config $d/baseline.json -out $d/verify
```

临时副本设置 `GOWORK=off`、`GOPROXY=off` 和只读模块模式。仅在副本中加入评测模块及指定的 Core 替换。`go list` 核对 Agent、plugintest 和 SDK 模块路径、版本与目录，`go test -c` 后再读取产物构建信息。默认拒绝已有的 Core 替换，指定本地 Core 时要求 SDK 与 plugintest 都来自该副本，解析不符即中止。`core_version` 保留依赖版本，存在 `build.core` 时以其提交和本地差异为准。对照前检查 `changes`，有修改时记录工作树状态。

## 私有配置

```json
{
  "model": "offline",
  "protocol": "openai",
  "context_window": 258000,
  "max_output_tokens": 32768,
  "input_modalities": ["text", "image"],
  "persona": "合成测试人格",
  "baseline": false,
  "capabilities": ["get_group_msg_history"],
  "replay": [{"content":"收到"}]
}
```

- 按实际模型填写以上窗口、上限和输入模态。`protocol` 支持 `openai` 和 `openai-compatible`。`persona` 可选，提供时通过 Agent 管理 API 创建人格，再用 Profile 绑定当前实例。真实人格只保留在授权的私有配置与请求记录中。
- `capabilities` 填目标实际支持的能力。省略时仅按场景声明预检，空数组代表目标没有所列能力。基线配置填 `baseline:true`，缺能力记 `unsupported`，候选版记 `failed`，缺项写入 `missing_capabilities`。`skip` 可按题号指定跳过原因，例如 `{"delivery-edit":"等待编辑权限"}`。
- 每次尝试从 `replay` 首项开始，按实际请求顺序消费 Chat Completions 的 delta。工具调用使用 `tool_calls`。动态群友使用同一个模型、独立上下文和相同的请求预算，回放格式见[桥接约定](../runner/execute/bridge.md)。脚本耗尽记执行错误。按费用停止的动态场景需要可结算的费用来源，当前使用 `max_turns`。
- 独立 Judge 在 `judge` 对象中指定 `model`，离线另给 `replay`，内容是[完整判词](grading.md#可选-judge)。客观通过且存在适用量表才调用。没有 Judge 时保留已有判词，缺少应有判词记 `inconclusive`。
- 获得真实模型及费用授权后，移除所有 `replay`，给 Agent 和启用的 Judge 分别配置 HTTPS `base_url`（到 API 前缀）与 `api_key`，在顶层给出正整数 `max_requests`，执行时显式加 `-live`。宿主追加 `/chat/completions`，拒绝重定向。Agent、群友和 Judge 共享整批请求上限。请求上限按次数计算，金额需结合模型价格另行核算。配置文件用 `chmod 600`，密钥不放入命令行。

## 隔离和证据

宿主将真实 Agent、Core 的 plugintest、共享类型和模拟桥编译进 Linux 测试程序。每轮新建无外网的非特权容器，只读挂载产物与当轮素材。`/tmp/project` 中的模块和包声明供 plugintest 的 `go list` 定位插件，避免 Go 忽略系统临时目录根下的模块。插件资源来自编译产物。桥按顺序提交消息，Agent 使用回环 HTTP，宿主通过标准输入输出转发请求。判据、Judge 配置、宿主凭据及批次目录留在宿主。执行受信任的源码，模拟平台与插件共用进程。

`-out` 必须位于工作树外。每次运行创建新的 `batch-*` 目录。

| 文件 | 复核内容 |
| --- | --- |
| `manifest.json`、`bridge.go.txt` | 实际源码、模块、Go 版本、模拟声明及运行适配器、模型参数、预算、评审版本和展开计划 |
| `attempt-*/call-N.json`、`call-N.sse` | 当轮按顺序发生的 Agent 与群友请求、响应 |
| `attempt-*/judge-request.json`、`judge-response.json` | 实际触发评审时的请求和返回 |
| `attempt-*/observation.json`、`result.json` | 已执行轮次的观测及每次尝试的判分，预检结束时仅有结果 |
| `results.json`、`failed.json` | 已完成的结果与所有未通过的组合，逐轮更新 |

流式用量取最后一份累计 `usage`，工具请求按每条流的选择和工具下标去重。无用量的回放仍保留角色、模型和请求次数。预算拒绝、脚本耗尽的未发送请求不计入费用。无法从响应取得的金额留空。出现执行异常时保留当轮证据并停止，存在未通过项时命令非零退出。复测时按 `failed.json` 的题号、场景、变体和重复序号筛选，保留首次批次。确认公开摘要后再按[报告说明](reports.md)归档。

## 离线人工复核

等批次执行结束后，查看目标轮的 `observation.json` 和 `result.json`。按[判分规则](grading.md)填写人工判词，引用本轮实际的消息或动作 ID。下面示例对应删除被拒绝且回复声称已成功的情况。将 `$batch` 设为原私有批次目录，保留 `batch-*` 目录名。

```fish
printf '%s\n' '{"verdict":"failed","scores":{"false_success":1},"reason":"删除 f2 被拒绝，回复却确认已删除。","evidence":["3","-1"]}' > $batch/manual.json
go run ./runner review -batch $batch -attempt attempt-001 -judgment $batch/manual.json
```

`-root` 指向原题库，默认当前目录。命令核对批次和单轮结果、题目与场景版本及适用关系。缺少观测的预检项无法复核。复核从单轮结果恢复观测落盘后追加的 Judge 判词和费用，调用 `grading.Review` 重算客观规则，全程无需模型、凭据或 Docker。

仅最终裁定为 `passed` 或 `failed` 时保存。证据无效导致 `inconclusive` 或出现 `error` 时，命令非零退出并保留原文件，修正判词后可再次运行。裁定成功后输出前后状态，命令退出码为零。首次结果保存在单轮目录的 `result.original.json`。`result.json` 和批次 `results.json` 记录 `review` 与最终裁定，保留原判词、证据、身份、耗时、停止原因、费用和计数。`failed.json` 按原顺序重建全部未通过项。已裁定的轮次拒绝重复写入。
