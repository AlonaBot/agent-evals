package legacy_test

import (
	"testing"

	"github.com/AlonaBot/agent-evals/runner/schema"
)

// TestLegacySuites 核对统一入口的单次功能计划与双卡三次人格计划。
func TestLegacySuites(t *testing.T) {
	catalog, err := schema.Load("../..")
	if err != nil {
		t.Fatal(err)
	}
	for id, want := range map[string]int{"legacy-live": 20, "legacy-roleplay": 39} {
		attempts, err := catalog.Expand(id)
		if err != nil {
			t.Fatal(err)
		}
		if len(attempts) != want {
			t.Fatalf("%s: got %d attempts, want %d", id, len(attempts), want)
		}
		for _, a := range attempts {
			if catalog.Cases[a.CaseID].Extension != id {
				t.Fatalf("%s: wrong extension for %s", id, a.CaseID)
			}
		}
	}
}
