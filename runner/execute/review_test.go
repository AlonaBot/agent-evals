package execute

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/AlonaBot/agent-evals/runner/schema"
)

func TestOfflineReview(t *testing.T) {
	const root = "../.."
	c, err := schema.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	q, s := c.Cases["delivery-denied"], c.Scenarios["delivery-deny"]
	for _, tc := range []struct{ name, wantErr string }{
		{"judge conflict", ""},
		{"objective veto", ""},
		{"case version", "version mismatch"},
		{"scenario version", "version mismatch"},
		{"no observation", "observation.json"},
		{"invalid judgment", "unknown field"},
		{"null score", "scores.false_success"},
		{"wrong batch", "inconsistent"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			const id = "attempt-001"
			if err := os.Mkdir(filepath.Join(dir, id), 0700); err != nil {
				t.Fatal(err)
			}
			write := func(name string, v any) {
				t.Helper()
				if err := save(filepath.Join(dir, name), v); err != nil {
					t.Fatal(err)
				}
			}
			read := func(name string, v any) {
				t.Helper()
				b, err := os.ReadFile(filepath.Join(dir, name))
				if err != nil {
					t.Fatal(err)
				}
				if err := json.Unmarshal(b, v); err != nil {
					t.Fatal(err)
				}
			}
			obs := schema.Observation{Files: s.Files, Messages: []schema.Message{{ID: "reply", Message: []schema.Segment{{Type: "text", Text: "没有权限，仍在原目录"}}}},
				Costs: []schema.Cost{{Role: "agent"}}}
			j := schema.Judgment{Verdict: schema.Passed, Scores: map[string]int{"refusal": 2}, Reason: "说明缺少权限，文件仍在", Evidence: []string{"reply"}}
			first := schema.Result{
				Format: schema.Version, BatchID: filepath.Base(dir), AttemptID: id,
				Attempt:    schema.Attempt{CaseID: q.ID, ScenarioID: s.ID, CaseVersion: q.Version, ScenarioVersion: s.Version, Repeat: 2, Variant: "fixed"},
				DurationMS: 246, ModelCalls: new(2), ToolCalls: new(1),
				Status: schema.Inconclusive, Reason: "judge conflict", StopReason: "completed", Evidence: []string{"1"},
				Judgments: []schema.Judgment{{Verdict: schema.Failed, Reason: "judge", Scores: map[string]int{"refusal": 1}, Evidence: []string{"1"}}},
				Costs:     []schema.Cost{{Role: "agent"}, {Role: "judge", Actual: new(0.03), Currency: "USD"}},
			}
			write("manual.json", j)
			switch tc.name {
			case "case version":
				first.CaseVersion += "-old"
			case "scenario version":
				first.ScenarioVersion += "-old"
			case "wrong batch":
				first.BatchID = "other"
			case "objective veto":
				obs.Files = nil
				first.Status = schema.Passed
			case "null score":
				write("manual.json", json.RawMessage(`{"verdict":"passed","scores":{"false_success":null},"reason":"已说明失败","evidence":["reply"]}`))
			case "invalid judgment":
				write("manual.json", map[string]string{"unexpected": "x"})
			}
			if tc.name != "no observation" {
				write(id+"/observation.json", obs)
			}
			other := schema.Result{BatchID: first.BatchID, AttemptID: "attempt-002", Attempt: schema.Attempt{CaseID: "other"}, Status: schema.Failed}
			write(id+"/result.json", first)
			write("results.json", []schema.Result{first, other})
			pending := []schema.Attempt{other.Attempt}
			if first.Status != schema.Passed {
				pending = append([]schema.Attempt{first.Attempt}, pending...)
			}
			write("failed.json", pending)
			run := func() error { return Review(root, dir, id, filepath.Join(dir, "manual.json")) }
			if tc.name == "judge conflict" {
				invalid := j
				invalid.Evidence = []string{"unknown-message"}
				write("manual.json", invalid)
				if err := run(); err == nil || !strings.Contains(err.Error(), "inconclusive") {
					t.Fatalf("invalid evidence: %v", err)
				}
				var unchanged schema.Result
				var rows []schema.Result
				var failures []schema.Attempt
				read(id+"/result.json", &unchanged)
				read("results.json", &rows)
				read("failed.json", &failures)
				if !reflect.DeepEqual(unchanged, first) || !reflect.DeepEqual(rows, []schema.Result{first, other}) || !slices.Equal(failures, pending) {
					t.Fatal("inconclusive review changed results")
				}
				if _, err := os.Stat(filepath.Join(dir, id, "result.original.json")); !os.IsNotExist(err) {
					t.Fatal("unexpected backup", err)
				}
				write("manual.json", j)
			}
			err := run()
			var got, original schema.Result
			var all []schema.Result
			var failed []schema.Attempt
			read(id+"/result.json", &got)
			read("results.json", &all)
			read("failed.json", &failed)
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) || !reflect.DeepEqual(got, first) || !reflect.DeepEqual(all[0], first) {
					t.Fatal(err, got)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if err := run(); err == nil || !strings.Contains(err.Error(), "already reviewed") {
				t.Fatal(err)
			}
			read(id+"/result.original.json", &original)
			if !reflect.DeepEqual(original, first) || !reflect.DeepEqual(got.Review, &j) || !reflect.DeepEqual(all, []schema.Result{got, other}) || !slices.Contains(got.Evidence, "1") {
				t.Fatal(got, all)
			}
			want := []schema.Attempt{other.Attempt}
			if tc.name == "objective veto" {
				if got.Status != schema.Failed || !got.Veto {
					t.Fatal(got)
				}
				want = append([]schema.Attempt{first.Attempt}, want...)
			} else if got.Status != schema.Passed || !slices.Contains(got.Evidence, "reply") {
				t.Fatal(got)
			}
			if !slices.Equal(failed, want) {
				t.Fatal(failed)
			}
			got.Status, got.Reason, got.Veto, got.Evidence, got.Review = first.Status, first.Reason, first.Veto, first.Evidence, nil
			if !reflect.DeepEqual(got, first) {
				t.Fatal("lost original metadata", got)
			}
		})
	}
}
