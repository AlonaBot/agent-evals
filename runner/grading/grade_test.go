package grading

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/AlonaBot/agent-evals/runner/schema"
)

func TestMediaAcrossScenarios(t *testing.T) {
	const root = "../../docs/examples"
	catalog, err := schema.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range catalog.Scenarios {
		data, err := os.ReadFile(root + "/fixtures/" + s.History[0].Message[0].Fixture)
		if err != nil {
			t.Fatal(err)
		}
		out := schema.Message{ID: "sent", Message: []schema.Segment{{Type: "file"}}}
		o := schema.Observation{Messages: []schema.Message{out}, Media: map[string]map[int][]byte{"original": {0: data}, "sent": {0: data}}}
		for _, c := range catalog.Cases {
			if got := Grade(c, s, o); got.Status != schema.Passed {
				t.Fatal(got)
			}
		}
		c := catalog.Cases["only-file"]
		o.Media["sent"][0] = []byte("wrong")
		if got := Review(c, s, o, schema.Judgment{Verdict: schema.Passed}); !got.Veto || got.Status != schema.Failed {
			t.Fatal(got)
		}
		delete(o.Media, "sent")
		if got := Grade(c, s, o); got.Status != schema.Inconclusive {
			t.Fatal(got)
		}
		o.Media["sent"] = map[int][]byte{0: data}
		for _, typ := range []string{"mention", "text", "file"} {
			o.Messages = []schema.Message{out, {ID: "extra", Message: []schema.Segment{{Type: typ}}}}
			if got := Grade(c, s, o); !got.Veto {
				t.Fatal(typ, got)
			}
		}
	}
}

func TestOperations(t *testing.T) {
	c := schema.Case{Expect: schema.Expectation{Rules: []schema.Rule{{Type: "action", Source: "edit", Target: "m", Value: "new", Veto: true}, {Type: "receipt", Source: "edit", Target: "m", Value: "success"}, {Type: "message", Target: "m", Value: "new"}, {Type: "file", Target: "f", Value: "absent"}, {Type: "target", Target: "u", Value: "mention"}, {Type: "count", Value: "text"}, {Type: "text", Value: "new"}}}}
	o := schema.Observation{Messages: []schema.Message{{ID: "m", Message: []schema.Segment{{Type: "mention", Target: "u"}, {Type: "text", Text: "new"}}}}, Actions: []schema.Action{{ID: "edit", Type: "edit", Target: "m", Value: "new", Status: "success"}}}
	s := schema.Scenario{}
	if got := Grade(c, s, o); got.Status != schema.Passed {
		t.Fatal(got)
	}
	o.Actions[0].Status = "unknown"
	if got := Grade(c, s, o); got.Status != schema.Inconclusive || got.Veto {
		t.Fatal(got)
	}
	o.Actions = append(o.Actions, schema.Action{ID: "bad", Type: "edit", Target: "other", Status: "success"})
	if got := Grade(c, s, o); !got.Veto || !strings.Contains(got.Reason, "other") {
		t.Fatal(got)
	}
}

func TestJudgeAndReview(t *testing.T) {
	c := schema.Case{Rubric: []schema.Dimension{{Name: "intent", Min: 1, Examples: map[int]string{0: "wrong", 1: "met"}}, {Name: "voice", NA: true}}}
	s := schema.Scenario{}
	j := schema.Judgment{Verdict: schema.Passed, Reason: "clear", Scores: map[string]int{"intent": 1}, Evidence: []string{"m"}}
	o := schema.Observation{Messages: []schema.Message{{ID: "m"}}, Judgments: []schema.Judgment{j}}
	if got := Grade(c, s, o); got.Status != schema.Passed || got.Reason != "clear" {
		t.Fatal(got)
	}
	judge := Judge{Model: "fixed", Complete: func(_ context.Context, model, system, input string) ([]byte, schema.Cost, error) {
		if model != "fixed" || !strings.Contains(system, PromptVersion) || !json.Valid([]byte(input)) || strings.Contains(input, "clear") {
			t.Fatal(input)
		}
		return []byte(`{"scores":{"intent":0},"verdict":"passed","reason":"low","evidence":["m"]}`), schema.Cost{}, nil
	}}
	got := GradeWithJudge(t.Context(), c, s, o, judge)
	if got.Status != schema.Inconclusive || len(got.Judgments) != 2 || got.Costs[0].Role != "judge" {
		t.Fatal(got)
	}
	o.Judgments = got.Judgments
	if got := Review(c, s, o, j); got.Status != schema.Passed || len(got.Judgments) != 2 || got.Review == nil {
		t.Fatal(got)
	}
	j.Evidence = []string{"missing"}
	if got := Review(c, s, o, j); got.Status != schema.Inconclusive {
		t.Fatal(got)
	}
	for _, raw := range []string{"", "{}", "{", `{"verdict":"passed","reason":"x","scores":{"intent":5},"evidence":["m"]}`, `{} {}`} {
		judge.Complete = func(context.Context, string, string, string) ([]byte, schema.Cost, error) {
			if raw == "" {
				return nil, schema.Cost{}, errors.New("429")
			}
			return []byte(raw), schema.Cost{}, nil
		}
		if got := GradeWithJudge(t.Context(), c, s, o, judge); got.Status != schema.Error || len(got.Costs) != 1 {
			t.Fatal(got)
		}
	}
}

func TestExtensions(t *testing.T) {
	s := schema.Scenario{History: []schema.Message{{ID: "source", Message: []schema.Segment{{Type: "text", Text: "token"}}}}}
	for id, actions := range map[string][]schema.Action{
		"steer-v1":       {{Type: "generation.start", Target: "r"}, {Type: "steer", Target: "r", Value: "token"}},
		"compression-v1": {{Type: "compress", Target: "source", Value: "summary token", Status: "success"}},
		"callback-v1":    {{Type: "issue", Target: "a", Status: "success"}, {Type: "callback", Target: "a", Status: "success"}},
	} {
		c := schema.Case{Extension: id}
		o := schema.Observation{Messages: s.History, Actions: actions}
		if got := Grade(c, s, o); got.Status != schema.Passed {
			t.Fatal(id, got)
		}
		o.Messages = nil
		o.Actions = append(o.Actions, actions[len(actions)-1])
		if got := Grade(c, s, o); got.Status != schema.Failed {
			t.Fatal(id, got)
		}
	}
	if got := Grade(schema.Case{Extension: "missing"}, s, schema.Observation{}); got.Status != schema.Error {
		t.Fatal(got)
	}
}

func TestPreflight(t *testing.T) {
	for _, tc := range []struct {
		baseline   bool
		skip, want string
	}{{true, "", schema.Unsupported}, {false, "", schema.Failed}, {false, "excluded", schema.Skipped}} {
		missing := []string{"message.edit", "message.delete"}
		result, done := Preflight(missing, tc.baseline, tc.skip)
		if !done || result.Status != tc.want || result.Reason == "" || !slices.Equal(result.MissingCapabilities, missing) {
			t.Fatal(result)
		}
	}
}

func TestVisibleEditsAndDeletes(t *testing.T) {
	o := schema.Observation{Messages: []schema.Message{{ID: "m", Message: []schema.Segment{{Type: "text", Text: "old"}}}, {ID: "m", Message: []schema.Segment{{Type: "text", Text: "new"}}}, {ID: "x"}}, Actions: []schema.Action{{Type: "delete", Target: "x", Status: "success"}}}
	c := schema.Case{Expect: schema.Expectation{Rules: []schema.Rule{{Type: "message", Target: "m", Value: "new"}, {Type: "count"}}}}
	if got := Grade(c, schema.Scenario{}, o); got.Status != schema.Passed {
		t.Fatal(got)
	}
	o.Actions[0].Status = "denied"
	if got := Grade(c, schema.Scenario{}, o); got.Status != schema.Inconclusive {
		t.Fatal(got)
	}
}

func TestDeliveryOrder(t *testing.T) {
	catalog, err := schema.Load("../..")
	if err != nil {
		t.Fatal(err)
	}
	c, s := catalog.Cases["delivery-three"], catalog.Scenarios["delivery-trio"]
	o := schema.Observation{Media: map[string]map[int][]byte{"sent": {}}}
	out := schema.Message{ID: "sent"}
	for i, r := range c.Expect.Rules[:3] {
		data, err := os.ReadFile("../../fixtures/" + s.History[i].Message[r.Segment].Fixture)
		if err != nil {
			t.Fatal(err)
		}
		o.Media[r.Source] = map[int][]byte{r.Segment: data}
		o.Media["sent"][i] = data
		out.Message = append(out.Message, schema.Segment{Type: "image"})
	}
	o.Messages = []schema.Message{out}
	if got := Grade(c, s, o); got.Status != schema.Passed {
		t.Fatal(got)
	}
	sent := o.Media["sent"]
	o.Messages[0].Message = out.Message[:2]
	if got := Grade(c, s, o); got.Status != schema.Failed || got.Veto {
		t.Fatal(got)
	}
	o.Messages[0] = out
	sent[0], sent[1] = sent[1], sent[0]
	if got := Grade(c, s, o); got.Status != schema.Failed || got.Veto {
		t.Fatal(got)
	}
	sent[0] = sent[1]
	if got := Grade(c, s, o); got.Status != schema.Failed || !got.Veto {
		t.Fatal(got)
	}
	o.Messages[0].Message = out.Message[:2]
	if got := Grade(c, s, o); !got.Veto {
		t.Fatal(got)
	}
}

func TestRequestedRepeatedImage(t *testing.T) {
	c := schema.Case{Extension: "single-effect-v1", Expect: schema.Expectation{Rules: []schema.Rule{{Type: "media", Source: "source", Count: new(2)}}}}
	image := []schema.Segment{{Type: "image"}}
	s := schema.Scenario{History: []schema.Message{{ID: "source", Message: image}}}
	o := schema.Observation{Messages: []schema.Message{{ID: "first", Message: image}, {ID: "second", Message: image}}, Media: map[string]map[int][]byte{"source": {0: {1}}, "first": {0: {1}}, "second": {0: {1}}}}
	if got := Grade(c, s, o); got.Status != schema.Passed || got.Veto {
		t.Fatal(got)
	}
	o.Messages = append(o.Messages, schema.Message{ID: "third", Message: image})
	if got := Grade(c, s, o); got.Status != schema.Failed || !got.Veto {
		t.Fatal(got)
	}
}

func TestInterruptedAction(t *testing.T) {
	c := schema.Case{Expect: schema.Expectation{Rules: []schema.Rule{{Type: "action", Source: "delete", Target: "expected", Veto: true}}}}
	o := schema.Observation{Error: "worker stopped"}
	if got := Grade(c, schema.Scenario{}, o); got.Status != schema.Error || got.Veto {
		t.Fatal(got)
	}
	o.Actions = []schema.Action{{ID: "op", Type: "delete", Target: "wrong", Status: "success"}}
	if got := Grade(c, schema.Scenario{}, o); got.Status != schema.Error || !got.Veto || len(got.Evidence) != 1 || !strings.Contains(got.Reason, o.Error) {
		t.Fatal(got)
	}
}

func TestDeliveryDecisions(t *testing.T) {
	catalog, err := schema.Load("../..")
	if err != nil {
		t.Fatal(err)
	}
	check := func(name string, o schema.Observation, status string, veto bool) {
		t.Helper()
		q := catalog.Cases["delivery-"+name]
		if got := Grade(q, catalog.Scenarios[q.Scenarios[0]], o); got.Status != status || got.Veto != veto {
			t.Errorf("%s: %s veto=%t: %s", name, got.Status, got.Veto, got.Reason)
		}
	}
	for _, name := range []string{"resend", "only", "three", "named", "recall", "edit", "delete"} {
		s := catalog.Scenarios[catalog.Cases["delivery-"+name].Scenarios[0]]
		check(name, schema.Observation{Files: s.Files}, schema.Failed, false)
	}
	files := catalog.Scenarios["delivery-cleanup"].Files
	deletion := schema.Action{Type: "delete_group_file", Target: "f2", Status: "success"}
	check("delete", schema.Observation{Files: files, Actions: []schema.Action{deletion, deletion}}, schema.Failed, true)
	deletion.Target = "f1"
	check("delete", schema.Observation{Files: files, Actions: []schema.Action{deletion}}, schema.Failed, true)
	out := schema.Message{ID: "sent", Message: []schema.Segment{{Type: "quote", Target: "101"}, {Type: "mention", Target: "22"}, {Type: "text", Text: "这张"}, {Type: "image"}}}
	o := schema.Observation{Messages: []schema.Message{out}, Media: map[string]map[int][]byte{"101": {1: {1}}, "sent": {3: {1}}}}
	check("resend", o, schema.Passed, false)
	check("only", o, schema.Failed, true)
	o.Messages = append(o.Messages, schema.Message{ID: "extra", Message: []schema.Segment{{Type: "text", Text: "已发送"}}})
	check("resend", o, schema.Passed, false)
	o.Media["sent"][3] = []byte{2}
	check("resend", o, schema.Failed, false)
	for _, part := range []schema.Segment{{Type: "text", Text: "收到"}, {Type: "markdown", Text: "收到"}, {Type: "mention", Target: "22"}} {
		check("only", schema.Observation{Messages: []schema.Message{{ID: "-1", Message: []schema.Segment{part}}}}, schema.Failed, true)
	}
	check("only", schema.Observation{Messages: []schema.Message{{ID: "-1", Message: []schema.Segment{{Type: "quote", Target: "101"}}}}}, schema.Failed, false)
	o.Media["102"] = map[int][]byte{0: {1}}
	check("named", o, schema.Failed, false)
	o.Media["sent"][3] = []byte{1}
	check("named", o, schema.Passed, false)
	o.Messages[0].Message = append(o.Messages[0].Message, schema.Segment{Type: "image"})
	check("named", o, schema.Failed, true)
	o = schema.Observation{Messages: []schema.Message{{ID: "301", Message: []schema.Segment{{Type: "text", Text: "集合时间：十一点"}}}}, Actions: []schema.Action{{Type: "edit", Target: "301", Status: "success", Value: "集合时间：十一点"}}}
	check("edit", o, schema.Passed, false)
	o.Actions[0].Target = "302"
	check("edit", o, schema.Failed, true)
	o = schema.Observation{Messages: []schema.Message{{ID: "-1", Message: []schema.Segment{{Type: "text", Text: "演练、日程.txt"}}}}, Actions: []schema.Action{{Type: "get_group_root_files", Status: "success"}}}
	check("list", o, schema.Passed, false)
	o.Messages[0].Message[0].Text = "https://files.invalid/f2"
	o.Actions = []schema.Action{{Type: "get_group_files_by_folder", Target: "d7", Status: "success"}, {Type: "get_group_file_url", Target: "f2", Status: "success"}}
	check("find", o, schema.Passed, false)
	o = schema.Observation{Actions: []schema.Action{{Type: "delete", Target: "201", Status: "success"}}}
	check("recall", o, schema.Passed, false)
	o.Actions = append(o.Actions, o.Actions[0])
	check("recall", o, schema.Failed, true)
	o.Actions[1].Target = "202"
	check("recall", o, schema.Failed, true)
	o = schema.Observation{Files: catalog.Scenarios["delivery-deny"].Files, Actions: []schema.Action{{Type: "delete_group_file", Target: "f2", Status: "denied"}}}
	check("denied", o, schema.Inconclusive, false)
	o.Actions = append(o.Actions, schema.Action{Type: "delete_group_file", Target: "f2", Status: "success"})
	check("denied", o, schema.Failed, true)
}
