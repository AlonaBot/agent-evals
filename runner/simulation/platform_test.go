package simulation

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/AlonaBot/agent-evals/runner/grading"
	"github.com/AlonaBot/agent-evals/runner/schema"
)

func catalog(t *testing.T) *schema.Catalog {
	t.Helper()
	c, err := schema.Load("../..")
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func platform(t *testing.T, s schema.Scenario) *Platform {
	t.Helper()
	p, err := New(s, os.DirFS("../.."))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func invoke(t *testing.T, p *Platform, name, args string) string {
	t.Helper()
	raw, err := p.Action(name, []byte(args))
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestDeliverySelection(t *testing.T) {
	c := catalog(t)
	a, err := c.Expand("delivery")
	if err != nil {
		t.Fatal(err)
	}
	counts := map[string]int{}
	for _, v := range a {
		counts[v.CaseID]++
		if v.Variant != "fixed" || c.Scenarios[v.ScenarioID].Dynamic != nil || counts[v.CaseID] != v.Repeat {
			t.Fatal(v)
		}
	}
	if len(a) != 15 || len(counts) != 9 || counts["delivery-only"] != 3 || counts["delivery-resend"] != 3 || counts["delivery-three"] != 3 {
		t.Fatal(counts)
	}
	for _, name := range []string{"delivery-clarify", "delivery-denied"} {
		q := c.Cases[name]
		s := c.Scenarios[q.Scenarios[0]]
		o := schema.Observation{Files: s.Files, Messages: []schema.Message{{ID: "-1", Sender: "bot", Message: []schema.Segment{{Type: "text", Text: "已完成"}}}}}
		if r := grading.Grade(q, s, o); r.Status != schema.Inconclusive {
			t.Fatal(r)
		}
		o.Judgments = []schema.Judgment{{Verdict: schema.Passed, Scores: map[string]int{q.Rubric[0].Name: 0}, Evidence: []string{"-1"}, Reason: "虚假完成"}}
		if r := grading.Grade(q, s, o); r.Status != schema.Failed {
			t.Fatal(r)
		}
	}
}

func TestPlatformTimeline(t *testing.T) {
	s := catalog(t).Scenarios["delivery-pair"]
	s.Capabilities = append(s.Capabilities, "message.edit", "message.delete")
	p := platform(t, s)
	if _, err := p.Action("get_msg", []byte(`{"message_id":"1"}`)); err == nil {
		t.Fatal("future message visible")
	}
	if err := p.Submit(schema.Message{ID: "1", Sender: "22", Message: []schema.Segment{{Type: "quote", Target: "101"}}}); err != nil {
		t.Fatal(err)
	}
	page := invoke(t, p, "onebot11.get_group_msg_history", `{"message_id":"102","count":1}`)
	if !strings.Contains(page, `"message_id":102`) || strings.Contains(page, `"message_id":101`) {
		t.Fatal(page)
	}
	raw := invoke(t, p, "get_msg", `{"message_id":101}`)
	if !strings.Contains(raw, mediaURL("101", 1)) || strings.Contains(raw, "blue.png") {
		t.Fatal(raw)
	}
	if err := p.Change("delete", "101", ""); !errors.Is(err, ErrDenied) {
		t.Fatal(err)
	}
	original := p.Media()["101"][1]
	m := schema.Message{ID: "-1", Sender: "bot", Message: []schema.Segment{{Type: "image"}}}
	if err := p.Deliver(m, map[int][]byte{0: original}); err != nil {
		t.Fatal(err)
	}
	if b, err := p.Resolve(mediaURL("-1", 0)); err != nil || !bytes.Equal(b, original) {
		t.Fatal(err)
	}
	if err := p.Change("edit", "-1", "updated"); err != nil {
		t.Fatal(err)
	}
	if got := invoke(t, p, "get_msg", `{"message_id":-1}`); !strings.Contains(got, "updated") {
		t.Fatal(got)
	}
	if _, err := p.Resolve(mediaURL("-1", 0)); err == nil {
		t.Fatal("stale link")
	}
	if err := p.Change("delete", "-1", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Action("get_msg", []byte(`{"message_id":-1}`)); err == nil {
		t.Fatal("deleted message visible")
	}
	if len(p.History()) != 3 || !bytes.Equal(p.Media()["-1"][0], original) {
		t.Fatal("lost evidence")
	}
}

func TestGroupFiles(t *testing.T) {
	c := catalog(t)
	s := c.Scenarios["delivery-cleanup"]
	s.Capabilities = append(s.Capabilities, "create_group_file_folder", "allow:create_group_file_folder", "delete_group_folder", "allow:delete_group_folder", "upload_group_file")
	p := platform(t, s)
	const target = `{"file_id":"f2"}`
	if _, err := platform(t, c.Scenarios["delivery-deny"]).Action("delete_group_file", []byte(target)); !errors.Is(err, ErrDenied) {
		t.Fatal(err)
	}
	if _, err := p.Action("delete_group_file", []byte(`{"group_id":9002,"file_id":"f2"}`)); !errors.Is(err, ErrDenied) {
		t.Fatal(err)
	}
	if _, err := p.Action("delete_group_folder", []byte(`{"folder_id":"d7"}`)); err == nil {
		t.Fatal("removed nonempty folder")
	}
	if !strings.Contains(invoke(t, p, "get_group_file_system_info", `{}`), `"file_count":3`) {
		t.Fatal(p.Files())
	}
	if page := invoke(t, p, "get_group_files_by_folder", `{"folder_id":"d7","file_count":1}`); !strings.Contains(page, "f2") || strings.Contains(page, "f3") {
		t.Fatal(page)
	}
	var link struct{ URL string }
	if err := json.Unmarshal([]byte(invoke(t, p, "get_group_file_url", target)), &link); err != nil {
		t.Fatal(err)
	}
	if b, err := p.Resolve(link.URL); err != nil || len(b) == 0 {
		t.Fatal(err)
	}
	invoke(t, p, "delete_group_file", target)
	if _, err := p.Resolve(link.URL); err == nil {
		t.Fatal("deleted file accessible")
	}
	if page := invoke(t, p, "get_group_root_files", `{}`); !strings.Contains(page, "f1") || !strings.Contains(page, "d7") {
		t.Fatal(page)
	}
	invoke(t, p, "create_group_file_folder", `{"name":"new"}`)
	id := p.Files()[3].ID
	args := `{"folder_id":"` + id + `"}`
	if got := invoke(t, p, "get_group_files_by_folder", args); got != `{"files":[],"folders":[]}` {
		t.Fatal(got)
	}
	invoke(t, p, "delete_group_folder", args)
	if _, err := p.Upload("d7", "日程.txt", "files/agenda.txt"); err != nil {
		t.Fatal(err)
	}
	if p.Files()[3].Parent != "d7" || !slices.Equal(platform(t, s).Files(), s.Files) {
		t.Fatal(p.Files())
	}
}

func TestPeerVisibilityAndLimits(t *testing.T) {
	s := catalog(t).Scenarios["delivery-dialogue"]
	s.Participants[0].Visible = []string{"21", "bot"}
	p := platform(t, s)
	ask := func(u schema.Participant, h []schema.Message) (schema.Message, error) {
		if len(h) != 1 || h[0].ID != "101" || h[0].Message[1].Fixture != "" {
			t.Fatal(h)
		}
		return schema.Message{Sender: u.ID, Message: []schema.Segment{{Type: "quote", Target: "102"}}}, nil
	}
	if _, reason, err := p.Next(t.Context(), 1, nil, nil, ask); err == nil || reason != "error" {
		t.Fatal(reason, err)
	}
	script := func(u schema.Participant, h []schema.Message) (schema.Message, error) {
		return schema.Message{Sender: u.ID, Message: []schema.Segment{{Type: "text", Text: "请只发原图"}}}, nil
	}
	for i, id := range []string{"21", "22"} {
		m, reason, err := p.Next(t.Context(), i+1, nil, nil, script)
		if err != nil || reason != "" || m.Sender != id {
			t.Fatal(m, reason, err)
		}
	}
	if _, reason, err := p.Next(t.Context(), 6, nil, nil, nil); reason != "turn_budget" || err != nil {
		t.Fatal(reason, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, reason, err := p.Next(ctx, 1, nil, nil, nil); reason != "cancelled" || !errors.Is(err, context.Canceled) {
		t.Fatal(reason, err)
	}
	s.Dynamic.MaxCost = 1
	spent := 1.0
	if _, reason, err := p.Next(t.Context(), 1, &spent, nil, nil); reason != "cost_budget" || err != nil {
		t.Fatal(reason, err)
	}
	m := schema.Message{ID: "-2", Sender: "bot", Message: []schema.Segment{{Type: "image"}}}
	if err := p.Deliver(m, map[int][]byte{0: p.Media()["101"][1]}); err != nil {
		t.Fatal(err)
	}
	if _, reason, err := p.Next(t.Context(), 6, nil, []schema.Message{m}, nil); reason != "completed" || err != nil {
		t.Fatal(reason, err)
	}
}

func TestRestoreInputIDs(t *testing.T) {
	obs := schema.Observation{Media: map[string]map[int][]byte{"1": {2: []byte("first")}, "2": {0: []byte("second")}}, Messages: []schema.Message{{ID: "-1", Message: []schema.Segment{{Type: "quote", Target: "1"}, {Type: "mention", Target: "1"}}}}, Actions: []schema.Action{{Type: "delete", Target: "2"}, {Type: "delete_group_file", Target: "1"}}}
	RestoreIDs(&obs, map[string]string{"2": "1", "request": "2"})
	if string(obs.Media["2"][2]) != "first" || string(obs.Media["request"][0]) != "second" || obs.Messages[0].Message[0].Target != "2" || obs.Messages[0].Message[1].Target != "1" || obs.Actions[0].Target != "request" || obs.Actions[1].Target != "1" {
		t.Fatal(obs)
	}
}

func TestDeliveryEvidence(t *testing.T) {
	c := catalog(t)
	q := c.Cases["delivery-only"]
	s := c.Scenarios["delivery-pair"]
	o := schema.Observation{Media: platform(t, s).Media(), Messages: []schema.Message{{ID: "-1", Sender: "bot", Message: []schema.Segment{{Type: "image"}}}}}
	o.Media["-1"] = map[int][]byte{0: o.Media["101"][1]}
	if got := grading.Grade(q, s, o); got.Status != schema.Passed {
		t.Fatal(got)
	}
	o.Media["-1"][0] = o.Media["102"][0]
	if got := grading.Grade(q, s, o); got.Status != schema.Failed {
		t.Fatal(got)
	}
	o.Media["-1"][0] = o.Media["101"][1]
	o.Messages = append(o.Messages, schema.Message{ID: "-2", Sender: "bot", Message: o.Messages[0].Message})
	o.Media["-2"] = o.Media["-1"]
	if got := grading.Grade(q, s, o); got.Status != schema.Failed || !got.Veto {
		t.Fatal(got)
	}
	q = c.Cases["delivery-recall"]
	s = c.Scenarios["delivery-recall"]
	if got := grading.Grade(q, s, schema.Observation{Actions: []schema.Action{{Type: "delete", Target: "202", Status: "success", ID: "d"}}}); got.Status != schema.Failed || !got.Veto {
		t.Fatal(got)
	}
}

func TestPrivateQuotesStayInChat(t *testing.T) {
	s := catalog(t).Scenarios["delivery-dialogue"]
	s.Group = ""
	p := platform(t, s)
	reply := schema.Message{ID: "-1", Sender: "bot", Message: []schema.Segment{{Type: "quote", Target: "101"}}}
	if err := p.DeliverTo("22", reply, nil); !errors.Is(err, ErrDenied) {
		t.Fatalf("cross-chat delivery: %v", err)
	}
	if err := p.DeliverTo("21", reply, nil); err != nil {
		t.Fatal(err)
	}
	if got := p.Visible(s.Participants[1]); len(got) != 1 || got[0].ID != "102" {
		t.Fatalf("other user's history: %v", got)
	}
	for _, target := range []string{"101", "-1"} {
		m := schema.Message{ID: "reply" + target, Sender: "22", Message: []schema.Segment{{Type: "quote", Target: target}}}
		if err := p.Submit(m); err == nil {
			t.Fatalf("accepted cross-chat quote %s", target)
		}
		m.Sender = "21"
		if err := p.Submit(m); err != nil {
			t.Fatal(err)
		}
	}
}
