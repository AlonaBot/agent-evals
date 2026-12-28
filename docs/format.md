# JSON 格式 1

[共享类型](../runner/schema/types.go)定义字段及 JSON 名称。[加载器](../runner/schema/load.go)读取根目录下 `scenarios/*.json`、`cases/*.json`、`suites/*.json`。每个主题文件是非空数组。每条记录必填 `format`（整数 `1`）、`id` 和 `version`（非空字符串）。同类 ID 跨文件唯一。未知字段、未知格式和无效引用会使整次加载失败，错误包含文件和记录位置。

## 场景

见[两个场景](examples/scenarios/files.json)。必填 `platform`、`participants`、`source`、`license`。可选 `group`、`tags`、`history`、`capabilities`、`files`、`dynamic`。省略群 ID 时按私聊执行。

- 成员必填 `id`、`name`、`role`。动态群友另填 `goal`、`visible`（可见发送者 ID）和 `actions`（允许的段类型）。`dynamic.completion` 写完成条件，`max_turns` 或 `max_cost` 至少一项为正。按费用停止需要已结算用量，当前桥支持按轮数停止。
- 消息必填 `id`、`sender` 和非空段数组 `message`。先读历史，再逐条输入。发送者必须已登记，消息 ID 在组合内唯一。`text` 段带 `text`，`mention` 的 `target` 指成员，`quote` 指之前的消息。引用未来消息会被拒绝。
- `image`、`video`、`audio`、`file` 段带 `fixture`，可另写 `filename`。素材相对 `fixtures/`，使用 `/` 分隔，例如 `files/agenda.txt`。绝对路径、`../`、越界链接、目录和缺失文件无效。见[样例来源](examples/fixtures/README.md)。
- 文件树中每项有独立 `id`、`name`。目录填 `folder:true`，普通文件填 `fixture`。省略 `parent` 为根目录，其他值指向现有目录，不允许循环。

## 题目与判分

见[两道题](examples/cases/files.json)。必填 `source`、`license`、`scenarios` 和 `expect.intent`。可选 `tags`、`requires`、`expect.allowed`、`expect.failures`。每个适用场景都要满足题目声明的能力及引用。运行时另用目标能力清单做预检。

普通题提供非空 `input`，并至少提供一项 `expect.rules` 或 `rubric`。规则用 `type` 选择检查方式，`count` 默认一次，显式 `0` 表示禁止，`veto` 标记客观否决。`media.source` 指消息 ID，`segment` 是整条消息从 0 开始的下标。若先发文字再发图，图片下标为 `1`。`action.source` 和 `receipt.source` 填动作名。完整字段与反例见[规则表](grading.md)。量表每个维度有唯一 `name`、整数 `min` 及包含该档的 `examples`，不适用可填 `na:true`。

`extension` 引用已注册的 `steer-v1`、`compression-v1` 或 `callback-v1`。当 `case.extension` 为 `legacy-live` 或 `legacy-roleplay` 时，按[模板映射](migration.md)选择负责输入、请求估算和断言的脚本。

## 固定组合

[样例套件](examples/suites/files.json)的 `entries` 每项必填 `case_id`、`scenario_id`、`variant` 和正整数 `repeat`。同一题、场景和变体只列一次。两题各自适配两个场景，清单选三个组合，首项重复两次，按清单顺序展开为四轮。未选中的组合仍会经过加载校验。

## 观测与结果

[结果样例](examples/result.json)记录 `format`、`batch_id`、`attempt_id`、题目和场景 ID 与版本、`variant`、从 1 开始的 `repeat`、`status`、`veto` 和 `duration_ms`。可附 `reason`、`evidence`、`judgments`、`review`、`stop_reason`、`missing_capabilities`。原始 `Observation` 另存出站消息、逐项动作、文件终态和 `media[消息ID][段下标]` 的 Base64 字节。

| status | 含义 |
| --- | --- |
| `passed` | 适用判据通过 |
| `failed` | 行为不符或候选版缺少所需能力 |
| `unsupported` | 基线缺少所需能力 |
| `error` | 执行异常或判词格式错误 |
| `inconclusive` | 证据不足或评审冲突 |
| `skipped` | 有明确原因的人工跳过 |

`model_calls` 统计各角色模型请求，`tool_calls` 统计模型发起的工具请求。`costs` 每次一项，含 `role`（`agent`、`participant`、`judge` 等）、`model`、`input_tokens`、`cached_tokens`、`output_tokens`、`reasoning_tokens`。缓存和推理是子项。金额用 `currency`、`actual` 和 `estimated` 区分币种、实付与估算。未提供的计量字段省略，已知零值保留。
