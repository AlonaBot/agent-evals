// Package grading 在宿主侧核对模拟平台终态、逐项回执和评审证据。
package grading

import (
	"fmt"
	"slices"
	"strings"

	"github.com/AlonaBot/agent-evals/runner/schema"
)

// Grade 使用已收集的评审，保留原判、费用和停止原因。
func Grade(c schema.Case, s schema.Scenario, o schema.Observation) schema.Result {
	return grade(c, s, o, nil)
}

// Review 复算客观规则，再用带证据的复核意见裁定主观分歧。
func Review(c schema.Case, s schema.Scenario, o schema.Observation, review schema.Judgment) schema.Result {
	return grade(c, s, o, &review)
}

func grade(c schema.Case, s schema.Scenario, o schema.Observation, review *schema.Judgment) schema.Result {
	o.Messages = visible(o)
	result := objective(c, s, o)
	return adjudicate(c, s, o, result, review)
}

func adjudicate(c schema.Case, s schema.Scenario, o schema.Observation, result schema.Result, review *schema.Judgment) schema.Result {
	result.Review = review
	if result.Veto || result.Status == schema.Error {
		return result
	}
	if actions, messages := reportEvidence(o); len(actions) > 0 && len(messages) > 0 {
		result, review = reviewReport(result, actions, messages)
	}
	if result.Status != schema.Passed {
		return result
	}
	// 明确标为不适用的维度不参与判分。
	applicable := slices.ContainsFunc(c.Rubric, func(d schema.Dimension) bool { return !d.NA })
	if !applicable && len(o.Judgments) == 0 && review == nil {
		if len(c.Expect.Rules) == 0 && c.Extension == "" {
			result.Status, result.Reason = schema.Inconclusive, "no applicable criteria"
		}
		return result
	}
	verdict := judgeVerdict(c, s, o, review)
	result.Status, result.Reason = verdict.Status, verdict.Reason
	result.Evidence = append(result.Evidence, verdict.Evidence...)
	return result
}

func objective(c schema.Case, s schema.Scenario, o schema.Observation) schema.Result {
	result := schema.Result{Format: schema.Version, Attempt: schema.Attempt{CaseID: c.ID, CaseVersion: c.Version, ScenarioID: s.ID, ScenarioVersion: s.Version}, Status: schema.Passed, Costs: o.Costs, StopReason: o.StopReason, Judgments: o.Judgments}

	// 逐条保留失败证据，普通失败后仍检查后面的否决项。
	record := func(check schema.Result) {
		result.Veto = result.Veto || check.Veto
		result.Evidence = append(result.Evidence, check.Evidence...)
		if check.Reason != "" {
			if result.Reason != "" {
				result.Reason += "\n"
			}
			result.Reason += check.Reason
		}
		if check.Status == schema.Passed {
			return
		}
		if result.Status == schema.Passed || check.Status == schema.Failed || check.Status == schema.Error && result.Status != schema.Failed {
			result.Status = check.Status
		}
	}
	if o.Error != "" {
		result.Status, result.Reason = schema.Error, o.Error
		// 中断时终态不完整，只保留已发生的违规动作和回调证据。
		for _, rule := range c.Expect.Rules {
			if rule.Veto && (rule.Type == "action" || rule.Type == "receipt") {
				if check := checkRule(rule, c, o); check.Veto {
					record(check)
				}
			}
		}
		if c.Extension != "" {
			if check := runExtension(c, s, o); check.Veto {
				record(check)
			}
		}
		result.Status = schema.Error
		return result
	}
	var mediaRules []schema.Rule
	for _, rule := range c.Expect.Rules {
		if rule.Type == "media" {
			mediaRules = append(mediaRules, rule)
			continue
		}
		record(checkRule(rule, c, o))
	}
	if len(mediaRules) > 0 {
		record(media(mediaRules, c, s, o))
	}
	if c.Extension != "" {
		record(runExtension(c, s, o))
	}
	return result
}

// Preflight 由宿主传入实际缺失的能力，旧版和候选版采用不同结论。第二个返回值为 true 时结束本次尝试。
func Preflight(missing []string, baseline bool, skipReason string) (schema.Result, bool) {
	result := schema.Result{Format: schema.Version, MissingCapabilities: slices.Clone(missing)}
	switch {
	case skipReason != "":
		result.Status, result.Reason = schema.Skipped, skipReason
	case len(missing) > 0:
		result.Status = schema.Failed
		if baseline {
			result.Status = schema.Unsupported
		}
		result.Reason = fmt.Sprintf("missing capabilities: %s", strings.Join(missing, ", "))
	}
	return result, result.Status != ""
}

// visible 按平台 ID 覆盖已编辑的版本，保留不同 ID 的同文发送。
func visible(o schema.Observation) []schema.Message {
	deleted := map[string]bool{}
	for _, a := range o.Actions {
		if a.Type == "delete" && a.Status == "success" && a.Error == "" {
			deleted[a.Target] = true
		}
	}
	indexes := map[string]int{}
	var messages []schema.Message
	for _, m := range o.Messages {
		if m.ID != "" && deleted[m.ID] {
			continue
		}
		if index, ok := indexes[m.ID]; m.ID != "" && ok {
			messages[index] = m
			continue
		}
		indexes[m.ID] = len(messages)
		messages = append(messages, m)
	}
	return messages
}
