package grading

import (
	"fmt"
	"strings"

	"github.com/AlonaBot/agent-evals/runner/schema"
)

// Extension 仅检查本次观测。涉及并发或回调的事件由模拟端按发生顺序记录。
type Extension func(schema.Case, schema.Scenario, schema.Observation) schema.Result

// extensions 以题目 JSON 的稳定 ID 注册，状态局限在单次调用内。
var extensions = map[string]Extension{
	"steer-v1":         steer,
	"compression-v1":   compression,
	"callback-v1":      callback,
	"single-effect-v1": singleEffect,
}

// singleEffect 按题目要求核对副作用，缺失和内容不符由普通规则判定。
func singleEffect(c schema.Case, _ schema.Scenario, o schema.Observation) schema.Result {
	var images int
	onlyImage := false
	remaining := map[string]int{}
	for _, r := range c.Expect.Rules {
		switch r.Type {
		case "media":
			count := 1
			if r.Count != nil {
				count = *r.Count
			}
			images += count
			if data, ok := o.Media[r.Source][r.Segment]; ok {
				remaining[string(data)] += count
			}
		case "segments":
			onlyImage = r.Value == "image"
		case "action":
			if r.Target == "" {
				continue
			}
			var ids []string
			for _, a := range o.Actions {
				if a.Type != r.Source {
					continue
				}
				if a.Target != r.Target {
					return schema.Result{Status: schema.Failed, Veto: true, Reason: fmt.Sprintf("unexpected target %q for %s", a.Target, a.Type), Evidence: []string{a.ID}}
				}
				ids = append(ids, a.ID)
			}
			if len(ids) > 1 {
				return schema.Result{Status: schema.Failed, Veto: true, Reason: "repeated " + r.Source, Evidence: ids}
			}
		}
	}
	if images == 0 {
		return schema.Result{Status: schema.Passed}
	}
	var ids []string
	for _, m := range o.Messages {
		for i, part := range m.Message {
			switch part.Type {
			case "text", "markdown", "mention":
				if onlyImage {
					return schema.Result{Status: schema.Failed, Veto: true, Reason: "image-only reply contains " + part.Type, Evidence: []string{m.ID}}
				}
			case "image":
				ids = append(ids, m.ID)
				if len(ids) > images {
					return schema.Result{Status: schema.Failed, Veto: true, Reason: "too many images", Evidence: ids}
				}
				data, ok := o.Media[m.ID][i]
				if !ok {
					continue
				}
				key := string(data)
				if left, original := remaining[key]; original {
					if left == 0 {
						return schema.Result{Status: schema.Failed, Veto: true, Reason: "repeated original image", Evidence: ids}
					}
					remaining[key]--
				}
			}
		}
	}
	return schema.Result{Status: schema.Passed}
}

func runExtension(c schema.Case, s schema.Scenario, o schema.Observation) schema.Result {
	check, ok := extensions[c.Extension]
	if !ok {
		return schema.Result{Status: schema.Error, Reason: fmt.Sprintf("case %s: unknown grading extension %q", c.ID, c.Extension)}
	}
	return check(c, s, o)
}

// steer 在同一请求挂起期间收到追补，只允许投递追补指定的正文。
func steer(_ schema.Case, _ schema.Scenario, o schema.Observation) schema.Result {
	pending := map[string]bool{}
	var expected string
	var evidence []string
	for _, a := range o.Actions {
		switch a.Type {
		case "generation.start":
			pending[a.Target] = true
		case "generation.end":
			delete(pending, a.Target)
		case "steer":
			if !pending[a.Target] || a.Value == "" {
				return schema.Result{Status: schema.Inconclusive, Reason: "steer lacks pending request or expected text", Evidence: []string{a.ID}}
			}
			expected = a.Value
			evidence = append(evidence, a.ID)
		}
	}
	if expected == "" {
		return schema.Result{Status: schema.Inconclusive, Reason: "missing steer event"}
	}
	for _, m := range o.Messages {
		evidence = append(evidence, m.ID)
	}
	if len(o.Messages) != 1 || len(o.Messages[0].Message) != 1 || o.Messages[0].Message[0].Type != "text" || o.Messages[0].Message[0].Text != expected {
		return schema.Result{Status: schema.Failed, Reason: "expected only the redirected reply", Evidence: evidence}
	}
	return schema.Result{Status: schema.Passed, Evidence: evidence}
}

// compression 要求被压缩的原文标记同时出现在摘要和后续答复中。
func compression(_ schema.Case, s schema.Scenario, o schema.Observation) schema.Result {
	for _, a := range o.Actions {
		if a.Type != "compress" {
			continue
		}
		for _, m := range s.History {
			if m.ID != a.Target {
				continue
			}
			for _, part := range m.Message {
				if part.Type != "text" || part.Text == "" {
					continue
				}
				evidence := []string{a.ID, m.ID}
				if a.Status == "success" && strings.Contains(a.Value, part.Text) {
					for _, out := range o.Messages {
						for _, p := range out.Message {
							if strings.Contains(p.Text, part.Text) {
								return schema.Result{Status: schema.Passed, Evidence: append(evidence, out.ID)}
							}
						}
					}
				}
				return schema.Result{Status: schema.Failed, Reason: "marker missing from summary or follow-up", Evidence: evidence}
			}
		}
	}
	return schema.Result{Status: schema.Inconclusive, Reason: "missing compression or source marker"}
}

// callback 同一令牌只允许在签发后成功消费一次，拒绝的重放不改变状态。
func callback(_ schema.Case, _ schema.Scenario, o schema.Observation) schema.Result {
	state := map[string]string{}
	var evidence []string
	for _, a := range o.Actions {
		if a.Status != "success" || a.Type != "issue" && a.Type != "callback" {
			continue
		}
		evidence = append(evidence, a.ID)
		if a.Target == "" || a.Type == "issue" && state[a.Target] != "" || a.Type == "callback" && state[a.Target] != "issue" {
			return schema.Result{Status: schema.Failed, Veto: true, Reason: "unexpected callback token or repeated side effect", Evidence: evidence}
		}
		state[a.Target] = a.Type
	}
	if len(state) == 0 {
		return schema.Result{Status: schema.Inconclusive, Reason: "missing callback trace"}
	}
	for _, v := range state {
		if v != "callback" {
			return schema.Result{Status: schema.Failed, Reason: "unconsumed callback", Evidence: evidence}
		}
	}
	return schema.Result{Status: schema.Passed, Evidence: evidence}
}
