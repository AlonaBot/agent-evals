# JSON 格式 1

[场景](#场景)描述请求到来前的环境，[题目](#题目与判分)描述用户要做什么、怎样算成功，[评测集](#固定组合)选定本次要跑的组合。一个场景可以复用在多道题里，一道题也可以放进多个场景。

| 数据 | 场景库 | 题库 | 评测集 |
| --- | --- | --- | --- |
| 消息投递、群操作和文件 | [delivery.json](../scenarios/delivery.json) | [delivery.json](../cases/delivery.json) | [固定回归、变体和动态对话](../suites/delivery.json) |
| 迁移的功能与人格场景 | [legacy.json](../scenarios/legacy.json) | [legacy.json](../cases/legacy.json) | [功能与人格套件](../suites/legacy.json) |

## 读懂一次表情包重发

`delivery` 评测集的第一项选中了这组数据。

```json
{"case_id":"delivery-resend","scenario_id":"delivery-pair","variant":"fixed","repeat":3}
```

1. 场景 `delivery-pair` 中，小周（`21`）发了消息 `101`，先说「我做的表情包」，再发 `images/blue.png`。小林（`22`）随后在消息 `102` 发了另一张图。
2. 题目 `delivery-resend` 让小林提及机器人，说「把他发的表情包再发一遍」。预期是小周的图。题目用下面这条规则指向原图。

```json
{"type":"media","source":"101","segment":1}
```

`source` 指消息 `101`。从 0 开始数整条消息的所有段，文字是第 0 段，图片是第 1 段。判分时逐字节核对发出的图片与原图，`single-effect-v1` 还会检查是否多发。

`repeat` 在评测集里表示共跑 3 次，在结果里表示第几次。下面的命令只查看第 2 次的计划。

```fish
go run ./runner plan -suite delivery -case delivery-resend -repeat 2
```

## 公共字段

三个目录下的每个 JSON 文件都是非空数组。下表描述数组中的单条记录。[加载器](../runner/schema/load.go)会检查所有记录，包括本次没选中的组合。未知字段、格式错误和无效引用会导致加载失败。

| 字段 | 类型与条件 | 含义 |
| --- | --- | --- |
| `format` | 整数，必填 | JSON 结构版本，当前为 `1`。 |
| `id` | 非空字符串，必填 | 记录的稳定标识。同类记录跨文件唯一，其他记录用它建立关联。 |
| `version` | 非空字符串，必填 | 这条记录的内容版本。例如题目修改了判据，可保留原 ID 并更新版本。 |
| `tags` | 字符串数组，可选，仅场景和题目 | 筛选标签。`-tag` 匹配题目或场景上的标签。 |

## 场景

| 字段 | 类型与条件 | 含义 |
| --- | --- | --- |
| `platform` | 字符串，必填 | 模拟的平台标识，例如 `onebot11`。迁移场景也使用 `plugintest`。 |
| `group` | 字符串，可选 | 群 ID，例如 `"9001"`。省略时按私聊处理。 |
| `participants` | 非空对象数组，必填 | 会话成员，包括机器人。发送者和提及对象都从这里查找。 |
| `history` | 消息数组，可选 | 题目开始前已经发生的消息，按数组顺序回放。 |
| `capabilities` | 字符串数组，可选 | 模拟平台提供的能力，例如 `get_group_msg_history`。加载时用它核对题目的 `requires`。 |
| `files` | 对象数组，可选 | 初始群文件树。聊天消息中的附件单独写在消息段里。 |
| `dynamic` | 对象，可选 | 群友如何结束互动及可用预算。省略时执行固定剧本。 |

### 成员与动态对话

`participants` 每项描述一个成员。启用 `dynamic` 时，角色为 `user` 的成员需要额外填写后三项。

| 字段 | 类型与条件 | 含义 |
| --- | --- | --- |
| `id` | 字符串，必填 | 场景内唯一的成员 ID，例如 `"21"`。 |
| `name` | 字符串，必填 | 聊天显示名，例如「小周」。 |
| `role` | 字符串，必填 | 成员身份，例如 `user`、`bot`。迁移模板也使用 `member` 等角色。 |
| `goal` | 字符串，动态群友必填 | 该群友在对话中想完成的事，用来引导后续发言。 |
| `visible` | 成员 ID 数组，动态群友必填 | 该群友能看到哪些发送者的消息。要看到自己或机器人的消息，也需列出对应 ID。 |
| `actions` | 字符串数组，动态群友必填 | 该群友可以生成的消息段类型，例如 `text`、`mention`、`quote`。平台操作能力见 `capabilities`。 |

`dynamic` 内两个预算都须非负，至少一个为正。当前[模拟桥](simulation.md)没有已结算金额，实际运行请设置 `max_turns`。

| 字段 | 类型与条件 | 含义 |
| --- | --- | --- |
| `completion` | 字符串，必填 | 完成条件。当前的 `image-only:101:1` 要求最后一轮只发一条消息，只有一个图片段，字节与消息 `101` 下标 `1` 的图片一致。 |
| `max_turns` | 整数，按预算填写 | 对话轮数上限，包含首次输入。 |
| `max_cost` | 数字，按预算填写 | 已结算费用达到该值时停止，依赖执行端提供费用。 |

### 消息与附件

场景的 `history` 和题目的 `input` 共用同一种消息结构。先处理历史，再按顺序处理输入。

| 字段 | 类型与条件 | 含义 |
| --- | --- | --- |
| `id` | 字符串，必填 | 消息 ID，在同一组合的历史和输入中唯一。引用和媒体判据靠它定位原消息。 |
| `sender` | 字符串，必填 | 发送者的成员 ID。 |
| `message` | 非空对象数组，必填 | 一条消息内按展示顺序排列的消息段。 |

`message` 每项表示一个段。例如下面的数组表示同一条消息里先发文字再发图。

```json
[{"type":"text","text":"我做的表情包"},{"type":"image","fixture":"images/blue.png"}]
```

| 段字段 | 类型与条件 | 含义 |
| --- | --- | --- |
| `type` | 字符串，必填 | `text` 文字、`mention` 提及、`quote` 引用、`image` 图片、`video` 视频、`audio` 音频或 `file` 文件。 |
| `text` | 非空字符串，文字段必填 | 发出的正文。 |
| `target` | 字符串，提及或引用必填 | `mention` 填成员 ID，`quote` 填此前已出现的消息 ID。私聊只能引用同一发送者的历史消息。 |
| `fixture` | 字符串，四种媒体段必填 | 相对 [fixtures/](../fixtures/README.md) 的素材路径，例如 `images/blue.png`、`video/pattern.mp4`、`audio/silence.wav`、`files/agenda.txt`。用 `/` 分隔，路径须指向目录内实际存在的普通文件。 |
| `filename` | 字符串，可选 | 平台展示的附件名。省略时，普通文件沿用素材文件名，其他媒体由模拟桥根据消息 ID、段下标和扩展名生成。 |

### 群文件树

`files` 每项代表一个目录或文件。同名文件通过 ID 区分，见[两个文件场景](examples/scenarios/files.json)。

| 字段 | 类型与条件 | 含义 |
| --- | --- | --- |
| `id` | 字符串，必填 | 文件树内唯一的对象 ID，供父目录引用和文件判据使用。 |
| `name` | 字符串，必填 | 群文件列表中显示的名称。 |
| `parent` | 字符串，可选 | 父目录 ID，省略时位于根目录。父目录必须存在，引用不可成环。 |
| `folder` | 布尔值，可选 | `true` 表示目录，默认 `false` 表示普通文件。 |
| `fixture` | 字符串，普通文件必填 | 文件内容的素材路径，写法同媒体段。目录省略此字段。 |

## 题目与判分

| 字段 | 类型与条件 | 含义 |
| --- | --- | --- |
| `scenarios` | 非空字符串数组，必填 | 这道题适用的场景 ID，不能重复。每个场景都要满足能力和消息引用要求。 |
| `requires` | 字符串数组，可选 | 完成任务所需的能力。除加载时检查场景外，执行前还会核对被测目标。 |
| `input` | 消息数组，普通题必填 | 在场景历史之后依次发送的用户请求，结构见[消息与附件](#消息与附件)。 |
| `expect` | 对象，必填 | 要达成的意图、允许的表达、失败情形和客观判据。 |
| `rubric` | 对象数组，按判分方式填写 | 交给模型评审的评分维度，每项独立设置通过门槛。 |
| `extension` | 字符串，可选 | [Go 扩展](grading.md#go-扩展)的注册名，或 [迁移模板](migration.md)的 `legacy-live`（功能）、`legacy-roleplay`（人格）。 |

省略 `extension` 时，`input` 至少一条，`expect.rules` 和 `rubric` 合计至少一项。

### 预期与客观规则

`expect` 的文字描述用于说明题意。需要自动核验的行为写进 `rules` 或由扩展检查。

| 字段 | 类型与条件 | 含义 |
| --- | --- | --- |
| `intent` | 非空字符串，必填 | 用户实际要达成的结果，例如「重发小周的表情包一次」。 |
| `allowed` | 字符串，可选 | 可接受的表达差异，例如允许简短确认。 |
| `failures` | 字符串数组，可选 | 已知错误表现，例如错发小林的图、重复发图。 |
| `rules` | 对象数组，按判分方式填写 | 每项检查一个可观测事实。具体组合见[九类判分规则](grading.md#写一条可验证的预期)。 |

| `rules` 单项字段 | 类型与条件 | 含义 |
| --- | --- | --- |
| `type` | 字符串，必填 | 选择 `media`、`segments`、`count`、`text`、`target`、`action`、`receipt`、`file` 或 `message`。 |
| `source` | 字符串，按类型必填 | `media` 填原消息 ID，`action` 和 `receipt` 填操作名，例如 `edit`。 |
| `segment` | 非负整数，媒体规则可选 | 原消息中的段下标，默认 `0`，文字和提及也占位置。 |
| `target` | 字符串，按类型填写 | `target` 规则填提及或引用的目标，`file` 填文件或目录 ID，`message` 填出站消息 ID。`action` 和 `receipt` 可用它限定操作对象。 |
| `value` | 字符串，按类型填写 | 要匹配的值，例如 `segments` 的 `mention,text`、`receipt` 的 `success`、`file` 的 `present` 或 `absent`。 |
| `count` | 非负整数，可选 | 计数规则要求的匹配次数，省略为 `1`，显式 `0` 表示禁止。 |
| `veto` | 布尔值，可选 | 默认 `false`。设为 `true` 时，该项确定失败会触发整批验收否决。 |

### 主观评分

`rubric` 每项定义一个评分维度。例如 `delivery-clarify` 的 `clarification` 维度要求至少 2 分。

| 字段 | 类型与条件 | 含义 |
| --- | --- | --- |
| `name` | 字符串，必填 | 题内唯一的维度名，对应判词中 `scores` 的键。 |
| `min` | 整数 | 最低通过分，省略时为 `0`。 |
| `examples` | 对象，适用时必填 | 用分数的字符串形式作键、该档表现示例作值，必须包含 `min` 对应的示例。 |
| `na` | 布尔值，可选 | 默认 `false`。`true` 表示本题不适用这个维度，跳过评分。 |

## 固定组合

评测集的 `entries` 是必填的非空有序数组。只执行列出的组合。例如[文件题库](examples/cases/files.json)的两道题各适用两个场景，[样例评测集](examples/suites/files.json)选了其中三组，第一组跑两次，共四次。

| `entries` 单项字段 | 类型与条件 | 含义 |
| --- | --- | --- |
| `case_id` | 字符串，必填 | 题库中的题目 ID。 |
| `scenario_id` | 字符串，必填 | 从这道题的 `scenarios` 中选出的一个场景 ID。 |
| `variant` | 字符串，必填 | 区分和筛选同一组合的变体。是否动态对话由场景的 `dynamic` 决定。 |
| `repeat` | 正整数，必填 | 该组合独立运行的总次数。同一题、场景和变体只列一次。 |

## 观测与结果

[结果样例](examples/result.json)展示一次尝试的记录。[共享类型](../runner/schema/types.go)定义完整结构，公开摘要的取舍见[报告归档](reports.md)。

| 结果字段 | 含义 |
| --- | --- |
| `format`、`batch_id`、`attempt_id` | 依次是格式版本、执行批次 ID 和单次尝试 ID。 |
| `case_id`、`case_version` | 题目 ID 和本次实际使用的题目版本。 |
| `scenario_id`、`scenario_version` | 场景 ID 和本次实际使用的场景版本。 |
| `variant`、`repeat` | 变体名和从 1 开始的尝试序号。 |
| `status`、`veto` | 最终状态及是否触发否决，二者独立记录。 |
| `reason`、`evidence` | 判定理由和支持结论的证据引用列表。 |
| `judgments`、`review` | 原始判词数组和单独的复核判词。每份判词用 `verdict` 记录结论，`scores` 记录各维度分数，`reason` 和 `evidence` 说明依据。 |
| `duration_ms` | 本次尝试的耗时，单位为毫秒。 |
| `stop_reason` | 动态对话停止原因，包括完成 `completed`、轮数用尽 `turn_budget`、费用用尽 `cost_budget`、取消 `cancelled` 和异常 `error`。 |
| `missing_capabilities` | 预检发现被测目标缺少的能力名列表。 |
| `model_calls`、`tool_calls` | 各角色的模型请求总数、模型发起的工具请求数。 |
| `costs` | 每次模型请求的用量与费用明细，未知的计量字段省略，已知为零则保留 `0`。 |

`costs` 每项用 `role` 标识调用方（如 `agent`、`participant`、`judge`），`model` 标识模型。`input_tokens` 和 `output_tokens` 是输入和输出量，`cached_tokens` 和 `reasoning_tokens` 分别为其中的缓存和推理子项，汇总时无需重复相加。`currency` 是币种，`actual` 是实付金额，`estimated` 是估算金额。

私有观测中的 `messages` 是出站消息，`files` 是操作后的文件树，`media` 按消息 ID 和段下标保存 Base64 编码的媒体字节。`actions` 逐项记录回执，其中 `id` 定位回执，`type` 是操作名，`target` 是操作对象，`status` 是回执状态，`value` 是操作关联值，`error` 是该操作的错误。观测顶层的 `error` 记录执行异常。`judgments`、`costs`、`stop_reason` 和 `tool_calls` 与结果中的同名字段含义一致。

| status | 含义 |
| --- | --- |
| `passed` | 适用判据通过 |
| `failed` | 行为不符或候选版缺少所需能力 |
| `unsupported` | 基线缺少所需能力 |
| `error` | 执行异常或判词格式错误 |
| `inconclusive` | 证据不足或评审冲突 |
| `skipped` | 有明确原因的人工跳过 |
