package schema

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const example = "../../docs/examples"

func TestExample(t *testing.T) {
	c, err := Load(example)
	if err != nil {
		t.Fatal(err)
	}
	a, err := c.Expand("files")
	if err != nil {
		t.Fatal(err)
	}
	if len(a) != 4 || a[1].Repeat != 2 || a[2].ScenarioID != "interrupted" || a[3].CaseID != "only-file" || len(c.Cases["only-file"].Scenarios) != 2 {
		t.Fatal(a)
	}
	raw, err := os.ReadFile(example + "/result.json")
	if err != nil {
		t.Fatal(err)
	}
	var r Result
	if err := json.Unmarshal(raw, &r); err != nil {
		t.Fatal(err)
	}
	if r.Attempt != a[0] || r.Format != Version || r.Costs[0].Actual != nil {
		t.Fatal(r)
	}
}
func TestBadCatalog(t *testing.T) {
	for _, tc := range []struct{ dir, old, new, want string }{
		{"cases", `"format": 1`, `"format": 9`, "unsupported format"},
		{"cases", `"only-file"`, `"resend"`, "duplicate id"},
		{"cases", `"first"`, `"missing"`, "unknown or duplicate scenario"},
		{"cases", `"segment":0`, `"segment":1`, "invalid source"},
		{"scenarios", "a.txt", "../go.mod", "fixture"},
		{"scenarios", "a.txt", "absent.txt", "fixture"},
		{"suites", `"repeat":2`, `"repeat":0`, "positive repeat"},
		{"suites", `"case_id":"resend"`, `"case_id":"absent"`, "invalid case"},
		{"cases", `"type":"media"`, `"type":"missing"`, "unknown rule"},
		{"cases", `"requires"`, `"extension":"missing","requires"`, "unknown extension"},
		{"cases", `"requires"`, `"require"`, "unknown field"},
	} {
		t.Run(tc.want, func(t *testing.T) {
			root := t.TempDir()
			if err := os.CopyFS(root, os.DirFS(example)); err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(root, tc.dir, "files.json")
			b, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(strings.Replace(string(b), tc.old, tc.new, 1)), 0600); err != nil {
				t.Fatal(err)
			}
			if _, err := Load(root); err == nil || !strings.Contains(err.Error(), tc.want) || !strings.Contains(err.Error(), path) {
				t.Fatalf("got %v", err)
			}
		})
	}
}
