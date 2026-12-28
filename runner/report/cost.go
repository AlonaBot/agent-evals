package report

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/AlonaBot/agent-evals/runner/schema"
)

// Price 的单价按每百万 Token 计。included 表示子项已计入父项数量，separate 表示另列。
type Price struct {
	Role          string    `json:"role"`
	Model         string    `json:"model"`
	Currency      string    `json:"currency"`
	Source        string    `json:"source"`
	Effective     time.Time `json:"effective"`
	Cached        string    `json:"cached"`
	Reasoning     string    `json:"reasoning"`
	InputRate     *float64  `json:"input_rate,omitempty"`
	OutputRate    *float64  `json:"output_rate,omitempty"`
	CachedRate    *float64  `json:"cached_rate,omitempty"`
	ReasoningRate *float64  `json:"reasoning_rate,omitempty"`
}

// Charge 每笔可归属的调用单列。私有 Cost 新增字段不会自动进入公开归档。
type Charge struct {
	Role      string   `json:"role"`
	Model     string   `json:"model,omitempty"`
	Input     *int64   `json:"input_tokens,omitempty"`
	Cached    *int64   `json:"cached_tokens,omitempty"`
	Output    *int64   `json:"output_tokens,omitempty"`
	Reasoning *int64   `json:"reasoning_tokens,omitempty"`
	Currency  string   `json:"currency,omitempty"`
	Actual    *float64 `json:"actual,omitempty"`
	Estimated *float64 `json:"estimated,omitempty"`
}

func charge(c schema.Cost) Charge {
	return Charge{c.Role, c.Model, c.InputTokens, c.CachedTokens, c.OutputTokens, c.ReasoningTokens, c.Currency, c.Actual, c.Estimated}
}
func (b Batch) price(c Charge) *Price {
	for i, p := range b.Prices {
		if c.Role == p.Role && c.Model == p.Model {
			return &b.Prices[i]
		}
	}
	return nil
}
func costRole(role string) bool {
	return slices.Contains([]string{"agent", "judge", "participant", "other"}, role)
}
func (b Batch) validateCosts() error {
	seen := map[[2]string]bool{}
	for _, p := range b.Prices {
		key := [2]string{p.Role, p.Model}
		if seen[key] || p.Effective.IsZero() || p.Effective.After(b.Time) || !identifier.MatchString(p.Source) || !identifier.MatchString(p.Currency) || !modelName(p.Model) || !costRole(p.Role) {
			return fmt.Errorf("invalid price for %q", p.Model)
		}
		seen[key] = true
		for _, mode := range []string{p.Cached, p.Reasoning} {
			if mode != "included" && mode != "separate" {
				return fmt.Errorf("invalid token accounting %q", mode)
			}
		}
		for _, rate := range []*float64{p.InputRate, p.OutputRate, p.CachedRate, p.ReasoningRate} {
			if rate != nil && *rate < 0 {
				return fmt.Errorf("negative rate")
			}
		}
	}
	for _, a := range b.Attempts {
		for _, c := range a.Costs {
			if !costRole(c.Role) || c.Model != "" && !modelName(c.Model) || c.Currency != "" && !identifier.MatchString(c.Currency) {
				return fmt.Errorf("invalid cost identity for %q", a.ID)
			}
			if c.Actual != nil && (*c.Actual < 0 || c.Currency == "") || c.Estimated != nil && *c.Estimated < 0 {
				return fmt.Errorf("invalid amount for %q", a.ID)
			}
			for _, v := range []*int64{c.Input, c.Cached, c.Output, c.Reasoning} {
				if v != nil && *v < 0 {
					return fmt.Errorf("negative tokens for %q", a.ID)
				}
			}
			if p := b.price(c); p != nil {
				if c.Currency != "" && c.Currency != p.Currency {
					return fmt.Errorf("price currency mismatch for %q", a.ID)
				}
				if p.Cached == "included" && c.Input != nil && c.Cached != nil && *c.Input < *c.Cached || p.Reasoning == "included" && c.Output != nil && c.Reasoning != nil && *c.Output < *c.Reasoning {
					return fmt.Errorf("token subset exceeds total for %q", a.ID)
				}
			}
		}
	}
	return nil
}

func portion(total, sub *int64, mode string, rate, subRate *float64) (float64, bool) {
	if total == nil || sub == nil {
		return 0, false
	}
	base := *total
	if mode == "included" {
		base -= *sub
	}
	var amount float64
	if base > 0 {
		if rate == nil {
			return 0, false
		}
		amount = float64(base) * *rate
	}
	if *sub > 0 {
		if subRate == nil {
			return 0, false
		}
		amount += float64(*sub) * *subRate
	}
	return amount / 1e6, true
}
func (b Batch) amount(c Charge) (string, float64, bool) {
	if c.Actual != nil {
		return c.Currency + " 实扣", *c.Actual, true
	}
	p := b.price(c)
	if p == nil {
		return "", 0, false
	}
	if c.Estimated != nil {
		return p.Currency + " 估算", *c.Estimated, true
	}
	input, ok := portion(c.Input, c.Cached, p.Cached, p.InputRate, p.CachedRate)
	output, known := portion(c.Output, c.Reasoning, p.Reasoning, p.OutputRate, p.ReasoningRate)
	return p.Currency + " 估算", input + output, ok && known
}

type metric struct {
	sum          float64
	known, total int
}

func (m *metric) add(value float64, known bool) {
	m.total++
	if known {
		m.sum += value
		m.known++
	}
}
func (m metric) text() string {
	if m.known == 0 && m.total > 0 {
		return fmt.Sprintf("未知（0/%d）", m.total)
	}
	if m.known == 0 {
		return "未知"
	}
	if m.known < m.total {
		return fmt.Sprintf("%g（覆盖 %d/%d）", m.sum, m.known, m.total)
	}
	return fmt.Sprintf("%g", m.sum)
}
func (m metric) full() bool { return m.known > 0 && m.known == m.total }

type usage struct {
	tokens   [4]metric
	money    map[string]float64
	coverage metric
}

func (u *usage) add(b Batch, c Charge) {
	for i, n := range []*int64{c.Input, c.Output, c.Cached, c.Reasoning} {
		if n == nil {
			u.tokens[i].add(0, false)
		} else {
			u.tokens[i].add(float64(*n), true)
		}
	}
	key, v, known := b.amount(c)
	u.coverage.add(0, known)
	if known {
		if u.money == nil {
			u.money = map[string]float64{}
		}
		u.money[key] += v
	}
}
func (u usage) cost(tasks int) string {
	if u.coverage.total == 0 {
		return "—"
	}
	if len(u.money) == 0 {
		return fmt.Sprintf("未知（0/%d）", u.coverage.total)
	}
	var parts []string
	for _, k := range sortedKeys(u.money) {
		value := u.money[k]
		text := fmt.Sprintf("%s %.8g", k, value)
		if tasks > 0 && u.coverage.full() {
			text += fmt.Sprintf("，每任务 %.8g", value/float64(tasks))
		}
		parts = append(parts, text)
	}
	if !u.coverage.full() {
		parts = append(parts, "其余未知")
	}
	return fmt.Sprintf("%s（覆盖 %d/%d）", strings.Join(parts, "，"), u.coverage.known, u.coverage.total)
}

type efficiency struct {
	usage
	roles     map[string]*usage
	calls     [2]metric
	durations []int64
	tasks     int
}

func (b Batch) metrics(attempts []Attempt) efficiency {
	e := efficiency{roles: map[string]*usage{}}
	for _, a := range attempts {
		if a.Status == schema.Skipped || a.Status == schema.Unsupported || len(a.MissingCapabilities) > 0 {
			if len(a.Costs) == 0 {
				continue
			}
		}
		e.tasks++
		if a.DurationMS > 0 {
			e.durations = append(e.durations, a.DurationMS)
		}
		for i, v := range []*int{a.ModelCalls, a.ToolCalls} {
			if v == nil {
				e.calls[i].add(0, false)
			} else {
				e.calls[i].add(float64(*v), true)
			}
		}
		modelRecords := 0
		for _, c := range a.Costs {
			if c.Role != "other" {
				modelRecords++
			}
			e.usage.add(b, c)
			if e.roles[c.Role] == nil {
				e.roles[c.Role] = &usage{}
			}
			e.roles[c.Role].add(b, c)
		}
		missing := 0
		if a.ModelCalls != nil {
			missing = *a.ModelCalls - modelRecords
		}
		if len(a.Costs) == 0 {
			missing = max(1, missing)
		}
		if missing > 0 {
			e.coverage.total += missing
			for i := range e.tokens {
				e.tokens[i].total += missing
			}
		}
	}
	slices.Sort(e.durations)
	return e
}
func (e efficiency) mean() string {
	if len(e.durations) == 0 {
		return "未知"
	}
	var total float64
	for _, ms := range e.durations {
		total += float64(ms)
	}
	return fmt.Sprintf("%.2f", total/float64(len(e.durations)))
}
func (e efficiency) percentile(p float64) string {
	if len(e.durations) == 0 {
		return "未知"
	}
	return fmt.Sprint(e.durations[int(math.Ceil(float64(len(e.durations))*p))-1])
}
