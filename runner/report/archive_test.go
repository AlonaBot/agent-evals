package report

import (
	"encoding/json"
	"encoding/xml"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/AlonaBot/agent-evals/runner/schema"
)

func sample(t *testing.T, id, revision string, day int) Import {
	b := Import{Meta: Meta{ID: id, Agent: strings.Repeat(revision, 40), Core: strings.Repeat("c", 40), Adapter: strings.Repeat("d", 40), Evals: strings.Repeat("e", 40), SDK: "v1", Time: time.Date(2026, 1, day, 0, 0, 0, 0, time.UTC), Stage: "model", Scope: "full", Suite: "delivery", Model: "scripted", Parameters: "temperature-0", Persona: "default-v1", Judge: "fixed", Policy: "allow", Rules: "1"}, Public: map[string]Summary{}}
	catalog, err := schema.Load("../..")
	if err != nil {
		t.Fatal(err)
	}
	plan, err := catalog.Expand(b.Suite)
	if err != nil {
		t.Fatal(err)
	}
	b.SuiteVersion = catalog.Suites[b.Suite].Version
	for _, p := range plan {
		b.Plan = append(b.Plan, p)
		key := fmt.Sprintf("item-%d", len(b.Plan))
		b.Results = append(b.Results, schema.Result{Format: 1, BatchID: id, AttemptID: key, Attempt: p, Status: schema.Passed, ModelCalls: new(1), ToolCalls: new(2), DurationMS: int64(len(b.Plan)) * 10, Reason: "SECRET", Evidence: []string{"SECRET"}, Judgments: []schema.Judgment{{Reason: "SECRET"}}, Review: &schema.Judgment{Reason: "SECRET"}, StopReason: "SECRET", Costs: []schema.Cost{{Role: "agent", Model: "scripted", Currency: "USD", Actual: new(0.01), InputTokens: new(int64(100))}}})
		b.Public[key] = Summary{Actions: "发出一张图", Dialogue: "再发一次", Intent: "重发图片", Basis: "发送次数"}
	}
	return b
}
func read(t *testing.T, root, path string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, path))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}
func requireText(t *testing.T, text string, parts ...string) {
	t.Helper()
	for _, p := range parts {
		if !strings.Contains(text, p) {
			t.Errorf("missing %q", p)
		}
	}
}

func TestArchive(t *testing.T) {
	root := t.TempDir()
	base := sample(t, "base", "a", 1)
	candidate := sample(t, "candidate", "b", 2)
	base.Results[0].Status = schema.Failed
	candidate.Results[9].Status = schema.Failed
	candidate.Baseline = base.ID
	add := func(in Input) {
		t.Helper()
		in.CatalogRoot = "../.."
		if err := Generate(root, in, false); err != nil {
			t.Fatal(err)
		}
		if err := Generate(root, Input{}, true); err != nil {
			t.Fatal(err)
		}
	}
	add(Input{Releases: map[string]string{"v0.7.0": base.Agent}, Batches: []Import{base, candidate}})
	requireText(t, read(t, root, "next/README.md"), "改善", "退步", "9/9", "5/6", "达到验收要求", "合成对话", "P50 为 80", "P95 为 150", "模型调用 15", "工具调用 30", "USD 实扣 0.15", "每任务 0.01")
	other := sample(t, "adapter", "b", 3)
	other.Adapter = strings.Repeat("f", 40)
	other.Baseline = candidate.ID
	part := sample(t, "part", "b", 4)
	part.Scope = "partial"
	part.Retest = other.ID
	part.Plan = part.Plan[:1]
	part.Results = part.Results[:1]
	part.Focus = nil
	part.Public = nil
	part.Results[0].Veto = true
	later := sample(t, "later", "3", 5)
	last := sample(t, "last", "4", 6)
	diff := sample(t, "different", "4", 7)
	diff.Judge = "changed"
	add(Input{Releases: map[string]string{"v0.7.1": candidate.Agent, "v0.7.2": strings.Repeat("5", 40), "v0.8.0": later.Agent, "v0.10.0": last.Agent}, Batches: []Import{other, part, later, last, diff}})
	requireText(t, read(t, root, "v0.7.x/README.md"), "v0.7.0", "v0.7.1", "待测补丁为 v0.7.2", "适配器变化", "局部复测", "复测来源")
	if strings.Contains(read(t, root, "next/results.json"), "candidate") {
		t.Fatal("published batch left in next")
	}
	requireText(t, read(t, root, "README.md"), "charts/trend-1.svg", "v0.7.1 · adapter", "v0.8.0", "v0.10.0")
	trend := read(t, root, "charts/trend-1.svg")
	requireText(t, trend, "adapter", "later", "last")
	if strings.Contains(trend, "different") || strings.Contains(trend, "part") {
		t.Fatal("incomparable trend")
	}
	if err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if strings.Contains(string(data), "SECRET") {
			t.Fatalf("private data in %s", path)
		}
		if filepath.Ext(path) == ".svg" {
			return xml.Unmarshal(data, new(struct{}))
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := Generate(root, Input{CatalogRoot: "../..", Batches: []Import{base}}, false); err == nil {
		t.Fatal("replaced first run")
	}
	if err := os.WriteFile(filepath.Join(root, "README.md"), []byte("stale"), 0644); err != nil {
		t.Fatal(err)
	}
	if Generate(root, Input{}, true) == nil {
		t.Fatal("stale report accepted")
	}
}
func TestDenominatorAndConditions(t *testing.T) {
	raw := sample(t, "trial", "a", 1)
	for i, status := range []string{schema.Error, schema.Inconclusive, schema.Skipped, schema.Unsupported, schema.Failed} {
		raw.Results[i].Status = status
	}
	raw.Results = raw.Results[:14]
	raw.Public = nil
	b, err := project(raw)
	if err != nil {
		t.Fatal(err)
	}
	all, focus, rest := b.scores()
	if all.planned != 15 || all.passed != 9 || all.valid != 10 || focus.passed != 4 || rest.passed != 5 {
		t.Fatal(all, focus, rest)
	}
	b.Attempts[6].Veto = true
	if b.conclusion() != "否决项触发，验收失败" {
		t.Fatal(b.conclusion())
	}
	b.Attempts[0].Status = "pass"
	if b.validate() == nil {
		t.Fatal("invalid status")
	}
	l, _ := project(sample(t, "old", "a", 1))
	r, _ := project(sample(t, "new", "a", 2))
	r.Plan[0].CaseVersion += "-changed"
	r.Plan[9].CaseID = "new-case"
	var out strings.Builder
	compare(&out, l, r, map[string]string{})
	requireText(t, out.String(), "新增题目", "不可比", "本批未覆盖")
}
func TestCosts(t *testing.T) {
	b := sample(t, "cost", "a", 1).Meta
	b.Prices = []Price{{Role: "agent", Model: "m", Currency: "USD", Source: "price-v1", Effective: b.Time, Cached: "included", Reasoning: "included", InputRate: new(2.), OutputRate: new(4.), CachedRate: new(1.), ReasoningRate: new(6.)}}
	batch := Batch{Meta: b}
	c := Charge{Role: "agent", Model: "m", Input: new(int64(100)), Cached: new(int64(40)), Output: new(int64(20)), Reasoning: new(int64(10))}
	key, n, ok := batch.amount(c)
	if !ok || key != "USD 估算" || math.Abs(n-260e-6) > 1e-12 {
		t.Fatal(key, n, ok)
	}
	c.Currency = "USD"
	c.Estimated = new(33.)
	c.Actual = new(0.)
	if key, n, ok = batch.amount(c); !ok || n != 0 || key != "USD 实扣" {
		t.Fatal(key, n, ok)
	}
	e := batch.metrics([]Attempt{{Status: schema.Failed, Costs: []Charge{c, {Role: "judge"}, {Role: "participant", Actual: new(1.), Currency: "EUR"}}}})
	requireText(t, e.cost(1), "覆盖 2/3", "EUR 实扣 1", "其余未知")
	if strings.Contains(e.cost(1), "每任务") {
		t.Fatal("incomplete cost averaged")
	}
	if e.roles["judge"] == nil {
		t.Fatal("missing judge")
	}
}

func TestRerunAndMigration(t *testing.T) {
	root := t.TempDir()
	base := sample(t, "first", "a", 1)
	base.Results[0].Status = schema.Failed
	rerun := sample(t, "again", "a", 2)
	rerun.Retest = base.ID
	if err := Generate(root, Input{CatalogRoot: "../..", Batches: []Import{base, rerun}}, false); err != nil {
		t.Fatal(err)
	}
	requireText(t, read(t, root, "next/README.md"), "同条件波动", "failed", "平均耗时 80.00", "原结论为「未达验收要求」")
	if err := Generate(root, Input{Releases: map[string]string{"v1.0.0": base.Agent}}, false); err != nil {
		t.Fatal(err)
	}
	if matches, err := filepath.Glob(filepath.Join(root, "next/charts/*.svg")); err != nil || len(matches) > 0 {
		t.Fatal(matches, err)
	}
	requireText(t, read(t, root, "v1.0.x/README.md"), "failed", "charts/ability-first-again.svg")
	if err := Generate(root, Input{}, true); err != nil {
		t.Fatal(err)
	}
}

func TestDeliveryRequiresFixedPlan(t *testing.T) {
	for name, mutate := range map[string]func(*schema.Attempt){
		"case":          func(p *schema.Attempt) { p.CaseID = "delivery-clarify" },
		"case version":  func(p *schema.Attempt) { p.CaseVersion += "-changed" },
		"scene":         func(p *schema.Attempt) { p.ScenarioID = "delivery-pair" },
		"scene version": func(p *schema.Attempt) { p.ScenarioVersion += "-changed" },
		"variant":       func(p *schema.Attempt) { p.Variant = "swapped" },
		"repeat":        func(p *schema.Attempt) { p.Repeat = 2 },
	} {
		t.Run(name, func(t *testing.T) {
			b := sample(t, "candidate", "b", 1)
			mutate(&b.Plan[9])
			b.Results[9].Attempt = b.Plan[9]
			if err := Generate(t.TempDir(), Input{CatalogRoot: "../..", Batches: []Import{b}}, false); err == nil {
				t.Fatal("accepted altered plan and matching result")
			}
		})
	}
}

func TestMissingCapabilityBlocksFiveOfSix(t *testing.T) {
	b := sample(t, "candidate", "b", 1)
	b.Results[10].Status = schema.Failed
	b.Results[10].MissingCapabilities = []string{"message.delete", "delete_others"}
	root := t.TempDir()
	if err := Generate(root, Input{CatalogRoot: "../..", Batches: []Import{b}}, false); err != nil {
		t.Fatal(err)
	}
	if err := Generate(root, Input{}, true); err != nil {
		t.Fatal(err)
	}
	requireText(t, read(t, root, "next/results.json"), `"missing_capabilities"`, `"message.delete"`)
	requireText(t, read(t, root, "next/README.md"), "缺少必需能力，候选验收失败", "|其他|5/6|≥ 5/6|失败|", "缺少能力 message.delete、delete_others")
}

func TestPartialRepeatAndStage(t *testing.T) {
	first, _ := project(sample(t, "first", "a", 1))
	first.Stage = "framework"
	first.Attempts[1].Status = schema.Failed
	if first.conclusion() != "未达验收要求" {
		t.Fatal(first.conclusion())
	}
	part, _ := project(sample(t, "part", "a", 2))
	part.Stage, part.Scope, part.Retest = "framework", "partial", first.ID
	part.Plan, part.Attempts = part.Plan[1:2], part.Attempts[1:2]
	var out strings.Builder
	compare(&out, first, part, map[string]string{})
	requireText(t, out.String(), "|0/1|1/1|同条件波动|", "first / item-2")
	first.Attempts[1].Status, first.Attempts[10].Status = schema.Passed, schema.Failed
	if first.conclusion() != "未达验收要求" {
		t.Fatal(first.conclusion())
	}
	first.Stage = "model"
	if first.conclusion() != "达到验收要求" {
		t.Fatal(first.conclusion())
	}
	first.Attempts[10].Status = schema.Error
	out.Reset()
	summary(&out, Batch{}, first)
	requireText(t, out.String(), "未完成")
}

func TestMissingCallCost(t *testing.T) {
	b, _ := project(sample(t, "trial", "a", 1))
	b.Attempts[0].ModelCalls = new(2)
	e := b.metrics(b.Attempts[:1])
	requireText(t, e.cost(1), "覆盖 1/2", "其余未知")
	if e.tokens[0].full() || strings.Contains(e.cost(1), "每任务") {
		t.Fatal(e)
	}
}

func TestArchivedVersionAndCurrentPlan(t *testing.T) {
	root := t.TempDir()
	old := sample(t, "old", "a", 1)
	current := sample(t, "current", "b", 2)
	if err := Generate(root, Input{CatalogRoot: "../..", Releases: map[string]string{"v1.0.0": old.Agent, "v1.1.0": current.Agent}, Batches: []Import{old}}, false); err != nil {
		t.Fatal(err)
	}
	// 模拟首个次版本使用旧题，历史计划和结果均指向当时版本。
	path := "v1.0.x/results.json"
	data := read(t, root, path)
	var ar Archive
	if err := json.Unmarshal([]byte(data), &ar); err != nil {
		t.Fatal(err)
	}
	ar.Batches[0].Plan[9].CaseVersion = "old"
	ar.Batches[0].Attempts[9].CaseVersion = "old"
	encoded, err := json.Marshal(ar)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, path), encoded, 0600); err != nil {
		t.Fatal(err)
	}
	if err := Generate(root, Input{CatalogRoot: "../..", Batches: []Import{current}}, false); err != nil {
		t.Fatal(err)
	}
	if err := Generate(root, Input{}, true); err != nil {
		t.Fatal(err)
	}
	requireText(t, read(t, root, "README.md"), "计划变化", "不可比", "|模型调用|14|14|")
	requireText(t, read(t, root, path), `"case_version": "old"`)
}
