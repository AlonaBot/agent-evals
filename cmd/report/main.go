// Command report 导入经审核的批次，或仅使用公开结果重建 Markdown 与 SVG。
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"

	"github.com/AlonaBot/agent-evals/runner/report"
	"github.com/AlonaBot/agent-evals/runner/schema"
)

func main() {
	batch := flag.String("batch", "", "private runner output directory")
	input := flag.String("input", "", "private batch JSON")
	out := flag.String("out", "reports", "archive root")
	check := flag.Bool("check", false, "verify generated files without writing")
	flag.Parse()
	if flag.NArg() != 0 {
		log.Fatal("unexpected positional argument")
	}
	var in report.Input
	if *input != "" {
		data, err := os.ReadFile(*input)
		if err != nil {
			log.Fatal(err)
		}
		if err = json.Unmarshal(data, &in); err != nil {
			log.Fatal(err)
		}
		if len(in.Batches)+len(in.Releases) == 0 {
			log.Fatal("empty import")
		}
	}
	if *batch != "" {
		if len(in.Batches) != 1 {
			log.Fatal("-batch requires one batch in -input")
		}
		if err := loadBatch(*batch, &in.Batches[0]); err != nil {
			log.Fatal(err)
		}
	}
	if err := report.Generate(*out, in, *check); err != nil {
		log.Fatal(err)
	}
}

// loadBatch 从执行器读取实际版本与计划。SDK 原始解析串含本机路径，禁止直接公开。
func loadBatch(dir string, b *report.Import) error {
	type source struct {
		Commit  string `json:"commit"`
		Changes string `json:"changes"`
	}
	var manifest struct {
		Build struct {
			Agent, Core, Simulation source
			CoreVersion             string `json:"core_version"`
		} `json:"build"`
		Suite        string           `json:"suite"`
		SuiteVersion string           `json:"suite_version"`
		Plan         []schema.Attempt `json:"plan"`
		Baseline     bool             `json:"baseline"`
		Offline      bool             `json:"offline"`
		Judge        string           `json:"judge"`
		JudgePrompt  string           `json:"judge_prompt"`
		Model        struct {
			Protocol        string   `json:"protocol"`
			ContextWindow   int      `json:"context_window"`
			MaxOutputTokens int      `json:"max_output_tokens"`
			InputModalities []string `json:"input_modalities"`
			Model           string   `json:"model"`
		} `json:"model"`
	}
	read := func(name string, dst any) error {
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return err
		}
		return json.Unmarshal(data, dst)
	}
	if err := read("manifest.json", &manifest); err != nil {
		return err
	}
	build := manifest.Build
	b.IsBaseline = manifest.Baseline
	b.AgentModified = build.Agent.Changes != ""
	b.CoreModified = build.Core.Changes != ""
	b.EvalsModified = build.Simulation.Changes != ""
	if manifest.Offline && b.Stage != "framework" || !manifest.Offline && b.Stage != "model" {
		return fmt.Errorf("stage does not match simulated run")
	}
	if len(b.Results) > 0 || len(b.Plan) > 0 {
		return fmt.Errorf("batch directory already supplies plan and results")
	}
	b.ID = filepath.Base(filepath.Clean(dir))
	b.Agent = build.Agent.Commit
	b.Evals = build.Simulation.Commit
	b.SDK = build.CoreVersion
	if build.Core.Commit != "" {
		b.Core = build.Core.Commit
		b.SDK = build.Core.Commit
	}
	b.Plan = manifest.Plan
	b.Suite = manifest.Suite
	b.SuiteVersion = manifest.SuiteVersion
	b.Model = manifest.Model.Model
	b.Protocol = manifest.Model.Protocol
	b.ContextWindow = manifest.Model.ContextWindow
	b.MaxOutputTokens = manifest.Model.MaxOutputTokens
	b.InputModalities = manifest.Model.InputModalities
	b.JudgeModel = manifest.Judge
	b.JudgePrompt = manifest.JudgePrompt
	return read("results.json", &b.Results)
}
