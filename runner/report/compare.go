package report

import (
	"fmt"
	"maps"
	"math"
	"reflect"
	"slices"
	"strings"

	"github.com/AlonaBot/agent-evals/runner/schema"
)

func sortedKeys[V any](m map[string]V) []string { return slices.Sorted(maps.Keys(m)) }

type score struct{ passed, planned, ran, valid, veto, unsupported int }

func (s score) String() string {
	if s.planned == 0 {
		return "—"
	}
	return fmt.Sprintf("%d/%d", s.passed, s.planned)
}
func (s score) complete() bool { return s.planned > 0 && s.valid == s.planned }
func (s *score) add(a Attempt) {
	s.planned++
	if a.Veto {
		s.veto++
	}
	if a.Status == schema.Unsupported || len(a.MissingCapabilities) > 0 {
		s.unsupported++
		return
	}
	switch a.Status {
	case schema.Passed, schema.Failed:
		s.ran++
		s.valid++
		if a.Status == schema.Passed && !a.Veto {
			s.passed++
		}
	case schema.Inconclusive, schema.Error:
		s.ran++
	}
}
func (b Batch) rows() []Attempt {
	bySlot := map[schema.Attempt]Attempt{}
	for _, a := range b.Attempts {
		bySlot[a.Attempt] = a
	}
	rows := make([]Attempt, 0, len(b.Plan))
	for _, p := range b.Plan {
		a := bySlot[p]
		a.Attempt = p
		rows = append(rows, a)
	}
	return rows
}
func (b Batch) scores() (all, focus, rest score) {
	for _, a := range b.rows() {
		all.add(a)
		if slices.Contains(b.Focus, a.CaseID) {
			focus.add(a)
		} else {
			rest.add(a)
		}
	}
	return
}
func (b Batch) otherMinimum() int {
	if b.Stage == "framework" {
		return 6
	}
	return 5
}
func (b Batch) conclusion() string {
	all, f, r := b.scores()
	if b.Scope == "dynamic" {
		return "动态探索，单列观察"
	}
	if b.Scope == "partial" {
		return "局部复测，仅更新单项"
	}
	if all.veto > 0 {
		if b.IsBaseline {
			return "基线触发否决项"
		}
		return "否决项触发，验收失败"
	}
	if all.unsupported > 0 {
		if b.IsBaseline {
			return "基线缺少必需能力"
		}
		return "缺少必需能力，候选验收失败"
	}
	if !all.complete() {
		return "未完成"
	}
	if b.IsBaseline {
		return "基线已完成"
	}
	if b.acceptance() && b.Stage != "platform" {
		if f.passed == 9 && r.passed >= b.otherMinimum() {
			return "达到验收要求"
		}
		return "未达验收要求"
	}
	return "已完成"
}
func label(p schema.Attempt) string { return p.CaseID + " / " + p.ScenarioID + " / " + p.Variant }
func (b Batch) groups() map[string][]Attempt {
	groups := map[string][]Attempt{}
	for _, a := range b.rows() {
		k := label(a.Attempt)
		groups[k] = append(groups[k], a)
	}
	for _, rows := range groups {
		slices.SortFunc(rows, func(a, c Attempt) int { return a.Repeat - c.Repeat })
	}
	return groups
}
func samePlan(a, b []Attempt) bool {
	return slices.EqualFunc(a, b, func(l, r Attempt) bool { return l.Attempt == r.Attempt })
}
func (b Batch) modelSettings() string {
	return fmt.Sprintf("%s %s %d %d %s", b.Parameters, b.Protocol, b.ContextWindow, b.MaxOutputTokens, strings.Join(b.InputModalities, ","))
}
func (b Batch) judgeSettings() string {
	return strings.Join([]string{b.Judge, b.JudgeModel, b.JudgePrompt}, " ")
}
func (b Batch) conditions() []string {
	return []string{b.Stage, b.Suite, b.Rules, b.Model, b.modelSettings(), b.Persona, b.Policy, b.judgeSettings()}
}

const unchanged = "相同条件重跑，差异仅表示本次波动"

func changes(l, r Batch) string {
	var names []string
	for _, pair := range []struct{ name, a, b string }{{"Agent", l.Agent, r.Agent}, {"Core", l.Core, r.Core}, {"SDK", l.SDK, r.SDK}, {"适配器", l.Adapter, r.Adapter}, {"评测仓库", l.Evals, r.Evals}, {"评测集", l.Suite, r.Suite}, {"集版本", l.SuiteVersion, r.SuiteVersion}, {"评分规则", l.Rules, r.Rules}, {"模型", l.Model, r.Model}, {"参数", l.modelSettings(), r.modelSettings()}, {"人格", l.Persona, r.Persona}, {"权限策略", l.Policy, r.Policy}, {"Judge", l.judgeSettings(), r.judgeSettings()}, {"验证阶段", l.Stage, r.Stage}, {"范围", l.Scope, r.Scope}} {
		if pair.a != pair.b {
			names = append(names, pair.name)
		}
	}
	if l.AgentModified || r.AgentModified || l.CoreModified || r.CoreModified || l.EvalsModified || r.EvalsModified {
		names = append(names, "含未提交修改，按组合观察")
	}
	if !reflect.DeepEqual(l.Prices, r.Prices) {
		names = append(names, "价格或计费口径（费用差异含价格影响）")
	}
	if !reflect.DeepEqual(l.Plan, r.Plan) {
		names = append(names, "题目、场景或重复计划")
	}
	if len(names) == 0 {
		return unchanged
	}
	if len(names) > 1 {
		return "组合变化，无法单独归因。变化项为 " + strings.Join(names, "、")
	}
	return names[0] + "变化"
}
func evaluate(rows []Attempt) score {
	var s score
	for _, a := range rows {
		s.add(a)
	}
	return s
}
func classify(l, r Batch, x, y score) string {
	switch {
	case y.unsupported > 0 && x.unsupported > 0:
		return "持续缺少能力"
	case y.unsupported > 0 && x.complete():
		return "退步（能力缺失）"
	case x.unsupported > 0 && y.complete():
		return "新增能力"
	case !x.complete() || !y.complete():
		return "未完成或缺少能力"
	case (y.passed != x.passed || y.veto != x.veto) && changes(l, r) == unchanged:
		return "同条件波动"
	case y.veto > x.veto:
		return "退步（否决增加）"
	case y.veto < x.veto && y.passed >= x.passed:
		return "改善（否决减少）"
	case y.passed > x.passed:
		return "改善"
	case y.passed < x.passed:
		return "退步"
	case y.passed == y.planned:
		return "稳定通过"
	default:
		return "持续失败"
	}
}
func compare(out *strings.Builder, l, r Batch, files map[string]string) {
	fmt.Fprintf(out, "\n#### 与 %s 对照\n\n%s → %s。%s。\n\n", l.ID, link(l), link(r), changes(l, r))
	// 局部复测按原重复序号取对照，保留原题目和场景版本供后续核对。
	if r.Scope == "partial" && r.Retest == l.ID {
		var selected []schema.Attempt
		for _, p := range r.Plan {
			for _, original := range l.Plan {
				if label(original) == label(p) && original.Repeat == p.Repeat {
					selected = append(selected, original)
					break
				}
			}
		}
		l.Plan, l.Scope = selected, r.Scope
	}
	left, right := l.groups(), r.groups()
	keys := sortedKeys(left)
	for k := range right {
		if left[k] == nil {
			keys = append(keys, k)
		}
	}
	slices.Sort(keys)
	fmt.Fprintln(out, "|题目 / 场景 / 变体|对照|本次|观察|\n|---|---:|---:|---|")
	var bars []bar
	var old, newRows []Attempt
	var examples []string
	for _, k := range keys {
		a, b := left[k], right[k]
		x, y := evaluate(a), evaluate(b)
		finding := ""
		switch {
		case len(a) == 0 && r.Retest == l.ID:
			finding = "原批次无对应位置"
		case len(a) == 0:
			finding = "新增题目"
		case len(b) == 0:
			finding = "本批未覆盖"
		case !samePlan(a, b) || l.Rules != r.Rules || l.judgeSettings() != r.judgeSettings() || l.Stage != r.Stage:
			finding = "不可比（版本、次数或判分条件变化）"
		default:
			finding = classify(l, r, x, y)
			if x.complete() && y.complete() {
				bars = append(bars, bar{k, float64(x.passed), float64(y.passed), x.String(), y.String(), float64(x.planned)})
				old = append(old, a...)
				newRows = append(newRows, b...)
			}
			if finding != "稳定通过" {
				for i, v := range b {
					if (a[i].Status != v.Status || a[i].Veto != v.Veto || v.Status == schema.Failed || v.Veto) && v.Dialogue != "" && a[i].ID != "" && a[i].Actions != "" && v.Actions != "" && v.Intent != "" && v.Basis != "" {
						topic := k
						if strings.HasPrefix(v.CaseID, "delivery-") {
							topic = fmt.Sprintf("[%s](../../cases/delivery.json)", k)
						}
						examples = append(examples, fmt.Sprintf("**%s · %s**（%s → %s）\n\n合成对话「%s」。用户希望%s。%s → %s。判分依据为%s。", topic, finding, attemptLink(l, a[i]), attemptLink(r, v), v.Dialogue, v.Intent, a[i].Actions, v.Actions, v.Basis))
						break
					}
				}
			}
		}
		fmt.Fprintf(out, "|%s|%s|%s|%s|\n", k, x, y, finding)
	}
	if len(bars) > 0 {
		chart(out, files, r, "ability-"+l.ID, "共同题通过次数", bars)
		p, q := l.metrics(old), r.metrics(newRows)
		var efficiencyBars []bar
		add := func(name string, a, b metric) {
			if a.full() && b.full() {
				efficiencyBars = append(efficiencyBars, bar{name, a.sum, b.sum, a.text(), b.text(), max(a.sum, b.sum)})
			}
		}
		for i, n := range []string{"模型调用", "工具调用"} {
			add(n, p.calls[i], q.calls[i])
		}
		for i, n := range []string{"输入 Token", "输出 Token", "缓存 Token", "推理 Token"} {
			add(n, p.tokens[i], q.tokens[i])
		}
		for _, v := range []float64{.5, .95} {
			if len(p.durations) == len(old) && len(q.durations) == len(newRows) {
				x := float64(p.durations[int(math.Ceil(v*float64(len(old))))-1])
				y := float64(q.durations[int(math.Ceil(v*float64(len(old))))-1])
				add(fmt.Sprintf("P%.0f (ms)", 100*v), metric{x, 1, 1}, metric{y, 1, 1})
			}
		}
		if p.coverage.full() && q.coverage.full() && len(p.money) == 1 && len(q.money) == 1 {
			for _, k := range sortedKeys(p.money) {
				if value, ok := q.money[k]; ok {
					add(k, metric{p.money[k], 1, 1}, metric{value, 1, 1})
				}
			}
		}
		if len(efficiencyBars) > 0 {
			chart(out, files, r, "efficiency-"+l.ID, "共同任务效率与费用", efficiencyBars)
			fmt.Fprintln(out, "\n|指标|对照|本次|\n|---|---:|---:|")
			for _, v := range efficiencyBars {
				fmt.Fprintf(out, "|%s|%s|%s|\n", v.name, v.before, v.after)
			}
		}
	}
	for _, example := range examples {
		fmt.Fprintf(out, "\n%s\n", example)
	}
}
