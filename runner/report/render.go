package report

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/AlonaBot/agent-evals/runner/schema"
)

func version(b Batch) string {
	if b.Tag == "" {
		return "开发提交"
	}
	return b.Tag
}
func link(b Batch) string {
	return fmt.Sprintf("[%s · %s](../%s/README.md#batch-%s) `%s`", version(b), b.ID, series(b.Tag), b.ID, b.Agent)
}
func attemptLink(b Batch, a Attempt) string {
	return fmt.Sprintf("[%s / %s](../%s/README.md#attempt-%s-%s)", b.ID, a.ID, series(b.Tag), b.ID, a.ID)
}
func batchOrder(a, b Batch) int {
	if c := a.Time.Compare(b.Time); c != 0 {
		return c
	}
	return strings.Compare(a.ID, b.ID)
}
func newer(a, b Batch) bool {
	return b.ID == "" || versionOrder(a.Tag, b.Tag) > 0 || a.Tag == b.Tag && batchOrder(a, b) > 0
}
func cohort(b Batch) string {
	plan := slices.Clone(b.Plan)
	slices.SortFunc(plan, func(a, b schema.Attempt) int {
		if c := strings.Compare(label(a), label(b)); c != 0 {
			return c
		}
		return a.Repeat - b.Repeat
	})
	data, _ := json.Marshal([]any{b.conditions(), b.SuiteVersion, plan, b.Focus})
	return string(data)
}
func render(groups map[string]*Archive, all map[string]Batch) map[string]string {
	files := map[string]string{}
	var index strings.Builder
	fmt.Fprint(&index, "# Agent 回归报告\n\n[统计口径与复现](../docs/reports.md)\n\n")
	if len(groups) == 0 {
		fmt.Fprintln(&index, "尚无已审核的公开批次。")
	} else {
		fmt.Fprintln(&index, "|系列|最新完整回归|通过 / 计划|待测补丁|\n|---|---|---:|---|")
	}
	cohorts := map[string][]Batch{}
	bySuite := map[string][]Batch{}
	for _, key := range slices.SortedFunc(maps.Keys(groups), versionOrder) {
		ar := groups[key]
		slices.SortFunc(ar.Batches, batchOrder)
		var page strings.Builder
		fmt.Fprintf(&page, "# Agent %s 回归报告\n\n", key)
		representatives := map[string]Batch{}
		tested := map[string]bool{}
		var latest Batch
		for _, b := range ar.Batches {
			s, _, _ := b.scores()
			if b.Scope != "dynamic" && s.ran > 0 {
				tested[b.Tag] = true
			}
			if b.Scope != "full" || !s.complete() {
				continue
			}
			if newer(b, latest) {
				latest = b
			}
			if b.Tag != "" && !b.CoreModified && !b.EvalsModified {
				k := cohort(b)
				if newer(b, representatives[k]) {
					representatives[k] = b
				}
			}
		}
		// 题库升版后仍逐题比较相邻系列，趋势只使用完整计划相同的批次。
		for k, v := range representatives {
			cohorts[k] = append(cohorts[k], v)
			key := strings.Join(v.conditions(), "\n")
			points := bySuite[key]
			if len(points) == 0 || series(points[len(points)-1].Tag) != series(v.Tag) {
				bySuite[key] = append(points, v)
			} else if newer(v, points[len(points)-1]) {
				points[len(points)-1] = v
			}
		}
		var pending []string
		for _, tag := range slices.SortedFunc(maps.Keys(ar.Releases), versionOrder) {
			if !tested[tag] {
				pending = append(pending, tag)
			}
		}
		name, result := "未完成", "—"
		if latest.ID != "" {
			s, _, _ := latest.scores()
			name = link(latest)
			result = s.String()
			fmt.Fprintf(&page, "%s 的完整回归通过 %s，%s。", name, s, latest.conclusion())
			base := all[latest.Baseline]
			if latest.Retest != "" {
				base = all[latest.Retest]
				fmt.Fprintf(&page, "本次为复测，原批次 %s 的结论为「%s」。", link(base), base.conclusion())
			}
			if base.ID == "" {
				for _, prev := range ar.Batches {
					if prev.ID == latest.ID {
						break
					}
					if prev.Scope == "full" && prev.Stage == latest.Stage && prev.Suite == latest.Suite {
						base = prev
					}
				}
			}
			summary(&page, base, latest)
		} else {
			fmt.Fprintln(&page, "尚无已完成的全量回归。")
		}
		fmt.Fprintf(&index, "|[%s](%s/README.md)|%s|%s|%s|\n", key, key, strings.ReplaceAll(name, "(../", "("), result, strings.Join(pending, "、"))
		if len(pending) > 0 {
			fmt.Fprintf(&page, "\n待测补丁为 %s。\n", strings.Join(pending, "、"))
		}
		fmt.Fprint(&page, "\n|验证|最近全量批次|结论|\n|---|---|---|\n")
		for i, stage := range []string{"framework", "model", "platform"} {
			var last Batch
			for _, b := range ar.Batches {
				if b.Stage == stage && b.Scope == "full" && newer(b, last) {
					last = b
				}
			}
			title := []string{"框架测试", "真实模型", "真实平台"}[i]
			if last.ID == "" {
				fmt.Fprintf(&page, "|%s|—|未完成|\n", title)
			} else {
				fmt.Fprintf(&page, "|%s|%s|%s|\n", title, link(last), last.conclusion())
			}
		}
		previous := map[string]Batch{}
		for _, b := range ar.Batches {
			detail(&page, b)
			if b.Retest != "" {
				fmt.Fprintf(&page, "\n复测来源为 %s，原结论为「%s」。\n", link(all[b.Retest]), all[b.Retest].conclusion())
			}
			if b.Scope == "dynamic" {
				continue
			}
			k := b.Suite + "/" + b.Stage
			l := previous[k]
			if b.Retest != "" {
				l = all[b.Retest]
			} else if b.Baseline != "" {
				l = all[b.Baseline]
			}
			if l.ID != "" {
				compare(&page, l, b, files)
			}
			if b.Scope == "full" {
				previous[k] = b
			}
		}
		fmt.Fprint(&page, "\n[公开数据](results.json) · [统计口径与复现](../../docs/reports.md) · [历史索引](../README.md)\n")
		files[key+"/README.md"] = page.String()
	}
	n := 0
	for _, k := range sortedKeys(cohorts) {
		points := cohorts[k]
		if len(points) < 2 {
			continue
		}
		n++
		b := points[0]
		fmt.Fprintf(&index, "\n## %s · %s · %s · %s\n\n", b.Suite, b.Stage, b.Model, b.Persona)
		if len(points) >= 3 {
			name := fmt.Sprintf("charts/trend-%d.svg", n)
			files[name] = trend(points)
			fmt.Fprintf(&index, "![各系列最新可比全量批次的通过率](%s)\n\n", name)
		}
		fmt.Fprintln(&index, "|补丁、批次及提交|通过 / 计划|\n|---|---:|")
		for _, pt := range points {
			s, _, _ := pt.scores()
			fmt.Fprintf(&index, "|%s|%s|\n", strings.ReplaceAll(link(pt), "(../", "("), s)
		}
		for i := 1; i < len(points); i++ {
			compareIndex(&index, points[i-1], points[i], files)
		}
	}
	for _, key := range sortedKeys(bySuite) {
		points := bySuite[key]
		for i := 1; i < len(points); i++ {
			l, r := points[i-1], points[i]
			if cohort(l) != cohort(r) {
				fmt.Fprintf(&index, "\n## %s · %s · %s · %s · 计划变化\n", r.Suite, r.Stage, r.Model, r.Persona)
				compareIndex(&index, l, r, files)
			}
		}
	}
	files["README.md"] = index.String()
	return files
}
func compareIndex(index *strings.Builder, l, r Batch, files map[string]string) {
	var comparison strings.Builder
	compare(&comparison, l, r, files)
	index.WriteString(strings.ReplaceAll(strings.ReplaceAll(comparison.String(), "](../", "]("), "](charts/", "]("+series(r.Tag)+"/charts/"))
}
func scene(rows []Attempt) string {
	for _, a := range rows {
		if a.Intent != "" {
			return a.Intent + "（" + a.CaseID + "）"
		}
	}
	return label(rows[0].Attempt)
}
func summary(out *strings.Builder, l, b Batch) {
	left, right := l.groups(), b.groups()
	findings := map[string][]string{}
	for _, k := range sortedKeys(right) {
		rows := right[k]
		s := evaluate(rows)
		if samePlan(left[k], rows) && l.Rules == b.Rules && l.judgeSettings() == b.judgeSettings() && l.Stage == b.Stage {
			f := classify(l, b, evaluate(left[k]), s)
			if f != "稳定通过" {
				findings[f] = append(findings[f], scene(rows))
			}
		} else if s.unsupported > 0 {
			findings["缺少能力"] = append(findings["缺少能力"], scene(rows))
		} else if !s.complete() {
			findings["未完成"] = append(findings["未完成"], scene(rows))
		} else if s.passed < s.planned {
			findings["仍有失败"] = append(findings["仍有失败"], scene(rows))
		}
	}
	if len(findings) == 0 {
		fmt.Fprintln(out, "本批覆盖的任务均通过。")
		return
	}
	for _, f := range sortedKeys(findings) {
		fmt.Fprintf(out, "%s的场景包括 %s。", f, strings.Join(findings[f], "、"))
	}
	fmt.Fprintln(out)
}
func detail(out *strings.Builder, b Batch) {
	s, f, r := b.scores()
	fmt.Fprintf(out, "\n<a id=\"batch-%s\"></a>\n\n## %s · %s · %s\n\n%s。计划 %d，实跑 %d，有效 %d，能力缺失 %d。\n\n", b.ID, version(b), b.ID, b.Scope, b.conclusion(), s.planned, s.ran, s.valid, s.unsupported)
	if b.acceptance() && !b.IsBaseline && b.Stage != "platform" {
		fmt.Fprintln(out, "|项目|实测|要求|结论|\n|---|---:|---:|---|")
		for _, v := range []struct {
			title string
			s     score
			min   int
		}{{"重点", f, 9}, {"其他", r, b.otherMinimum()}} {
			status := "通过"
			if v.s.unsupported > 0 {
				status = "失败"
			} else if !v.s.complete() {
				status = "未完成"
			} else if v.s.passed < v.min {
				status = "失败"
			}
			fmt.Fprintf(out, "|%s|%s|≥ %d/%d|%s|\n", v.title, v.s, v.min, v.s.planned, status)
		}
		status := "通过"
		if s.veto > 0 {
			status = "失败"
		} else if !s.complete() {
			status = "未完成"
		}
		fmt.Fprintf(out, "|否决|%d|0|%s|\n", s.veto, status)
	} else if b.Scope != "dynamic" {
		fmt.Fprintf(out, "通过 %s，否决 %d。\n", s, s.veto)
	}
	fmt.Fprint(out, "\n|尝试|题目 / 场景 / 变体|序号|结果|否决|公开动作与原因|模型 / 工具调用|输入 / 输出 / 缓存 / 推理|耗时 ms|费用|\n|---|---|---:|---|---|---|---|---|---:|---|\n")
	for _, a := range b.rows() {
		if a.ID == "" {
			fmt.Fprintf(out, "|—|%s|%d|未执行|—|—|—|—|—|—|\n", label(a.Attempt), a.Repeat)
			continue
		}
		e := b.metrics([]Attempt{a})
		cause := a.Cause
		if len(a.MissingCapabilities) > 0 {
			cause += " 缺少能力 " + strings.Join(a.MissingCapabilities, "、")
		}
		fmt.Fprintf(out, "|<a id=\"attempt-%s-%s\"></a>%s|%s|%d|%s|%t|%s %s|%s / %s|%s / %s / %s / %s|%s|%s|\n", b.ID, a.ID, a.ID, label(a.Attempt), a.Repeat, a.Status, a.Veto, a.Actions, cause, e.calls[0].text(), e.calls[1].text(), e.tokens[0].text(), e.tokens[1].text(), e.tokens[2].text(), e.tokens[3].text(), e.percentile(.5), e.cost(0))
	}
	e := b.metrics(b.Attempts)
	fmt.Fprintf(out, "\n模型调用 %s，工具调用 %s。端到端平均耗时 %s ms，P50 为 %s ms，P95 为 %s ms，覆盖 %d/%d 个任务。\n\n", e.calls[0].text(), e.calls[1].text(), e.mean(), e.percentile(.5), e.percentile(.95), len(e.durations), e.tasks)
	fmt.Fprintln(out, "|角色|输入|输出|缓存|推理|费用与记录覆盖|\n|---|---:|---:|---:|---:|---|")
	tasks := e.tasks
	if !e.coverage.full() {
		tasks = 0
	}
	row := func(name string, u usage) {
		fmt.Fprintf(out, "|%s|%s|%s|%s|%s|%s|\n", name, u.tokens[0].text(), u.tokens[1].text(), u.tokens[2].text(), u.tokens[3].text(), u.cost(tasks))
	}
	row("全部", e.usage)
	for _, role := range sortedKeys(e.roles) {
		row(role, *e.roles[role])
	}
	fmt.Fprintf(out, "\n评测条件为 %s · %s@%s · %s。模型 %s，参数 %s，人格 %s，策略 %s，Judge %s，规则 %s。\n\nAgent `%s`，Core `%s`，SDK `%s`，适配器 `%s`，评测仓库 `%s`。\n", b.Time.Format("2006-01-02"), b.Suite, b.SuiteVersion, b.Stage, b.Model, b.Parameters, b.Persona, b.Policy, b.Judge, b.Rules, b.Agent, b.Core, b.SDK, b.Adapter, b.Evals)
	if b.Protocol != "" {
		fmt.Fprintf(out, "\n协议 %s，上下文窗口 %d，最大输出 %d，输入 %s。\n", b.Protocol, b.ContextWindow, b.MaxOutputTokens, strings.Join(b.InputModalities, "、"))
	}
	if b.JudgeModel != "" {
		fmt.Fprintf(out, "\n评审模型 %s，提示词版本 %s。\n", b.JudgeModel, b.JudgePrompt)
	}
	if b.AgentModified || b.CoreModified || b.EvalsModified {
		fmt.Fprintf(out, "\n工作树有额外改动。Agent %t，Core %t，评测仓库 %t。上列提交为修改前的基点。\n", b.AgentModified, b.CoreModified, b.EvalsModified)
	}
	for _, p := range b.Prices {
		fmt.Fprintf(out, "\n%s · %s 采用 %s 的 %s 价格，%s 生效。缓存 %s，推理 %s。\n", p.Role, p.Model, p.Source, p.Currency, p.Effective.Format("2006-01-02"), p.Cached, p.Reasoning)
	}
}
