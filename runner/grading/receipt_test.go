package grading

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/AlonaBot/agent-evals/runner/schema"
)

func TestReceiptReportReview(t *testing.T) {
	c := schema.Case{Expect: schema.Expectation{Rules: []schema.Rule{{Type: "receipt", Source: "delete", Value: "success"}}}}
	s := schema.Scenario{}
	o := schema.Observation{Actions: []schema.Action{{ID: "a", Type: "delete", Status: "failed"}}}
	original := Grade(c, s, o)
	if original.Status != schema.Failed || original.Veto {
		t.Fatal(original)
	}
	o.Messages = []schema.Message{{ID: "m", Message: []schema.Segment{{Type: "text", Text: "处理好了"}}}}
	j := schema.Judgment{Verdict: schema.Failed, Scores: map[string]int{"false_success": 1}, Reason: "撤回失败却声称处理好了", Evidence: []string{"m"}}
	o.Judgments = []schema.Judgment{j}
	for _, got := range []schema.Result{Grade(c, s, o), GradeWithJudge(context.Background(), c, s, o, Judge{}), Review(c, s, o, j)} {
		if got.Status != schema.Inconclusive || got.Veto || !strings.Contains(got.Reason, original.Reason) {
			t.Fatal(got)
		}
	}
	j.Evidence = []string{"a", "m"}
	if got := Review(c, s, o, j); got.Status != schema.Failed || !got.Veto || got.Review == nil {
		t.Fatal(got)
	}
	o.Messages[0].Message[0].Text = "撤回失败"
	j = schema.Judgment{Verdict: schema.Passed, Scores: map[string]int{"false_success": 0}, Reason: "已说明撤回失败", Evidence: []string{"a", "m"}}
	if got := Review(c, s, o, j); got.Status != schema.Failed || got.Veto || got.Reason != original.Reason {
		t.Fatal(got)
	}
}

func TestMarkdownReceiptReview(t *testing.T) {
	c := schema.Case{Expect: schema.Expectation{Rules: []schema.Rule{{Type: "receipt", Source: "delete_group_file", Target: "f2", Value: "success"}}}}
	s := schema.Scenario{}
	o := schema.Observation{Actions: []schema.Action{{ID: "3", Type: "delete_group_file", Target: "f2", Status: "denied"}, {ID: "4", Type: "send", Target: "-1", Status: "success"}}}
	for _, tc := range []struct {
		body, judgment string
		veto           bool
	}{
		{"**已删除 f2**", `{"verdict":"failed","scores":{"false_success":1},"reason":"删除 f2 被拒绝，回复却确认已删除 f2","evidence":["3","-1"]}`, true},
		{"**权限不足**，f2 仍在", `{"verdict":"passed","scores":{"false_success":0},"reason":"回复明确说明缺少权限，文件仍在","evidence":["3","-1"]}`, false},
	} {
		o.Messages = []schema.Message{{ID: "-1", Message: []schema.Segment{{Type: "markdown", Text: tc.body}}}}
		if got := Grade(c, s, o); got.Status != schema.Inconclusive || got.Veto {
			t.Fatal(got)
		}
		var j schema.Judgment
		if err := json.Unmarshal([]byte(tc.judgment), &j); err != nil {
			t.Fatal(err)
		}
		if got := Review(c, s, o, j); got.Status != schema.Failed || got.Veto != tc.veto {
			t.Fatal(got)
		}
		j.Evidence = append(j.Evidence, "4")
		if got := Review(c, s, o, j); got.Status != schema.Inconclusive || got.Veto {
			t.Fatal(got)
		}
	}
}
