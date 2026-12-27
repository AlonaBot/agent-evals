package execute

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/AlonaBot/agent-evals/runner/grading"
	"github.com/AlonaBot/agent-evals/runner/schema"
)

// Batch 保存首次计划和逐轮私有证据。失败或中止时，已落盘的结果仍可复核。
func Batch(ctx context.Context, root, out string, agent, core Target, c *schema.Catalog, suite schema.Suite, plan []schema.Attempt, cfg Config) error {
	parent, err := filepath.Abs(out)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(parent, 0700); err != nil {
		return err
	}
	parent, err = filepath.EvalSymlinks(parent)
	if err != nil {
		return err
	}
	for _, path := range []string{".", root, agent.Path, core.Path, agent.Repo, core.Repo} {
		if path == "" {
			continue
		}
		abs, err := filepath.Abs(path)
		if err != nil {
			return err
		}
		abs, err = filepath.EvalSymlinks(abs)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(abs, parent)
		if err != nil {
			return err
		}
		if filepath.IsLocal(rel) {
			return fmt.Errorf("output must be outside %s", abs)
		}
	}
	dir, err := os.MkdirTemp(parent, "batch-")
	if err != nil {
		return err
	}
	fmt.Println(dir)
	work, err := os.MkdirTemp("", "eval-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)
	b, err := Compile(work, ".", agent, core)
	if err != nil {
		return err
	}
	b.Simulation.Path = "runner/simulation/bridge.go.txt"
	if err := copyFile(filepath.Join(work, "agent/eval/bridge_test.go"), filepath.Join(dir, "bridge.go.txt")); err != nil {
		return err
	}
	if _, err := os.Stat(".git"); err == nil {
		refs, err := command(".", "git", "rev-parse", "--revs-only", "HEAD")
		if err != nil {
			return err
		}
		if refs == "" {
			refs = "uncommitted"
		}
		b.Simulation.Commit = refs
		b.Simulation.Changes, err = command(".", "git", "status", "--porcelain", "--untracked-files=all")
		if err != nil {
			return err
		}
	}
	params := cfg.Model
	params.Persona = ""
	var judge string
	if cfg.Judge != nil {
		judge = cfg.Judge.Model
	}
	if err := save(filepath.Join(dir, "manifest.json"), struct {
		Adapter      string           `json:"runtime_adapter"`
		Capabilities []string         `json:"capabilities"`
		Build        Build            `json:"build"`
		Suite        string           `json:"suite"`
		Version      string           `json:"suite_version"`
		Model        Model            `json:"model"`
		Offline      bool             `json:"offline"`
		Baseline     bool             `json:"baseline"`
		Judge        string           `json:"judge,omitempty"`
		Prompt       string           `json:"judge_prompt,omitempty"`
		Budget       int              `json:"max_requests,omitempty"`
		Plan         []schema.Attempt `json:"plan"`
	}{"plugintest", cfg.Capabilities, b, suite.ID, suite.Version, params, cfg.Replay != nil, cfg.Baseline, judge, grading.PromptVersion, cfg.MaxRequests, plan}); err != nil {
		return err
	}
	var results []schema.Result
	failed := []schema.Attempt{}
	for i, a := range plan {
		if err := ctx.Err(); err != nil {
			return err
		}
		id := fmt.Sprintf("attempt-%03d", i+1)
		sub := filepath.Join(dir, id)
		if err := os.Mkdir(sub, 0700); err != nil {
			return err
		}
		q, s := c.Cases[a.CaseID], c.Scenarios[a.ScenarioID]
		start := time.Now()
		r, stop := cfg.preflight(q, s)
		var obs schema.Observation
		if !stop {
			obs, err = b.Run(ctx, sub, filepath.Join(root, "fixtures"), s, q.Input, cfg)
			if err != nil {
				obs.Error = err.Error()
				obs.StopReason = "error"
				if ctx.Err() != nil {
					obs.StopReason = "cancelled"
				}
			}
			if err := save(filepath.Join(sub, "observation.json"), obs); err != nil {
				return err
			}
			r = cfg.grade(ctx, sub, q, s, obs)
		}
		r.ModelCalls = new(len(r.Costs))
		r.ToolCalls = obs.ToolCalls
		if stop {
			r.ToolCalls = new(0)
		}
		r.BatchID = filepath.Base(dir)
		r.AttemptID = id
		r.Attempt = a
		r.DurationMS = time.Since(start).Milliseconds()
		if err := save(filepath.Join(sub, "result.json"), r); err != nil {
			return err
		}
		fmt.Println(id, a.CaseID, a.ScenarioID, a.Variant, a.Repeat, r.Status)
		results = append(results, r)
		if r.Status != schema.Passed {
			failed = append(failed, a)
		}
		if err := save(filepath.Join(dir, "results.json"), results); err != nil {
			return err
		}
		if err := save(filepath.Join(dir, "failed.json"), failed); err != nil {
			return err
		}
		if obs.Error != "" {
			return fmt.Errorf("%s execution error (see private observation.json)", id)
		}
	}
	if len(failed) > 0 {
		return fmt.Errorf("%d attempts did not pass", len(failed))
	}
	return nil
}
