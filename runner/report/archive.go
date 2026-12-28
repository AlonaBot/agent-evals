// Package report 从私有执行结果提取公开字段，按 Agent 实际提交归档并重建报告。
package report

import (
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/AlonaBot/agent-evals/runner/schema"
)

// Input 的版本表由维护者核对 tag 后提供。Results 只在导入阶段读取。
type Input struct {
	// CatalogRoot 仅用于新批次核对，默认从当前工作目录加载题库。
	CatalogRoot string            `json:"-"`
	Releases    map[string]string `json:"releases"`
	Batches     []Import          `json:"batches"`
}

// Import 将私有判分结果与按尝试 ID 审核的公开摘要分开。
type Import struct {
	Meta
	Results []schema.Result    `json:"results"`
	Public  map[string]Summary `json:"public"`
}

// Meta 只使用公开的版本代号和固定评测条件。Plan 来自 Catalog.Expand。
type Meta struct {
	ID              string           `json:"id"`
	Time            time.Time        `json:"time"`
	IsBaseline      bool             `json:"is_baseline,omitempty"`
	Baseline        string           `json:"baseline,omitempty"`
	Retest          string           `json:"retest,omitempty"`
	Scope           string           `json:"scope"`
	Stage           string           `json:"stage"`
	Suite           string           `json:"suite"`
	SuiteVersion    string           `json:"suite_version"`
	AgentModified   bool             `json:"agent_modified,omitempty"`
	CoreModified    bool             `json:"core_modified,omitempty"`
	EvalsModified   bool             `json:"evals_modified,omitempty"`
	Agent           string           `json:"agent"`
	Core            string           `json:"core"`
	Adapter         string           `json:"adapter"`
	Evals           string           `json:"evals"`
	SDK             string           `json:"sdk"`
	Model           string           `json:"model"`
	Protocol        string           `json:"protocol,omitempty"`
	ContextWindow   int              `json:"context_window,omitempty"`
	MaxOutputTokens int              `json:"max_output_tokens,omitempty"`
	InputModalities []string         `json:"input_modalities,omitempty"`
	JudgeModel      string           `json:"judge_model,omitempty"`
	JudgePrompt     string           `json:"judge_prompt,omitempty"`
	Parameters      string           `json:"parameters"`
	Persona         string           `json:"persona"`
	Policy          string           `json:"policy"`
	Judge           string           `json:"judge"`
	Rules           string           `json:"rules"`
	Plan            []schema.Attempt `json:"plan"`
	Focus           []string         `json:"focus,omitempty"`
	Prices          []Price          `json:"prices,omitempty"`
}

// Summary 仅接受维护者另行审核的合成案例和动作，禁止从私有原文自动填充。
type Summary struct {
	Cause    string `json:"cause,omitempty"`
	Actions  string `json:"actions,omitempty"`
	Dialogue string `json:"dialogue,omitempty"`
	Intent   string `json:"intent,omitempty"`
	Basis    string `json:"basis,omitempty"`
}

// Archive 每个次版本一份，保留待测标签和所有批次。
type Archive struct {
	Format   int               `json:"format"`
	Releases map[string]string `json:"releases"`
	Batches  []Batch           `json:"batches"`
}

// Batch 保存参与统计的公开事实，不写入派生分数。
type Batch struct {
	Meta
	Tag      string    `json:"tag,omitempty"`
	Attempts []Attempt `json:"attempts"`
}

// Attempt 的身份与计划一致，复测使用关联的新批次。
type Attempt struct {
	schema.Attempt
	ID                  string   `json:"attempt_id"`
	Status              string   `json:"status"`
	Veto                bool     `json:"veto"`
	DurationMS          int64    `json:"duration_ms"`
	ModelCalls          *int     `json:"model_calls,omitempty"`
	ToolCalls           *int     `json:"tool_calls,omitempty"`
	MissingCapabilities []string `json:"missing_capabilities,omitempty"`
	Costs               []Charge `json:"costs,omitempty"`
	Summary
}

var (
	tagPattern    = regexp.MustCompile(`^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)
	commitPattern = regexp.MustCompile(`^[0-9a-f]{40}$`)
	identifier    = regexp.MustCompile(`^[\pL\pN][\pL\pN._:+@-]*$`)
)

func modelName(name string) bool {
	for part := range strings.SplitSeq(name, "/") {
		if !identifier.MatchString(part) {
			return false
		}
	}
	return true
}

func series(tag string) string {
	if tag == "" {
		return "next"
	}
	return tag[:strings.LastIndexByte(tag, '.')] + ".x"
}
func versionOrder(a, b string) int {
	if a == b {
		return 0
	}
	if a == "next" {
		return 1
	}
	if b == "next" {
		return -1
	}
	right := strings.Split(b[1:], ".")
	for i, s := range strings.Split(a[1:], ".") {
		if len(s) != len(right[i]) {
			return len(s) - len(right[i])
		}
		if s != right[i] {
			return strings.Compare(s, right[i])
		}
	}
	return 0
}

func (b Meta) acceptance() bool {
	return b.Scope == "full" && b.Suite == "delivery"
}

var deliveryFocus = []string{"delivery-only", "delivery-resend", "delivery-three"}

func project(in Import) (Batch, error) {
	b := Batch{Meta: in.Meta}
	if b.acceptance() {
		b.Focus = slices.Clone(deliveryFocus)
	}
	slices.Sort(b.Focus)
	for _, r := range in.Results {
		if r.Format != schema.Version || r.BatchID != b.ID {
			return b, fmt.Errorf("invalid result identity %q", r.AttemptID)
		}
		a := Attempt{Attempt: r.Attempt, ID: r.AttemptID, Status: r.Status, ModelCalls: r.ModelCalls, ToolCalls: r.ToolCalls, MissingCapabilities: r.MissingCapabilities, Veto: r.Veto, DurationMS: r.DurationMS, Summary: in.Public[r.AttemptID]}
		for _, c := range r.Costs {
			a.Costs = append(a.Costs, charge(c))
		}
		b.Attempts = append(b.Attempts, a)
	}
	for id := range in.Public {
		if !slices.ContainsFunc(b.Attempts, func(a Attempt) bool { return a.ID == id }) {
			return b, fmt.Errorf("summary without attempt %q", id)
		}
	}
	return b, nil
}

func (b Batch) validate() error {
	if b.Time.IsZero() || len(b.Plan) == 0 || !slices.Contains([]string{"full", "partial", "dynamic"}, b.Scope) || !slices.Contains([]string{"framework", "model", "platform"}, b.Stage) {
		return fmt.Errorf("missing plan, time or invalid scope/stage")
	}
	for _, v := range []string{b.Agent, b.Core, b.Adapter, b.Evals} {
		if !commitPattern.MatchString(v) {
			return fmt.Errorf("expected full component commit, got %q", v)
		}
	}
	if !modelName(b.Model) || b.JudgeModel != "" && !modelName(b.JudgeModel) || b.ContextWindow < 0 || b.MaxOutputTokens < 0 {
		return fmt.Errorf("invalid model settings")
	}
	for _, v := range []string{b.Protocol, b.JudgePrompt} {
		if v != "" && !identifier.MatchString(v) {
			return fmt.Errorf("invalid model identifier %q", v)
		}
	}
	for _, v := range append([]string{b.ID, b.Suite, b.SuiteVersion, b.SDK, b.Parameters, b.Persona, b.Policy, b.Judge, b.Rules}, b.InputModalities...) {
		if !identifier.MatchString(v) {
			return fmt.Errorf("invalid public identifier %q", v)
		}
	}
	slots := map[schema.Attempt]bool{}
	for _, p := range b.Plan {
		for _, v := range []string{p.CaseID, p.CaseVersion, p.ScenarioID, p.ScenarioVersion, p.Variant} {
			if !identifier.MatchString(v) {
				return fmt.Errorf("invalid plan identifier %q", v)
			}
		}
		if p.Repeat < 1 || slots[p] {
			return fmt.Errorf("invalid plan slot %+v", p)
		}
		slots[p] = true
	}
	if b.acceptance() {
		counts := map[string]int{}
		for _, p := range b.Plan {
			counts[p.CaseID]++
			if p.Repeat != counts[p.CaseID] {
				return fmt.Errorf("invalid delivery repeat for %q", p.CaseID)
			}
		}
		if !slices.Equal(b.Focus, deliveryFocus) || len(counts) != 9 || len(b.Plan) != 15 {
			return fmt.Errorf("invalid delivery acceptance plan")
		}
		for _, id := range b.Focus {
			if counts[id] != 3 {
				return fmt.Errorf("expected three attempts for %q", id)
			}
		}
	}
	for _, id := range b.Focus {
		if !slices.ContainsFunc(b.Plan, func(p schema.Attempt) bool { return p.CaseID == id }) {
			return fmt.Errorf("unknown focus case %q", id)
		}
	}
	ids := map[string]bool{}
	for _, a := range b.Attempts {
		if !slots[a.Attempt] || ids[a.ID] || !identifier.MatchString(a.ID) || a.DurationMS < 0 {
			return fmt.Errorf("unexpected or duplicate attempt %q", a.ID)
		}
		delete(slots, a.Attempt)
		ids[a.ID] = true
		switch a.Status {
		case schema.Passed, schema.Failed, schema.Unsupported, schema.Error, schema.Inconclusive, schema.Skipped:
		default:
			return fmt.Errorf("invalid status %q", a.Status)
		}
		for _, capability := range a.MissingCapabilities {
			if !identifier.MatchString(capability) {
				return fmt.Errorf("invalid capability for %q", a.ID)
			}
		}
		for _, s := range []string{a.Actions, a.Cause, a.Dialogue, a.Intent, a.Basis} {
			if strings.Contains(s, "/Users/") || strings.Contains(s, "/home/") || strings.ContainsAny(s, "\n\r|<>[]`\\") || strings.Contains(s, "://") {
				return fmt.Errorf("unsafe public summary %q", a.ID)
			}
		}
		if a.ModelCalls != nil && *a.ModelCalls < 0 || a.ToolCalls != nil && *a.ToolCalls < 0 {
			return fmt.Errorf("negative call count %q", a.ID)
		}
	}
	return b.validateCosts()
}

// Generate 读取既有归档、合并新增批次后重算全部页面。check 模式只比较磁盘内容。
func Generate(root string, in Input, check bool) error {
	releases := map[string]string{}
	batches := map[string]Batch{}
	files, err := filepath.Glob(filepath.Join(root, "*", "results.json"))
	if err != nil {
		return err
	}
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		var ar Archive
		dec := json.NewDecoder(bytes.NewReader(data))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&ar); err != nil {
			return fmt.Errorf("%s: %w", file, err)
		}
		if !json.Valid(data) || ar.Format != schema.Version {
			return fmt.Errorf("invalid archive %s", file)
		}
		for tag, commit := range ar.Releases {
			if !tagPattern.MatchString(tag) || series(tag) != filepath.Base(filepath.Dir(file)) {
				return fmt.Errorf("incorrect release archive %q", tag)
			}
			if _, ok := releases[tag]; ok {
				return fmt.Errorf("duplicate tag %q", tag)
			}
			releases[tag] = commit
		}
		for _, b := range ar.Batches {
			if b.Tag != "" && !tagPattern.MatchString(b.Tag) || series(b.Tag) != filepath.Base(filepath.Dir(file)) || b.Tag != "" && ar.Releases[b.Tag] != b.Agent {
				return fmt.Errorf("incorrect archive for %q", b.ID)
			}
			if _, ok := batches[b.ID]; ok {
				return fmt.Errorf("duplicate batch %q", b.ID)
			}
			batches[b.ID] = b
		}
	}
	for tag, commit := range in.Releases {
		if old, ok := releases[tag]; ok && old != commit {
			return fmt.Errorf("tag %s already archived", tag)
		}
		releases[tag] = commit
	}
	groups := map[string]*Archive{}
	tags := map[string]string{}
	group := func(key string) *Archive {
		if groups[key] == nil {
			groups[key] = &Archive{Format: schema.Version, Releases: map[string]string{}, Batches: []Batch{}}
		}
		return groups[key]
	}
	for tag, commit := range releases {
		if !tagPattern.MatchString(tag) || !commitPattern.MatchString(commit) {
			return fmt.Errorf("invalid release %q", tag)
		}
		if tags[commit] != "" {
			return fmt.Errorf("ambiguous release for %s", commit)
		}
		tags[commit] = tag
		group(series(tag)).Releases[tag] = commit
	}
	// 仅导入时核对当前题库，历史批次使用归档中的版本和计划。
	var delivery []schema.Attempt
	var suiteVersion string
	for _, imp := range in.Batches {
		if imp.acceptance() {
			if delivery == nil {
				catalog, err := schema.Load(in.CatalogRoot)
				if err != nil {
					return err
				}
				delivery, err = catalog.Expand(imp.Suite)
				if err != nil {
					return err
				}
				suiteVersion = catalog.Suites[imp.Suite].Version
			}
			if imp.SuiteVersion != suiteVersion || !slices.Equal(imp.Plan, delivery) {
				return fmt.Errorf("batch %s: plan does not match delivery@%s", imp.ID, suiteVersion)
			}
		}
		b, err := project(imp)
		if err != nil {
			return err
		}
		if _, exists := batches[b.ID]; exists {
			return fmt.Errorf("duplicate batch %q", b.ID)
		}
		batches[b.ID] = b
	}
	for id, b := range batches {
		if err := b.validate(); err != nil {
			return fmt.Errorf("batch %s: %w", id, err)
		}
		for _, ref := range []string{b.Baseline, b.Retest} {
			if ref != "" {
				other, ok := batches[ref]
				if !ok || ref == id || other.Time.After(b.Time) || other.Scope == "dynamic" && b.Scope != "dynamic" {
					return fmt.Errorf("invalid reference %q from %q", ref, id)
				}
			}
		}
		b.Tag = tags[b.Agent]
		if b.AgentModified {
			b.Tag = ""
		}
		batches[id] = b
		g := group(series(b.Tag))
		g.Batches = append(g.Batches, b)
	}
	output := render(groups, batches)
	if groups["next"] == nil && slices.Contains(files, filepath.Join(root, "next", "results.json")) {
		group("next")
		output["next/README.md"] = "# 开发记录\n\n暂无未发布批次。\n"
	}
	for key, g := range groups {
		data, err := json.MarshalIndent(g, "", "  ")
		if err != nil {
			return err
		}
		output[key+"/results.json"] = string(data) + "\n"
	}
	// 正式归档落盘以后才迁移开发记录。
	names := slices.Sorted(maps.Keys(output))
	slices.SortStableFunc(names, func(a, b string) int { return cmp.Compare(priority(a), priority(b)) })
	for _, name := range names {
		path := filepath.Join(root, name)
		data := []byte(output[name])
		if check {
			old, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			if !bytes.Equal(old, data) {
				return fmt.Errorf("stale report %s", name)
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			return err
		}
		if err := replace(path, data); err != nil {
			return err
		}
	}
	// 只清理带生成标记的旧图，保留手工维护的素材。
	for key := range groups {
		charts, err := filepath.Glob(filepath.Join(root, key, "charts", "*.svg"))
		if err != nil {
			return err
		}
		for _, path := range charts {
			if _, ok := output[key+"/charts/"+filepath.Base(path)]; ok {
				continue
			}
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			if !bytes.HasPrefix(data, []byte(svgMarker)) {
				continue
			}
			if check {
				return fmt.Errorf("stale chart %s", path)
			}
			if err := os.Remove(path); err != nil {
				return err
			}
		}
	}
	return nil
}

func priority(name string) int {
	if name == "next/results.json" {
		return 1
	}
	if strings.HasSuffix(name, "/results.json") {
		return 0
	}
	return 2
}

// replace 避免写入中断清空已有归档。
func replace(path string, data []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".report-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if err = f.Chmod(0644); err != nil {
		f.Close()
		return err
	}
	if _, err = f.Write(data); err != nil {
		f.Close()
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}
