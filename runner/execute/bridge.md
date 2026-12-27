# 模拟与判分入口

`runner/simulation/bridge.go.txt` 以 `package eval_test` 与 [worker.go.txt](worker.go.txt) 一起编入目标 Agent 的 `eval/`。签名如下。

```go
func Simulate(t *testing.T, p *sdk.Plugin, config string, s schema.Scenario, input []schema.Message, fixtures string) schema.Observation
```

`schema` 的导入路径为 `github.com/AlonaBot/agent-evals/runner/schema`。桥接代码用 `plugintest.New(t).Plugin(p).Config(p, config)` 配置平台。在 `Start()` 之后、第一条消息之前调用 `BindPersona(t, h)`，`h` 为 `*plugintest.Harness`。使用默认 `plugintest.InstanceID`。`fixtures` 是容器内素材根路径。只提交当前可见的历史和消息，按顺序收集出站消息、操作回执、文件终态和媒体原始字节。每轮单独进程。

宿主先调用 `grading.Preflight`，按题目所需能力与场景、目标能力清单的差集处理，提前结束时保留 `MissingCapabilities`。执行后，配置了独立评审就调用 `grading.GradeWithJudge`，否则调用 `grading.Grade`。宿主按请求记录 `Costs`，将模型请求数和流中按选择及工具下标去重的工具请求数写入 `Result.ModelCalls` 与 `Result.ToolCalls`，补齐批次、尝试、题号、场景、变体、重复序号和耗时。参考 [共享类型](../schema/types.go) 与 [最小测试桥](testdata/bridge.go.txt)。

## 接入细节

- E4 直接使用传入的 `config`。模型协议、上下文长度、输出上限、输入模态由宿主私有 JSON 提供，联调值为 `openai`、`258000`、`32768`、`["text","image"]`。宿主 relay 接收 `/chat/completions`，容器内只使用回环地址和占位密钥。人格由 `BindPersona` 经管理 API 创建并绑定，场景不用传人格。若桥依赖 `simulation` 包，导入 `github.com/AlonaBot/agent-evals/runner/simulation`，宿主会复制该包的非测试 Go 文件。
- E4 和 E5 共用 `schema.Observation`。`Messages` 为实际出站，`Actions` 含逐项回执，`Files` 为终态。`Media[messageID][index]` 同时保留原图与出站媒体字节，下标按整条消息从 0 开始。场景历史和输入沿用题库消息 ID。工具错误留在 `Action.Error`，执行异常写 `Observation.Error`。
- E5 从 `Observation.Judgments` 读取评审，保留客观否决。宿主接收 `Result.Status` 为 `passed`、`failed`、`unsupported`、`error`、`inconclusive`、`skipped`。规则名称与 `Action.Type`、`Status` 的枚举请由判分和模拟两侧统一登记。

## 动态群友

E4 将已经筛选的历史传给 `SimulatePeer(t *testing.T, participant schema.Participant, history []schema.Message) schema.Message`。每次独立构造上下文，只传当前群友的身份、目标、允许动作和可见历史。返回值的 `Sender` 固定为 `participant.ID`，E4 分配 `ID` 并校验消息段、引用对象和动作权限。群友通过同一宿主、模型和请求预算调用，费用归为 `participant`。`replay` 数组按当轮 Agent 和群友的实际请求顺序交替消费，每个群友响应是一个 delta，例如

```json
{"content":"{\"message\":[{\"type\":\"mention\",\"target\":\"bot\"},{\"type\":\"text\",\"text\":\"是小周那张。\"}]}"}
```
