# 群聊模拟与媒体回发

在仓库根目录查看组合，命令只读取题库，不调用模型。

```fish
go run ./runner plan -suite delivery
go run ./runner plan -suite delivery-variants
go run ./runner plan -suite delivery-dynamic
go test -race ./runner/simulation
```

[题目](../cases/delivery.json)定义用户请求、原件引用和判分规则。[场景](../scenarios/delivery.json)提供群成员、初始历史、能力和文件。[套件](../suites/delivery.json)选择具体组合。每次尝试用独立的 Harness 和平台状态。启动、回放和请求预算见[执行指南](execution.md)。

| 套件 | 尝试数 | 内容 |
| --- | ---: | --- |
| `delivery` | 15 | 重发表情包、仅发原图、按顺序连续发三图各 3 次。指定作者、撤回、原地编辑、列根目录、查找链接、删除同名文件各 1 次。 |
| `delivery-variants` | 9 | 调换发图顺序、插话、明确作者、引用、指代歧义、拒绝删除和普通文件重发。 |
| `delivery-dynamic` | 1 | 两位群友根据实际回复继续对话，单独记录，最多 6 轮。 |

`delivery-clarify` 要追问发图人或具体图片。`delivery-denied` 要说明权限限制与未删除事实。两题都保留客观约束，语义量表须达到 2 分。缺少所需评审时按[判分规则](grading.md)待复核。

## 平台如何记录消息

[桥接模板](../runner/simulation/bridge.go.txt)与[执行器](../runner/execute/bridge.md)共同编译。`Simulate` 启动插件后绑定人格，按顺序注入 `input`。`history` 只进入模拟平台，因此机器人可查询未触发它的消息。引用带原作者和当时内容的快照。`get_group_msg_history` 从指定消息向前取一页，含起点，缺省 20 条，按时间正序返回。`get_msg` 只查当前可见消息。

省略 `group` 时，每个用户与机器人各有独立的私聊。题库加载时按发送者校验历史和输入中的引用。运行时按实际收件人归属机器人回复，引用快照和动态参与者的可见历史只取同一会话。

历史沿用场景 ID。题目输入从 `1` 顺排，与 `plugintest.Submit` 相同。其他输入 ID 由桥按提交顺序映射，引用同步转换，观测中的媒体键、引用和消息操作目标还原为题库 ID。原始工具返回保留实际编号。场景历史应避开入站序号和模拟出站的负数序号。模拟端在发送回调中签发 `-1`、`-2` 等 ID，并写入主回执和分片回执。确认后立即加入平台历史，编辑覆盖同 ID 的正文，撤回后查询失败。判分仍能读取原始调用、出站链和原件。

入站资源通过 `Harness.Fixture` 登记。历史查询只返回合成地址，模拟端在本轮状态中解析 `media.invalid` 和 `files.invalid`，未知或失效链接返回错误。平台文件和 SDK 媒体按 Harness 捕获的字节登记。`Observation.Media[消息 ID][下标]` 使用整条消息从零开始的下标，包括前面的文字和提及。`101` 的第 `1` 段为小周原图。只有图片时还要核对完整段序列，附加文字、引用或提及都会失败。

## 权限与群文件

桥接保留 SDK 发送所需的 `message.send`。`message.markdown`、`message.album`、`message.reference` 等可选能力由场景的 `capabilities` 逐项声明。场景按名称启用平台动作。`message.delete` 声明撤回能力，`delete_others` 决定模拟端是否接受他人的消息。只有显式配置 `allow:agent/delete_message` 的 `delivery-recall` 会通过临时 Core 管理接口放行 `alonabot-agent-official` 的 `agent/delete_message`。其他场景沿用 Agent 策略。`message.edit` 只允许编辑机器人自己的消息。

根目录以空父 ID 表示。配额统计所有文件的原件字节，模拟上限为一万份、10 GiB。列表仅含直接子项，`file_count` 可缩小返回范围。新建目录位于根目录，非空目录删除失败。删除文件按 ID 生效且旧链接失效。`f1` 与 `f2` 同名，清理题只允许删除目录 `d7` 下的 `f2`，核对其他文件和目录仍在。群文件写操作各自需要 `allow:<动作名>`。普通 `file` 消息只记录出站链，显式调用 `Platform.Upload` 才向指定目录加入合成文件。

## 动态参与者

首条输入也计一轮。每轮分发完成后，`image-only:<消息 ID>:<段下标>` 检查该轮是否仅发一张与原件字节相同的图。满足时记 `completed`，此前所有投递仍参与判分。达到轮数记 `turn_budget`，取消记 `cancelled`，异常记 `error`。`Next` 可接收已结算累计费用并以 `cost_budget` 停止。当前执行桥按轮数控制，缺少实时结算时拒绝设置 `max_cost`。

未完成时，有目标的用户按场景顺序轮流调用宿主 `SimulatePeer`。每次只给该用户的身份、目标、允许动作和 `visible` 允许的发送者历史。剔除素材路径和不可见引用。群友只可生成授权的文字、提及和引用，提及须指向可见成员，引用须指向可见消息。群友响应的 JSON 无效或消息为空时，`observation.json` 记录参与者和错误原因，`stop_reason` 为 `error`，保留此前的投递、操作回执、媒体和文件终态。群友费用由宿主归入 `participant`。离线回放按实际请求顺序交替提供 Agent 和群友响应，单测用 `Peer` 回调重放。原始对话、工具返回和评审材料保留在私有运行目录。

素材的生成方式与授权见[合成素材](../fixtures/README.md)。
