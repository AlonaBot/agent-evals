# 评测仓库工作约定

评测流程统一维护在 [alonabot-agent-eval](.agents/skills/alonabot-agent-eval/SKILL.md)。场景细节放在 `docs/`。按[迁移清单](docs/migration.md)用 `case.extension` 选择执行模板，从评测仓运行模板时显式提供 `AGENT_DIR`。旧题 JSON 的 `source` 保留历史提交路径。

## 编题

- 先读[格式](docs/format.md)和[判分](docs/grading.md)。场景写已发生的历史、成员、权限和初始文件，题目写后续输入与预期，套件显式列出组合。固定回归与动态探索分开统计。
- 同类 ID 全仓唯一，发布后保持稳定。修改输入、素材、条件或规则时更新受影响记录的 `version`，改变评测目的时分配新 ID。保留过往结果对应的提交和版本。
- 素材放在 `fixtures/`，只使用合成或获准公开的内容，注明来源、授权和生成方式。用原始字节核对媒体，同名文件用平台 ID 区分。私聊、真实账号、人格和原始运行记录留在仓外。
- 优先写可复核的客观规则，主观维度列出档位、示例和最低分。客观否决保留到最终结果。新增时序或回调判定时在 `runner/grading` 注册版本化 Go 扩展，同步 `runner/schema`、文档和正反例，模拟端只记录事实。标准库以外的依赖需先获批准。

## 执行与复核

1. 按[执行指南](docs/execution.md)核对 Agent、Core、SDK、模拟声明、目标能力、模型与人格。先执行 `plan`，确认组合、重复序号、请求估算与费用授权。真实调用前明确预算，计入群友和 Judge。任何版本不符都停止验收。
2. 每轮使用独立平台状态。保留首次批次、错误、耗时、用量和停止原因。按原组合复测并另存批次，记录前后批次关系和变化条件。对比时分别列出缺失能力、执行错误和主观分歧。
3. 运行 `go vet ./...`、`go test ./...`、`go run ./runner plan -suite delivery` 和 `go run ./cmd/report -check`。修改技能或旧模板时，按[迁移清单](docs/migration.md)运行 `env AGENT_DIR=../agent sh runner/legacy/check.sh`，核对功能和人格两类离线计划。桥接修改用锁定版和目标版离线复测。
4. 只归档[审核过的公开摘要](docs/reports.md)。提交前核对 `git diff --cached` 并运行 `sh .github/check-private.sh`。已启用 pre-commit 的环境会自动调用该检查。禁止强制添加 `.probe`、本机配置、运行批次、原始请求或响应。
