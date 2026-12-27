package schema

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Load 读取根目录下三类主题文件，并校验所有适用组合，包括固定评测集未选中的组合。
func Load(root string) (*Catalog, error) {
	c := &Catalog{Cases: map[string]Case{}, Scenarios: map[string]Scenario{}, Suites: map[string]Suite{}}
	fixtures, err := os.OpenRoot(filepath.Join(root, "fixtures"))
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	if fixtures != nil {
		defer fixtures.Close()
	}
	if err := read(root, "scenarios", c.Scenarios, func(s Scenario) error { return validateScenario(s, fixtures) }); err != nil {
		return nil, err
	}
	if err := read(root, "cases", c.Cases, func(q Case) error { return c.validateCase(q, fixtures) }); err != nil {
		return nil, err
	}
	if err := read(root, "suites", c.Suites, func(s Suite) error {
		if len(s.Entries) == 0 {
			return fmt.Errorf("empty entries")
		}
		seen := map[Entry]bool{}
		for _, e := range s.Entries {
			if !slices.Contains(c.Cases[e.CaseID].Scenarios, e.ScenarioID) {
				return fmt.Errorf("invalid case/scenario %q/%q", e.CaseID, e.ScenarioID)
			}
			if e.Repeat < 1 || e.Variant == "" {
				return fmt.Errorf("case %q requires variant and positive repeat", e.CaseID)
			}
			e.Repeat = 0
			if seen[e] {
				return fmt.Errorf("duplicate combination %+v", e)
			}
			seen[e] = true
		}
		return nil
	}); err != nil {
		return nil, err
	}
	return c, nil
}

func read[T any](root, dir string, dest map[string]T, validate func(T) error) error {
	paths, err := filepath.Glob(filepath.Join(root, dir, "*.json"))
	if err != nil {
		return err
	}
	if len(paths) == 0 {
		return fmt.Errorf("%s: no JSON files", dir)
	}
	for _, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		var records []json.RawMessage
		if err := json.Unmarshal(data, &records); err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		if len(records) == 0 {
			return fmt.Errorf("%s: empty array", path)
		}
		for i, raw := range records {
			var header struct {
				ID      string
				Format  int
				Version string
			}
			if err := json.Unmarshal(raw, &header); err != nil {
				return fmt.Errorf("%s[%d] %q: %w", path, i, header.ID, err)
			}
			loc := fmt.Sprintf("%s[%d] %q", path, i, header.ID)
			if header.Format != Version {
				return fmt.Errorf("%s: unsupported format %d", loc, header.Format)
			}
			if strings.TrimSpace(header.ID) == "" || strings.TrimSpace(header.Version) == "" {
				return fmt.Errorf("%s: missing id or version", loc)
			}
			if _, ok := dest[header.ID]; ok {
				return fmt.Errorf("%s: duplicate id", loc)
			}
			var record T
			dec := json.NewDecoder(bytes.NewReader(raw))
			dec.DisallowUnknownFields()
			if err := dec.Decode(&record); err != nil {
				return fmt.Errorf("%s: %w", loc, err)
			}
			if err := validate(record); err != nil {
				return fmt.Errorf("%s: %w", loc, err)
			}
			dest[header.ID] = record
		}
	}
	return nil
}

func fixture(root *os.Root, name string) error {
	if !fs.ValidPath(name) || strings.Contains(name, `\`) || root == nil {
		return fmt.Errorf("invalid or missing fixture %q", name)
	}
	info, err := root.Stat(name)
	if err != nil {
		return fmt.Errorf("fixture %q: %w", name, err)
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("fixture %q is not a regular file", name)
	}
	return nil
}

func validateScenario(s Scenario, root *os.Root) error {
	if s.Platform == "" || len(s.Participants) == 0 || s.Source == "" || s.License == "" {
		return fmt.Errorf("missing platform, participants, source or license")
	}
	ids := map[string]bool{}
	for _, p := range s.Participants {
		if p.ID == "" || p.Name == "" || p.Role == "" || ids[p.ID] {
			return fmt.Errorf("invalid or duplicate participant %q", p.ID)
		}
		ids[p.ID] = true
	}
	if d := s.Dynamic; d != nil && (d.Completion == "" || d.MaxTurns < 0 || d.MaxCost < 0 || d.MaxCost == 0 && d.MaxTurns == 0) {
		return fmt.Errorf("dynamic requires completion and positive budget")
	}
	if s.Dynamic != nil {
		for _, p := range s.Participants {
			for _, id := range p.Visible {
				if !ids[id] {
					return fmt.Errorf("participant %q: unknown visible sender %q", p.ID, id)
				}
			}
			if p.Role == "user" && (p.Goal == "" || len(p.Visible) == 0 || len(p.Actions) == 0) {
				return fmt.Errorf("dynamic participant %q requires goal, visible senders and actions", p.ID)
			}
		}
	}
	files := map[string]File{}
	for _, f := range s.Files {
		if f.ID == "" || f.Name == "" || files[f.ID].ID != "" {
			return fmt.Errorf("invalid or duplicate file %q", f.ID)
		}
		if f.Folder == (f.Fixture != "") {
			return fmt.Errorf("file %q: only regular files require a fixture", f.ID)
		}
		files[f.ID] = f
		if f.Fixture != "" {
			if err := fixture(root, f.Fixture); err != nil {
				return err
			}
		}
	}
	for _, f := range s.Files {
		for parent, n := f.Parent, 0; parent != ""; parent, n = files[parent].Parent, n+1 {
			if !files[parent].Folder || n >= len(files) {
				return fmt.Errorf("invalid or cyclic parent %q", parent)
			}
		}
	}
	_, err := messages(s, nil, s.History, root)
	return err
}

func messages(s Scenario, history, input []Message, root *os.Root) (map[string][]Segment, error) {
	seen := map[string][]Segment{}
	for _, m := range history {
		seen[m.ID] = m.Message
	}
	member := func(id string) bool {
		return slices.ContainsFunc(s.Participants, func(p Participant) bool { return p.ID == id })
	}
	for _, m := range input {
		if m.ID == "" || seen[m.ID] != nil || !member(m.Sender) || len(m.Message) == 0 {
			return nil, fmt.Errorf("invalid or duplicate message %q from %q", m.ID, m.Sender)
		}
		for i, seg := range m.Message {
			if seg.Fixture != "" && !slices.Contains([]string{"image", "video", "audio", "file"}, seg.Type) {
				return nil, fmt.Errorf("message %q segment %d: unexpected fixture", m.ID, i)
			}
			switch seg.Type {
			case "text":
				if seg.Text != "" {
					continue
				}
			case "mention":
				if member(seg.Target) {
					continue
				}
			case "quote":
				if seen[seg.Target] != nil {
					continue
				}
			case "image", "video", "audio", "file":
				if err := fixture(root, seg.Fixture); err != nil {
					return nil, fmt.Errorf("message %q segment %d: %w", m.ID, i, err)
				}
				continue
			}
			return nil, fmt.Errorf("message %q segment %d: invalid %q or target %q", m.ID, i, seg.Type, seg.Target)
		}
		seen[m.ID] = m.Message
	}
	return seen, nil
}

func (c *Catalog) validateCase(q Case, root *os.Root) error {
	if len(q.Scenarios) == 0 || q.Source == "" || q.License == "" || q.Expect.Intent == "" {
		return fmt.Errorf("missing scenarios, source, license or expected intent")
	}
	if q.Extension == "" && (len(q.Input) == 0 || len(q.Expect.Rules)+len(q.Rubric) == 0) {
		return fmt.Errorf("ordinary case requires input and grading criteria")
	}
	switch q.Extension {
	case "", "legacy-live", "legacy-roleplay", "steer-v1", "compression-v1", "callback-v1":
	default:
		return fmt.Errorf("unknown extension %q", q.Extension)
	}
	for i, d := range q.Rubric {
		if d.Name == "" || !d.NA && d.Examples[d.Min] == "" || slices.ContainsFunc(q.Rubric[:i], func(other Dimension) bool { return other.Name == d.Name }) {
			return fmt.Errorf("invalid or duplicate rubric %q", d.Name)
		}
	}
	for i, id := range q.Scenarios {
		s, ok := c.Scenarios[id]
		if !ok || slices.Contains(q.Scenarios[:i], id) {
			return fmt.Errorf("unknown or duplicate scenario %q", id)
		}
		for _, cap := range q.Requires {
			if !slices.Contains(s.Capabilities, cap) {
				return fmt.Errorf("scenario %q lacks %q", id, cap)
			}
		}
		ms, err := messages(s, s.History, q.Input, root)
		if err != nil {
			return fmt.Errorf("scenario %q: %w", id, err)
		}
		for _, r := range q.Expect.Rules {
			if r.Type == "" || r.Count != nil && *r.Count < 0 || r.Segment < 0 {
				return fmt.Errorf("invalid rule %+v", r)
			}
			switch r.Type {
			case "count":
			case "text", "segments":
				if r.Value == "" {
					return fmt.Errorf("%s requires value", r.Type)
				}
			case "message", "target", "file":
				if r.Target == "" || r.Type == "file" && r.Value != "present" && r.Value != "absent" {
					return fmt.Errorf("invalid %s target or value", r.Type)
				}
			case "action", "receipt":
				if r.Source == "" || r.Type == "receipt" && !slices.Contains([]string{"success", "failed", "denied", "unsupported", "unknown"}, r.Value) {
					return fmt.Errorf("invalid %s source or value", r.Type)
				}
			case "media":
				parts := ms[r.Source]
				if r.Segment >= len(parts) || parts[r.Segment].Fixture == "" {
					return fmt.Errorf("scenario %q: invalid source %q segment %d", id, r.Source, r.Segment)
				}
			default:
				return fmt.Errorf("unknown rule %q", r.Type)
			}
		}
	}
	return nil
}

// Expand 按清单顺序展开显式组合，重复序号从 1 开始。
func (c *Catalog) Expand(suiteID string) ([]Attempt, error) {
	suite, ok := c.Suites[suiteID]
	if !ok {
		return nil, fmt.Errorf("unknown suite %q", suiteID)
	}
	var attempts []Attempt
	for _, e := range suite.Entries {
		for i := range e.Repeat {
			attempts = append(attempts, Attempt{e.CaseID, c.Cases[e.CaseID].Version, e.ScenarioID, c.Scenarios[e.ScenarioID].Version, e.Variant, i + 1})
		}
	}
	return attempts, nil
}
