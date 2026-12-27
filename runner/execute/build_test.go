package execute

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/AlonaBot/agent-evals/runner/schema"
)

func TestAgent(t *testing.T) {
	agent := Target{Path: os.Getenv("EVAL_AGENT"), Repo: os.Getenv("EVAL_AGENT_REPO"), Revision: os.Getenv("EVAL_AGENT_REV")}
	if agent.Path == "" {
		t.Skip("set EVAL_AGENT to run offline plugintest")
	}
	root := t.TempDir()
	for _, name := range []string{"go.mod", "runner/schema/types.go", "runner/execute/worker.go.txt"} {
		if err := copyFile("../../"+name, filepath.Join(root, name)); err != nil {
			t.Fatal(err)
		}
	}
	if err := copyFile("testdata/bridge.go.txt", filepath.Join(root, "runner/simulation/bridge.go.txt")); err != nil {
		t.Fatal(err)
	}
	b, err := Compile(t.TempDir(), root, agent, Target{Path: os.Getenv("EVAL_CORE")})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("%+v", b)
	dir := t.TempDir()
	cfg := Config{Model: Model{Model: "offline", Protocol: "openai", ContextWindow: 258000, MaxOutputTokens: 32768, InputModalities: []string{"text", "image"}, Persona: "synthetic-persona-probe"}, Replay: []json.RawMessage{json.RawMessage(`{"content":"hello"}`), json.RawMessage(`{"content":"{\"message\":[{\"type\":\"text\",\"text\":\"peer reply\"}]}"}`)}}
	obs, err := b.Run(t.Context(), dir, "", schema.Scenario{}, []schema.Message{{Sender: "lin", Message: []schema.Segment{{Type: "text", Text: "/ask hello"}}}}, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if len(obs.Costs) != 2 || obs.Costs[0].Role != "agent" || obs.Costs[1].Role != "participant" {
		t.Fatal(obs.Costs)
	}
	if obs.Messages[0].Message[0].Text != "hello" {
		t.Fatal(obs)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "call-1.json"))
	if err != nil || !bytes.Contains(raw, []byte("synthetic-persona-probe")) {
		t.Fatalf("persona absent: %v", err)
	}
	peer, err := os.ReadFile(filepath.Join(dir, "call-2.json"))
	if err != nil || bytes.Contains(peer, []byte("synthetic-persona-probe")) || !bytes.Contains(peer, []byte("peer-goal")) || bytes.Contains(raw, []byte("peer-goal")) {
		t.Fatalf("participant context: %v", err)
	}
}
