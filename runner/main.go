// Command runner 展开固定评测集，在指定源码组合上执行单轮隔离评测。
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"slices"

	"github.com/AlonaBot/agent-evals/runner/execute"
	"github.com/AlonaBot/agent-evals/runner/legacy"
	"github.com/AlonaBot/agent-evals/runner/schema"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := run(ctx, os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
func run(ctx context.Context, args []string) error {
	if len(args) > 0 && args[0] == "review" {
		f := flag.NewFlagSet("review", flag.ContinueOnError)
		root := f.String("root", ".", "catalog root")
		batch := f.String("batch", "", "private batch directory")
		attempt := f.String("attempt", "", "attempt ID")
		judgment := f.String("judgment", "", "manual judgment JSON file")
		if err := f.Parse(args[1:]); err != nil {
			return err
		}
		if f.NArg() != 0 || *batch == "" || *attempt == "" || *judgment == "" {
			return fmt.Errorf("usage: runner review -batch DIR -attempt ID -judgment FILE [-root DIR]")
		}
		return execute.Review(*root, *batch, *attempt, *judgment)
	}
	if len(args) == 0 || args[0] != "plan" && args[0] != "run" {
		return fmt.Errorf("usage: runner plan|run -suite ID [options] or runner review -batch DIR -attempt ID -judgment FILE")
	}
	f := flag.NewFlagSet(args[0], flag.ContinueOnError)
	root := f.String("root", ".", "catalog root")
	suite := f.String("suite", "", "suite ID")
	id := f.String("case", "", "case ID")
	tag := f.String("tag", "", "case or scenario tag")
	scenario := f.String("scenario", "", "scenario ID")
	variant := f.String("variant", "", "variant")
	repeat := f.Int("repeat", 0, "one-based repeat index")
	var agent, core execute.Target
	f.StringVar(&agent.Path, "agent", "", "Agent worktree")
	f.StringVar(&agent.Repo, "agent-repo", "", "Git repository for exported Agent snapshot")
	f.StringVar(&agent.Revision, "agent-rev", "", "Agent reference commit")
	f.StringVar(&core.Path, "core", "", "Core and SDK worktree")
	f.StringVar(&core.Repo, "core-repo", "", "Git repository for exported Core snapshot")
	f.StringVar(&core.Revision, "core-rev", "", "Core reference commit")
	config := f.String("config", "", "private JSON config")
	live := f.Bool("live", false, "authorize host relay")
	out := f.String("out", "", "private output parent outside worktrees")
	if err := f.Parse(args[1:]); err != nil {
		return err
	}
	if f.NArg() != 0 {
		return fmt.Errorf("unexpected arguments: %v", f.Args())
	}
	c, err := schema.Load(*root)
	if err != nil {
		return err
	}
	all, err := c.Expand(*suite)
	if err != nil {
		return err
	}
	var plan []schema.Attempt
	requests := new(int)
	for _, a := range all {
		q, s := c.Cases[a.CaseID], c.Scenarios[a.ScenarioID]
		if *id != "" && a.CaseID != *id || *scenario != "" && a.ScenarioID != *scenario || *tag != "" && !slices.Contains(q.Tags, *tag) && !slices.Contains(s.Tags, *tag) || *variant != "" && a.Variant != *variant || *repeat != 0 && a.Repeat != *repeat {
			continue
		}
		plan = append(plan, a)
		if legacy.IsTemplate(q.Extension) {
			requests = nil
		} else if requests != nil {
			*requests += len(q.Input)
		}
	}
	if len(plan) == 0 {
		return fmt.Errorf("empty selection")
	}
	if requests == nil && (args[0] == "run" || agent.Path != "") {
		if core != (execute.Target{}) || agent.Repo != "" || agent.Revision != "" {
			return fmt.Errorf("template scripts do not support -core, -core-repo, -core-rev, -agent-repo or -agent-rev")
		}
		if args[0] == "run" && (!*live || agent.Path == "" || *config == "" || *out == "") {
			return fmt.Errorf("template run requires -live, -agent, -config and -out")
		}
		return legacy.Execute(ctx, c, plan, args[0], agent.Path, *config, *out)
	}
	if args[0] == "plan" {
		return json.NewEncoder(os.Stdout).Encode(struct {
			Attempts []schema.Attempt `json:"attempts"`
			Requests *int             `json:"estimated_initial_requests,omitempty"`
		}{plan, requests})
	}
	if agent.Path == "" || *out == "" || *config == "" {
		return fmt.Errorf("run requires -agent, -out and -config")
	}
	cfg, err := execute.ReadConfig(*config, *live)
	if err != nil {
		return err
	}
	return execute.Batch(ctx, *root, *out, agent, core, c, c.Suites[*suite], plan, cfg)
}
