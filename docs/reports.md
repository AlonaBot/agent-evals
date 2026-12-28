# 回归报告的归档与复核

[历史索引](../reports/README.md)按实际被测的 Agent 提交归档。[报告命令](../cmd/report/main.go)只读本地文件，使用 Go 标准库生成 Markdown、JSON 和静态 SVG。所有命令从评测仓库根目录执行。

## 离线重算

```fish
go test ./runner/report ./cmd/report
go run ./cmd/report -check
go run ./cmd/report
```

`-check` 只读，重新计算并逐字节检查预期文件。最后一条命令用已有 `reports/*/results.json` 重建页面和图表。归档为空时只生成索引。首次预览用 `-out` 指向私有目录。要对照已有批次，先把现有 `reports` 复制到预览目录。一次只运行一个写入进程，文件逐个替换。

## 导入执行器批次

保留[执行器](../runner/execute/batch.go)输出目录原名作为批次 ID。以下是配合 `-batch` 使用的私有审核文件示例。时间、适配器提交和条件代号均为示意，导入前按实替换。若采用已发布 SDK 且构建未记录本地 Core，另填 `core` 指向该版本的完整提交。

```json
{
  "batches": [{
    "time": "2026-12-27T12:00:00Z",
    "scope": "full",
    "stage": "framework",
    "adapter": "dddddddddddddddddddddddddddddddddddddddd",
    "parameters": "replay-v1",
    "persona": "synthetic-v1",
    "policy": "group-v1",
    "judge": "fixed-v1",
    "rules": "delivery-v1",
    "public": {
      "attempt-001": {
        "actions": "仅向原群重发指定图片一次",
        "intent": "重发上一位群友的图片",
        "dialogue": "小禾发图。小叶说，请把小禾的图再发一遍。",
        "basis": "核对图片来源、次数、附文和提及对象"
      }
    }
  }]
}
```

```fish
set private ~/eval-private
go run ./cmd/report -input $private/review.json -batch $private/batch-123 -out $private/preview
go run ./cmd/report -out $private/preview -check
```

`manifest.json` 提供实际 Agent、评测仓库和本地 Core 提交、修改标志、SDK 版本、模型、协议、上下文窗口、输出上限、输入类型、评审模型与提示词版本、基线标志和展开计划。`results.json` 提供[六态结果与成本](../runner/schema/types.go)。离线回放使用 `framework`，真实模型模拟平台使用 `model`。真实平台 `platform` 用独立审核输入。执行器批次缺少提交时先补齐可追溯的源码记录。批次的 `time` 使用 RFC3339，组件提交使用 40 位小写 Git ID。模型参数、人格、权限、Judge 与提示词版本、判分规则使用经核对的公开代号，条件改变时同步更换代号。

独立输入可在 `batches` 中提供多个[完整条目](../runner/report/archive.go)，补齐 `id`、`agent`、`core`、`evals`、`sdk`、`model`、`suite`、`suite_version`、`plan` 和 `results`。`plan` 使用 `Catalog.Expand` 的完整位置列表。每条结果的 `batch_id` 与批次一致，`attempt_id` 在批次内唯一。基线用 `is_baseline: true`，候选的 `baseline` 指向基线批次 ID。复测使用新 ID 和 `retest` 指向原批次，保留第一次失败。复测与其来源对照，若同时指定 `baseline`，仍以 `retest` 为本次对照。局部复测在 `plan` 中保留原重复序号，例如只复测第 2 次，就对照原批次第 2 次。原批次的全量成绩和结论保留。审核后将相同输入按顺序导入正式目录，去掉 `-out`，然后执行 `-check`。

## 版本与比较

顶层 `releases` 是维护者核对后的 Agent 标签到实际提交的映射。可单独用 `-input` 导入仅含 `releases` 的文件。`v0.7.0` 和 `v0.7.1` 共用 `v0.7.x`，分批计分。提交匹配后从 `next` 迁移，带未提交 Agent 修改的批次留在 `next`。更换适配器、模型或新增题目沿用原 Agent 系列。未测标签列为待测。重复批次、已登记标签改指和同一提交对应多个标签均报错。

`full` 记录全量，`partial` 只对照覆盖项，`dynamic` 单列探索。每个验证阶段独立展示。跨系列按评测集及版本、题目和场景版本、变体、重复位置、重点题、模型及参数、人格、权限、Judge、判分规则和阶段分组。每组取各系列最新完成全量的补丁，同补丁取最近批次。带未提交 Core 或评测仓库修改的批次退出趋势。两系列列数值，三系列起绘制趋势。同一评测集的相邻系列若更新了计划，另按相同模型、参数、人格、权限、Judge、评分规则和阶段选择各自最新完整批次。逐题列出新增、未覆盖及不可比项，只有题目和场景版本、变体、重复位置相同且判定完整的共同题进入对比图。共同题横条按行独立刻度，变化项以文字列明。多项改变时只解释组合表现。小样本仅反映该批次。

导入 [delivery](../suites/delivery.json) 全量批次时，在对应的评测仓提交下运行报告命令。命令用 `Catalog.Expand` 展开本地套件，核对套件版本和完整有序计划，包括每一题及场景的版本、变体和重复序号。已有批次按归档的 `plan`、`focus` 和结果复算，更新题库后仍可执行 `-check`。

真实模型候选要求 `delivery-resend`、`delivery-only`、`delivery-three` 各三轮，合计 9/9，其他六题至少 5/6，且整批零否决。框架回放要求全部通过。基线单列实测结果，真实平台单独验证。`passed` 且无否决计通过，普通 `failed` 计有效失败。`missing_capabilities` 保留缺失的能力名称，预检拦截的任务单列，候选缺能力即使其他题达到 5/6 也判验收失败。`unsupported` 单列能力缺失，`error` 和 `inconclusive` 计实跑但未判定，`skipped` 单列跳过。计划中缺失结果的位置标为未执行。全部保留计划分母，只有每个位置都有有效结果才构成完整回归。

## 费用与隐私

[费用记录](../runner/report/cost.go)按 `agent`、`judge`、`participant`、`other` 区分。每次失败、重试都保留独立记录。`actual` 优先，零表示已确认免费。估算需在批次 `prices` 中按 `role` 和 `model` 提供 `currency`、`source`、`effective`、`cached`、`reasoning`。两种子项口径均可选 `included` 或 `separate`。前者先从输入或输出扣除子项数量，再按子项费率计算。使用已核实的 `estimated` 或按每百万 Token 的 `input_rate`、`output_rate`、`cached_rate`、`reasoning_rate` 重算。不同币种、实扣和估算分别显示。订阅、套餐和本地推理缺价时只披露已知用量。覆盖按调用记录计。若 `model_calls` 超过已有模型记录数，差额逐次计入未知费用和 Token，`other` 单列。整项用量缺失时至少计一次未知。角色行只统计能归属的记录。全批费用覆盖完整才列每任务费用。费用图要求双方覆盖完整、各自只有一种金额口径且币种和口径一致。平均和最近秩 P50/P95 使用正耗时样本，附样本量。

公开归档只提取计划身份、版本与条件、状态、否决、耗时、费用及按尝试另填的 `public` 摘要。调用数直接取自结果的 `model_calls` 和 `tool_calls`，缺失时保留未知。`cause` 只填核实后的失败分类。真实人格、请求、聊天、媒体、回执、Judge 原文、凭据和本地路径留在工作树外。用批次和尝试 ID 关联私有 `failed`、`review.md`、`summary`、`comparison`、`inconsistent` 及原始证据。发布前人工复核所有代号、合成对话、动作、JSON、图表、链接和素材授权，并在 GitHub 浅色及深色模式核对显示。合成测试只验证生成流程。
