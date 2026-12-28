# AlonaBot Agent 回归评测

用指定的 Agent 源码和 Core 运行群聊任务，检查实际发送的消息、媒体、操作回执和群文件终态。固定套件 `delivery` 包含 9 题 15 轮。`delivery-variants` 覆盖换序、插话、引用、权限和附件，`delivery-dynamic` 单独记录群友互动。

[统一评测技能](.agents/skills/alonabot-agent-eval/SKILL.md)涵盖固定回归、动态群友、判分归档以及原有功能和人格评测。

## 先看计划

在仓库根目录使用 Go 1.26 或更新版本。题库加载、计划、单元测试和报告只依赖标准库。

```fish
go run ./runner plan -suite delivery
go run ./runner plan -suite delivery -case delivery-only -repeat 1
go run ./runner plan -root docs/examples -suite files
env GOPROXY=off GOWORK=off go test ./...
go run ./cmd/report -check
```

## 用真实 Agent 做一次离线回放

准备同级 `../agent` 和 `../AlonaBot` 工作树、本地 Go 工具链及目标依赖缓存、Docker 和本地 `golang:1.27-alpine` 镜像。下面的合成回复故意只发文字，预期结果为 `failed`、`veto=true` 和非零退出码。若出现 `error`，查看私有批次中的 `observation.json`。

```fish
set d (mktemp -d)
printf '%s\n' '{"model":"offline","protocol":"openai","context_window":258000,"max_output_tokens":32768,"input_modalities":["text","image"],"replay":[{"content":"收到"}]}' > $d/check.json
chmod 600 $d/check.json
go run ./runner run -suite delivery -case delivery-only -repeat 1 -agent ../agent -core ../AlonaBot -config $d/check.json -out $d/verify
```

省略 `-core` 即沿用 Agent 锁定的 Core 和 SDK。每次运行创建独立私有批次。真实模型请求需要额外授权、配置和请求预算，详见[执行与复测](docs/execution.md)。

## 功能与人格计划

同一个[运行脚本](.agents/skills/alonabot-agent-eval/run.sh)按 `live` 或 `roleplay` 选择旧模板。显式指定被测 Agent 根目录，模式后的参数、估算与复跑方式见[迁移清单](docs/migration.md)。

```fish
set -lx AGENT_DIR (realpath ../agent)
set eval_script .agents/skills/alonabot-agent-eval/run.sh
sh $eval_script live plan chat-reset 1
sh $eval_script roleplay plan su-group 1
```

## 维护与查阅

- 从[格式与样例](docs/format.md)添加场景、题目和组合，按[判分说明](docs/grading.md)编写断言和评审量表。
- [报告归档](docs/reports.md)说明如何复核公开字段和重建图表。[历史索引](reports/README.md)按实际目标版本组织。
- 贡献前阅读[工作约定](AGENTS.md)。代码采用 [MIT](LICENSE)，素材授权见各自的来源说明。
