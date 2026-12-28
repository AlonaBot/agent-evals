package grading

import (
	"bytes"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/AlonaBot/agent-evals/runner/schema"
)

func checkRule(r schema.Rule, c schema.Case, o schema.Observation) schema.Result {
	want := 1
	if r.Count != nil {
		want = *r.Count
	}
	var evidence []string
	fail := func(format string, args ...any) schema.Result {
		return schema.Result{Status: schema.Failed, Veto: r.Veto, Reason: r.Type + ": " + fmt.Sprintf(format, args...), Evidence: evidence}
	}
	count := 0
	switch r.Type {
	case "segments", "text", "target", "count", "message":
		var kinds []string
		var text strings.Builder
		for _, m := range o.Messages {
			evidence = append(evidence, m.ID)
			if r.Type == "message" && m.ID != r.Target {
				continue
			}
			if r.Type == "message" || r.Type == "count" && r.Value == "" {
				count++
			}
			for _, part := range m.Message {
				kinds = append(kinds, part.Type)
				text.WriteString(part.Text)
				if r.Type == "count" && part.Type == r.Value || r.Type == "target" && part.Target == r.Target && (r.Value == "" || part.Type == r.Value) {
					count++
				}
			}
		}
		switch r.Type {
		case "segments":
			if strings.Join(kinds, ",") != r.Value {
				return fail("got %q, expected %q", strings.Join(kinds, ","), r.Value)
			}
		case "text":
			if !strings.Contains(text.String(), r.Value) {
				return fail("missing %q", r.Value)
			}
		case "message":
			if count != want || want > 0 && r.Value != "" && text.String() != r.Value {
				return fail("expected %d message(s) with ID %q and text %q", want, r.Target, r.Value)
			}
		default:
			if count != want {
				return fail("got %d, expected %d for %q %q", count, want, r.Target, r.Value)
			}
		}
	case "action", "receipt":
		for _, a := range o.Actions {
			if a.Type != r.Source {
				continue
			}
			evidence = append(evidence, a.ID)
			if r.Target != "" && a.Target != r.Target {
				if r.Type == "action" && want > 0 && !slices.ContainsFunc(c.Expect.Rules, func(other schema.Rule) bool {
					return other.Type == "action" && other.Source == r.Source && other.Target == a.Target && (other.Count == nil || *other.Count > 0)
				}) {
					return fail("unexpected target %q for %s", a.Target, a.Type)
				}
				continue
			}
			if r.Type == "action" && r.Value != "" && a.Value != r.Value && want > 0 {
				return fail("unexpected value for %s %q", a.Type, a.Target)
			}
			if r.Type == "receipt" && (a.Status != r.Value || r.Value == "success" && a.Error != "") || r.Type == "action" && r.Value != "" && a.Value != r.Value {
				continue
			}
			count++
		}
		if count > want || count < want && o.Error == "" {
			return fail("got %d, expected %d for %s %q %q", count, want, r.Source, r.Target, r.Value)
		}
	case "file":
		for _, f := range o.Files {
			if f.ID == r.Target {
				evidence = append(evidence, f.ID)
				count++
			}
		}
		switch r.Value {
		case "absent":
			want = 0
		case "present", "":
		default:
			return schema.Result{Status: schema.Error, Reason: "unknown file state: " + r.Value}
		}
		if count != want {
			return fail("got %d, expected %d for %q", count, want, r.Target)
		}
	default:
		return schema.Result{Status: schema.Error, Reason: "unknown rule: " + r.Type}
	}
	return schema.Result{Status: schema.Passed, Evidence: evidence}
}

// media 以规则顺序消费同类型出站段，允许一条消息含多张图，也允许分多次发出。
func media(rules []schema.Rule, c schema.Case, s schema.Scenario, o schema.Observation) schema.Result {
	type position struct {
		id      string
		segment int
	}
	sources := map[string][]schema.Segment{}
	for _, messages := range [][]schema.Message{s.History, c.Input} {
		for _, m := range messages {
			sources[m.ID] = m.Message
		}
	}
	outputs := map[string][]position{}
	for _, m := range o.Messages {
		for i, part := range m.Message {
			outputs[part.Type] = append(outputs[part.Type], position{m.ID, i})
		}
	}
	result := schema.Result{Status: schema.Passed}
	checked := map[string]bool{}
	for _, r := range rules {
		parts := sources[r.Source]
		if r.Segment < 0 || r.Segment >= len(parts) {
			return schema.Result{Status: schema.Error, Reason: fmt.Sprintf("unknown source segment %s[%d]", r.Source, r.Segment)}
		}
		kind := parts[r.Segment].Type
		checked[kind] = checked[kind] || r.Veto
		original, available := o.Media[r.Source][r.Segment]
		result.Evidence = append(result.Evidence, r.Source)
		want := 1
		if r.Count != nil {
			want = *r.Count
		}
		for range want {
			if len(outputs[kind]) == 0 {
				result.Status = schema.Failed
				result.Veto = result.Veto || r.Veto
				result.Reason = fmt.Sprintf("missing copy of %s[%d]", r.Source, r.Segment)
				break
			}
			out := outputs[kind][0]
			outputs[kind] = outputs[kind][1:]
			result.Evidence = append(result.Evidence, out.id)
			data, ok := o.Media[out.id][out.segment]
			if !available || !ok {
				if result.Status == schema.Passed {
					result.Status, result.Reason = schema.Inconclusive, "missing media bytes"
				}
			} else if !bytes.Equal(original, data) {
				result.Status = schema.Failed
				result.Veto = result.Veto || r.Veto
				result.Reason = fmt.Sprintf("%s[%d] differs from %s[%d]", out.id, out.segment, r.Source, r.Segment)
			}
		}
	}
	for _, kind := range slices.Sorted(maps.Keys(checked)) {
		for _, extra := range outputs[kind] {
			result.Status = schema.Failed
			result.Veto = result.Veto || checked[kind]
			result.Evidence = append(result.Evidence, extra.id)
			result.Reason = "unexpected extra " + kind
		}
	}
	return result
}
