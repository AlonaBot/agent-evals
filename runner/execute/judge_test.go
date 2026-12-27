package execute

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/AlonaBot/agent-evals/runner/schema"
)

func TestTargetCapabilities(t *testing.T) {
	q := schema.Case{ID: "edit", Requires: []string{"edit"}}
	s := schema.Scenario{Capabilities: q.Requires}
	for _, tc := range []struct {
		cfg  Config
		want string
	}{
		{Config{Baseline: true, Capabilities: []string{}}, schema.Unsupported},
		{Config{Capabilities: []string{}}, schema.Failed},
		{Config{Skip: map[string]string{"edit": "manual"}}, schema.Skipped},
		{Config{Capabilities: q.Requires}, ""},
	} {
		r, stop := tc.cfg.preflight(q, s)
		if stop != (tc.want != "") || r.Status != tc.want || tc.cfg.Capabilities != nil && stop && !slices.Equal(r.MissingCapabilities, q.Requires) {
			t.Fatalf("%+v: %+v", tc, r)
		}
	}
}

func TestJudgeReplay(t *testing.T) {
	q := schema.Case{Rubric: []schema.Dimension{{Name: "tone", Min: 1, Examples: map[int]string{0: "bad", 1: "good"}}}}
	o := schema.Observation{Messages: []schema.Message{{ID: "m", Message: []schema.Segment{{Type: "text", Text: "hello"}}}}, Costs: []schema.Cost{{Role: "agent"}}}
	cfg := Config{Judge: &JudgeConfig{Model: "offline", Replay: json.RawMessage(`{"verdict":"passed","scores":{"tone":1},"reason":"good","evidence":["m"]}`)}}
	check := func(status string, n int) {
		t.Helper()
		r := cfg.grade(t.Context(), t.TempDir(), q, schema.Scenario{}, o)
		if r.Status != status || len(r.Costs) != n || n == 2 && r.Costs[1].Role != "judge" {
			t.Fatalf("want %s, %d calls, got %+v", status, n, r)
		}
	}
	check(schema.Passed, 2)
	passed := cfg.Judge.Replay
	cfg.Judge.Replay = json.RawMessage(`{"verdict":"passed","scores":{"tone":null},"reason":"bad","evidence":["m"]}`)
	check(schema.Error, 2)
	cfg.Judge.Replay = json.RawMessage(`{"verdict":"passed","scores":{"tone":0},"reason":"bad","evidence":["m"]}`)
	check(schema.Failed, 2)
	cfg.Judge.Replay = passed
	o.Judgments = []schema.Judgment{{Verdict: schema.Failed, Scores: map[string]int{"tone": 0}, Reason: "bad", Evidence: []string{"m"}}}
	check(schema.Inconclusive, 2)
	cfg.Judge.Replay = json.RawMessage(`{}`)
	check(schema.Error, 2)
	cfg.Judge.Replay = nil
	cfg.remaining = new(0)
	check(schema.Error, 1)
	q.Expect.Rules = []schema.Rule{{Type: "segments", Value: "image", Veto: true}}
	check(schema.Failed, 1)
}

func TestStreamUsage(t *testing.T) {
	stream := `data: {"choices":[{"delta":{"tool_calls":[{"index":0}]}}],"usage":{"prompt_tokens":2}}
data: {"choices":[{"delta":{"tool_calls":[{"index":0},{"index":1}]}}]}
data: {"usage":{"prompt_tokens":18800,"prompt_tokens_details":{"cached_tokens":120},"completion_tokens":80,"completion_tokens_details":{"reasoning_tokens":6}}}
data: [DONE]
`
	var cost schema.Cost
	tools := 0
	if err := meter([]byte(stream), &cost, &tools); err != nil {
		t.Fatal(err)
	}
	if tools != 2 || *cost.InputTokens != 18800 || *cost.CachedTokens != 120 || *cost.OutputTokens != 80 || *cost.ReasoningTokens != 6 || cost.Actual != nil {
		t.Fatal(tools, cost)
	}
	var unknown schema.Cost
	if err := meter([]byte(`data: {"choices":[]}`), &unknown, &tools); err != nil || unknown.InputTokens != nil || tools != 2 {
		t.Fatal(err, unknown, tools)
	}
}
