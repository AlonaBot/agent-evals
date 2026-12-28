package execute

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/AlonaBot/agent-evals/runner/schema"
)

func offlineAgent(t *testing.T) Target {
	t.Helper()
	agent := Target{Path: os.Getenv("EVAL_AGENT"), Repo: os.Getenv("EVAL_AGENT_REPO"), Revision: os.Getenv("EVAL_AGENT_REV")}
	if agent.Path == "" {
		t.Skip("set EVAL_AGENT to run offline plugintest")
	}
	return agent
}

func TestAgent(t *testing.T) {
	agent := offlineAgent(t)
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

func TestInvalidPeerPreservesObservation(t *testing.T) {
	agent := offlineAgent(t)
	catalog, err := schema.Load("../..")
	if err != nil {
		t.Fatal(err)
	}
	b, err := Compile(t.TempDir(), "../..", agent, Target{Path: os.Getenv("EVAL_CORE")})
	if err != nil {
		t.Fatal(err)
	}
	cfg := Config{
		Model:  Model{Model: "offline", Protocol: "openai", ContextWindow: 258000, MaxOutputTokens: 32768, InputModalities: []string{"text", "image"}},
		Replay: []json.RawMessage{json.RawMessage(`{"content":"哪一张？"}`), json.RawMessage(`{"content":"invalid"}`)},
	}
	obs, err := b.Run(t.Context(), t.TempDir(), "../../fixtures", catalog.Scenarios["delivery-dialogue"], catalog.Cases["delivery-only"].Input, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if obs.StopReason != "error" || !strings.Contains(obs.Error, "participant 21: invalid character") {
		t.Fatalf("stop=%q error=%q", obs.StopReason, obs.Error)
	}
	if len(obs.Messages) != 1 || obs.Messages[0].Message[0].Text != "哪一张？" ||
		len(obs.Actions) != 1 || obs.Actions[0].Type != "send" || obs.Actions[0].Status != "success" ||
		len(obs.Media["101"][1]) == 0 || len(obs.Costs) != 2 {
		t.Fatalf("messages=%v actions=%v costs=%v media bytes=%d", obs.Messages, obs.Actions, obs.Costs, len(obs.Media["101"][1]))
	}
}
