package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/AlonaBot/agent-evals/runner/report"
	"github.com/AlonaBot/agent-evals/runner/schema"
)

// TestDeliveryArchive 使用实际选题和合成判分，核对批次目录到公开归档的完整路径。
func TestDeliveryArchive(t *testing.T) {
	t.Chdir("../..")
	catalog, err := schema.Load(".")
	if err != nil {
		t.Fatal(err)
	}
	plan, err := catalog.Expand("delivery")
	if err != nil || len(plan) != 15 {
		t.Fatalf("delivery plan: %d, %v", len(plan), err)
	}
	dir := t.TempDir()
	root := t.TempDir()
	save := func(name string, v any) {
		t.Helper()
		data, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	agent := strings.Repeat("a", 40)
	core := strings.Repeat("c", 40)
	save("manifest.json", map[string]any{"build": map[string]any{"agent": map[string]string{"commit": agent, "changes": "SECRET"}, "core": map[string]string{"commit": core}, "simulation": map[string]string{"commit": strings.Repeat("e", 40)}, "sdk": "/Users/SECRET"}, "suite": "delivery", "suite_version": catalog.Suites["delivery"].Version, "plan": plan, "model": map[string]string{"model": "provider/offline", "persona": "SECRET", "protocol": "openai"}, "offline": true, "baseline": true})
	var results []schema.Result
	for i, p := range plan {
		results = append(results, schema.Result{Format: schema.Version, Attempt: p, BatchID: filepath.Base(dir), AttemptID: fmt.Sprintf("attempt-%03d", i+1), Status: schema.Passed, Reason: "SECRET"})
	}
	results[0].Status = schema.Unsupported
	save("results.json", results)
	b := report.Import{Meta: report.Meta{Time: time.Now(), Adapter: strings.Repeat("d", 40), Parameters: "defaults", Policy: "fixed", Persona: "demo", Judge: "rules", Rules: "v1", Scope: "full"}}
	for _, stage := range []string{"model", "platform"} {
		b.Stage = stage
		if loadBatch(dir, &b) == nil {
			t.Fatal(stage)
		}
	}
	b.Stage = "framework"
	if err := loadBatch(dir, &b); err != nil {
		t.Fatal(err)
	}
	if b.Protocol != "openai" || b.SDK != core || !b.AgentModified || !b.IsBaseline {
		t.Fatal("incorrect source or baseline")
	}
	if err := report.Generate(root, report.Input{Releases: map[string]string{"v0.7.0": agent}, Batches: []report.Import{b}}, false); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"next/results.json", "next/README.md"} {
		data, err := os.ReadFile(filepath.Join(root, name))
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(data), "SECRET") || !strings.Contains(string(data), "unsupported") {
			t.Fatal(name)
		}
	}
}

func TestLiveManifestRequiresModelStage(t *testing.T) {
	dir := t.TempDir()
	for name, data := range map[string]string{"manifest.json": `{"offline":false}`, "results.json": "[]"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := loadBatch(dir, &report.Import{Meta: report.Meta{Stage: "framework"}}); err == nil {
		t.Fatal("live model imported as framework replay")
	}
}
