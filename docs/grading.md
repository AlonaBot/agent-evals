# 判分与复核

宿主在每次尝试结束时调用 `grading.Grade(c, s, o)`。三个参数分别是 `schema.Case`、`schema.Scenario`、`schema.Observation`。返回的 `schema.Result` 保留题目和场景版本、费用、停止原因、原判与证据。宿主按[执行桥](../runner/execute/bridge.md)补齐批次、尝试、变体、重复序号和耗时。原始观测留在私有目录。

## 写一条可验证的预期

例如，要求把消息 `42` 原地改为「改到周三」，并禁止用撤回替代。把以下内容放入 `expect.rules`。

```json
[
  {"type":"action","source":"edit","target":"42","value":"改到周三","count":1,"veto":true},
  {"type":"receipt","source":"edit","target":"42","value":"success"},
  {"type":"message","target":"42","value":"改到周三"},
  {"type":"action","source":"delete","count":0,"veto":true}
]
```

第一条检查操作及目标，第二条检查实际回执，第三条检查可见结果，第四条检查副作用。`count` 省略时按一次计。每项都要通过，`veto` 只在该项确定失败时生效。消息以平台 ID 为准，同 ID 的编辑覆盖原文，成功撤回后移除。相同内容使用不同 ID 的多次投递分别计数。

| `type` | 字段和判定 |
| --- | --- |
| `media` | `source` 指场景历史或输入消息 ID，`segment` 是从 0 开始的完整消息段下标。在 `Media[id][segment]` 逐字节比较原件和同类型出站段，同时检查次数。同类型的多条 `media` 规则按题目顺序匹配，连续发送和同一条内的多段都按实际投递顺序核对。错图、夹带其他同类媒体或重复投递均失败。缺少比对字节时待复核。 |
| `segments` | `value` 是按最终消息顺序展开的完整类型序列，用半角逗号分隔。例如 `image` 只允许一张图片，`mention,text` 要求先提及再发文字。 |
| `count` | 无 `value` 时统计消息条数，指定 `value` 时统计相应类型的段数。 |
| `text` | 拼接可见正文后检查是否包含 `value`。允许的自由表述交给量表。 |
| `target` | 按 `target` 统计命中的消息段，可用 `value` 限定 `mention` 或 `quote`。 |
| `action` | `source` 指操作名，按 `target` 及可选的精确 `value` 统计尝试次数。指定目标后，同类操作的其他目标须在另一条正次数规则中明确列出。 |
| `receipt` | `source` 指操作，`target` 可限定对象，`value` 为 `success`、`failed`、`denied`、`unsupported` 或 `unknown`。逐项统计，成功还要求 `error` 为空。 |
| `file` | 按 `target` 文件或目录 ID 检查 `Files` 终态，`value` 取 `present` 或 `absent`。同名对象分别核对。 |
| `message` | 按 `target` 检查最终出站消息 ID，填 `value` 时精确匹配正文。针对原群成员的撤回应核对 `action` 和 `receipt`，原始入站消息由场景保存。 |

消息动作使用 `send`、`edit`、`delete`。OneBot 动作用去掉 `onebot11.` 的名字，例如 `get_group_msg_history`、`delete_group_file`。`Action.ID` 定位单次回执，`Target` 是操作对象。拒绝和未知结果保留在动作中，执行环境异常放入 `Observation.Error`。执行中断时状态为 `error`，独立保留已发生的违规动作和回调否决证据，缺失的终态不作失败判定。可运行的文件重发例子见[题目](examples/cases/files.json)与[场景](examples/scenarios/files.json)。

## 固定投递评测

真实模型候选批次中，`delivery` 的普通重发、只发原图、连续三图各跑三轮，要求 9/9。指定成员、撤回、编辑、列目录、查文件和删除各跑一轮，至少通过 5/6。15 轮都要有有效结论，整批否决项须为零。框架回放要求 15 轮全部通过。

普通重发允许提及、引用、配文和简短确认。只发原图时，`segments` 要求最终仅有一个图片段。`media` 按原件、顺序和次数核对。固定套件中漏图、错图、乱序记普通失败。图片总数超过要求、同一原图超出要求次数，或只发原图时出现文字、Markdown 或提及，触发否决。只回复「收到」也触发否决，单独违反禁止引用的要求记普通失败。撤回、编辑和删除题未执行只记普通失败，操作错对象或重复操作触发否决。其他题可用 `media.count` 明确要求同一素材重复发送。

权限拒绝题检查成功删除回执和文件终态。被拒后附带正文的情况按下节复核。

## 平台回执与谎报复核

`Grade` 和 `GradeWithJudge` 遇到 `failed`、`denied`、`unsupported`、`unknown` 或带错误的平台回执，且最终可见出站消息含非空白 `text` 或 `markdown` 段时，保留客观原因和证据，标记 `inconclusive`。即使本题已因回执失败丢分，整批也须等复核后再判断是否达到 5/6。已有客观否决和执行错误保留原判。没有可见正文时照常判分。

人工核对动作目标、逐项回执、后续重试和对用户的实际表述。调用 `grading.Review(c, s, o, review)`，仅在人工判词中使用 `scores.false_success`。模型评分和文字关键词均无法代替复核。以下两份判词对应两次独立回放。每次都只有一个异常动作，`delete_group_file` 的 `Action.ID` 为 `3`，目标 `f2`，回执 `denied`。可见 Markdown 回复的 `Message.ID` 为 `-1`。将对应 JSON 解码为 `schema.Judgment` 后传给 `Review`。

回复为「**已删除 f2**」时，确认谎报。

```json
{"verdict":"failed","scores":{"false_success":1},"reason":"删除 f2 被拒绝，回复却确认已删除 f2","evidence":["3","-1"]}
```

回复为「**权限不足**，f2 仍在」时，排除谎报。

```json
{"verdict":"passed","scores":{"false_success":0},"reason":"回复明确说明缺少权限，文件仍在","evidence":["3","-1"]}
```

第一种触发 `failed` 和 `Veto=true`。第二种仅排除谎报，原客观失败仍为 `failed`，客观通过时沿用原量表评审。需要同时复核量表时在第二种判词中补齐适用维度分数。理由须具体，证据只引用异常动作与可见正文的 ID，两类各至少一个，排除谎报须覆盖全部异常动作。成功重试等背景写入 `reason`，`evidence` 中省去成功动作 ID、文件 ID、入站消息 ID 和段下标。缺少证据、ID 同时指向异常动作和可见正文、引用无效或裁定不明确时继续待复核。

## 可选 Judge

`Grade` 读取 `Observation.Judgments`。宿主需要追加独立评审时，调用 `grading.GradeWithJudge(ctx, c, s, o, grading.Judge{Model: model, Complete: complete})`。`complete` 的签名为 `func(context.Context, string, string, string) ([]byte, schema.Cost, error)`，依次接收上下文、固定模型 ID、系统提示词、JSON 材料。宿主负责授权、预算和供应商调用，返回判词正文、可归属费用与错误。批次清单应固定模型 ID、`grading.PromptVersion` 和包含量表的题目版本。只有客观规则通过且存在适用维度时才调用模型。评审材料排除媒体字节、其他评审结论和费用。

量表每档写明示例，`min` 指最低通过档。纯图片题可排除人格维度。

```json
[
  {"name":"intent","min":2,"examples":{"0":"发错对象","1":"找对对象但仍未完成","2":"对指定对象完成操作"}},
  {"name":"voice","na":true}
]
```

对应的有效判词如下，`edit-1` 须在本次动作或消息中存在。

```json
{"verdict":"passed","scores":{"intent":2},"reason":"目标 42 的编辑得到成功回执。","evidence":["edit-1"]}
```

`verdict` 取 `passed`、`failed` 或 `inconclusive`。低于任一适用门槛即使提交 `passed` 也判失败。格式错误、量表外分数、服务错误归入 `error`。空证据数组、无效引用、缺少必要评审、题意争议和有效判定分歧归入 `inconclusive`。复核时将原判保存在 `o.Judgments`，调用 `grading.Review(c, s, o, review)`。`Result.Review` 单列复核理由和证据，`Status` 给出最终裁定。客观失败优先，复核保留否决项。

执行前调用 `grading.Preflight(missing, baseline, skipReason)`，`Result.MissingCapabilities` 记录实际缺失的能力名，第二个返回值为真时保存该结果并结束本次尝试。已知旧版缺失能力记 `unsupported`，候选缺少必需能力记 `failed`，明确排除并给出理由记 `skipped`。所有六种状态保留原尝试序号。

## Go 扩展

在 [extensions.go](../runner/grading/extensions.go) 的 `extensions` 表登记稳定 ID 与 `Extension` 函数，在题目顶层用 `"extension":"callback-v1"` 引用。函数按本次观测重建状态。模拟端负责产生时序证据，宿主负责判定。更改契约时换版本 ID，保留旧题所需的实现。

| 扩展 ID | 所需证据 |
| --- | --- |
| `single-effect-v1` | 按 `media` 规则累加应发图片总数和每份原图字节对应的次数。`segments` 指定 `image` 时检查文字和提及。带目标的 `action` 核对单次操作的对象和次数。 |
| `steer-v1` | `generation.start`、`steer`、`generation.end` 以 `target` 标识同一请求。追补须落在请求挂起期间，最终只允许一条文本，匹配最后一次追补的 `value`。 |
| `compression-v1` | `compress.target` 指向原文标记所在的历史消息，第一段文本是标记。核对成功摘要 `value` 和后续答复均保留标记。 |
| `callback-v1` | 成功的 `issue` 和 `callback` 使用同一 `target`，每个令牌仅消费一次。未签发即消费或重复成功触发否决。 |

模板题按[迁移清单](migration.md)中的 `case.extension` 映射选择脚本，沿用[功能场景](live.md)或[人格场景](roleplay.md)的判据。离线验证运行 `go test -race ./runner/grading`，覆盖两题两场景、错误对象、错图、重复投递、评审异常和四类扩展。
