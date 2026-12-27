package main

import (
	"os"
	"testing"

	"github.com/AlonaBot/agent-evals/runner/schema"
	"github.com/AlonaBot/agent-evals/runner/simulation"
)

func TestFixedDelivery(t *testing.T) {
	c, err := schema.Load("..")
	if err != nil {
		t.Fatal(err)
	}
	plan, err := c.Expand("delivery")
	if err != nil {
		t.Fatal(err)
	}
	cases := map[string]int{}
	for _, a := range plan {
		q, s := c.Cases[a.CaseID], c.Scenarios[a.ScenarioID]
		cases[q.ID]++
		if a.Variant != "fixed" || s.Dynamic != nil || a.Repeat != cases[q.ID] {
			t.Fatal(a)
		}
		p, err := simulation.New(s, os.DirFS(".."))
		if err != nil {
			t.Fatal(err)
		}
		if len(p.History()) != len(s.History) {
			t.Fatalf("%+v: inherited messages", a)
		}
		for _, m := range q.Input {
			if err := p.Submit(m); err != nil {
				t.Fatalf("%+v: %v", a, err)
			}
		}
	}
	if len(plan) != 15 || len(cases) != 9 {
		t.Fatalf("unexpected delivery plan: %v", cases)
	}
}
