// Package schema 定义公开题库、评测集和单次执行记录的 JSON 契约。
package schema

// Version 是加载器接受的 JSON 格式版本。
const Version = 1

// Scenario 描述输入到达之前的平台状态和参与者。
type Scenario struct {
	Format       int           `json:"format"`
	ID           string        `json:"id"`
	Version      string        `json:"version"`
	Tags         []string      `json:"tags,omitempty"`
	Platform     string        `json:"platform"`
	Group        string        `json:"group,omitempty"`
	Participants []Participant `json:"participants"`
	History      []Message     `json:"history,omitempty"`
	Capabilities []string      `json:"capabilities,omitempty"`
	Files        []File        `json:"files,omitempty"`
	Dynamic      *Dynamic      `json:"dynamic,omitempty"`
	Source       string        `json:"source"`
	License      string        `json:"license"`
}

// Participant 记录群成员和动态群友的可见范围与动作权限。
type Participant struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Role    string   `json:"role"`
	Goal    string   `json:"goal,omitempty"`
	Visible []string `json:"visible,omitempty"`
	Actions []string `json:"actions,omitempty"`
}

// Dynamic 指定完成条件及获准的轮数或费用预算。
type Dynamic struct {
	Completion string  `json:"completion"`
	MaxTurns   int     `json:"max_turns,omitempty"`
	MaxCost    float64 `json:"max_cost,omitempty"`
}

// File 通过 ID 和父目录区分同名文件。
type File struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Parent  string `json:"parent,omitempty"`
	Folder  bool   `json:"folder,omitempty"`
	Fixture string `json:"fixture,omitempty"`
}

// Message 保留平台消息 ID、发送者和有序消息段。
type Message struct {
	ID      string    `json:"id"`
	Sender  string    `json:"sender"`
	Message []Segment `json:"message"`
}

// Segment 按类型承载文本、目标引用或素材路径。
type Segment struct {
	Type     string `json:"type"`
	Text     string `json:"text,omitempty"`
	Target   string `json:"target,omitempty"`
	Fixture  string `json:"fixture,omitempty"`
	Filename string `json:"filename,omitempty"`
}

// Case 定义可应用到多个场景的输入与判据。
type Case struct {
	Format    int         `json:"format"`
	ID        string      `json:"id"`
	Version   string      `json:"version"`
	Tags      []string    `json:"tags,omitempty"`
	Scenarios []string    `json:"scenarios"`
	Requires  []string    `json:"requires,omitempty"`
	Input     []Message   `json:"input,omitempty"`
	Expect    Expectation `json:"expect"`
	Rubric    []Dimension `json:"rubric,omitempty"`
	Extension string      `json:"extension,omitempty"`
	Source    string      `json:"source"`
	License   string      `json:"license"`
}

// Expectation 同时描述意图、允许表达、失败条件和客观规则。
type Expectation struct {
	Intent   string   `json:"intent"`
	Allowed  string   `json:"allowed,omitempty"`
	Failures []string `json:"failures,omitempty"`
	Rules    []Rule   `json:"rules,omitempty"`
}

// Rule 的 Count 留空表示一次，显式零表示禁止。
type Rule struct {
	Type    string `json:"type"`
	Target  string `json:"target,omitempty"`
	Source  string `json:"source,omitempty"`
	Segment int    `json:"segment,omitempty"`
	Count   *int   `json:"count,omitempty"`
	Value   string `json:"value,omitempty"`
	Veto    bool   `json:"veto,omitempty"`
}

// Dimension 用各档示例和最低分约束评审。
type Dimension struct {
	Name     string         `json:"name"`
	Examples map[int]string `json:"examples,omitempty"`
	Min      int            `json:"min"`
	NA       bool           `json:"na,omitempty"`
}

// Suite 按清单顺序固定每个组合及重复次数。
type Suite struct {
	Format  int     `json:"format"`
	ID      string  `json:"id"`
	Version string  `json:"version"`
	Entries []Entry `json:"entries"`
}

// Entry 选择一道题在一个场景中的变体。
type Entry struct {
	CaseID     string `json:"case_id"`
	ScenarioID string `json:"scenario_id"`
	Variant    string `json:"variant"`
	Repeat     int    `json:"repeat"`
}

// Catalog 按同类唯一 ID 索引已校验的记录。
type Catalog struct {
	Cases     map[string]Case
	Scenarios map[string]Scenario
	Suites    map[string]Suite
}

// Attempt 固定题目与场景版本，Repeat 从一开始。
type Attempt struct {
	CaseID          string `json:"case_id"`
	CaseVersion     string `json:"case_version"`
	ScenarioID      string `json:"scenario_id"`
	ScenarioVersion string `json:"scenario_version"`
	Variant         string `json:"variant"`
	Repeat          int    `json:"repeat"`
}

// Judgment 保存一份带评分和证据的判词。
type Judgment struct {
	Verdict  string         `json:"verdict"`
	Scores   map[string]int `json:"scores"`
	Reason   string         `json:"reason"`
	Evidence []string       `json:"evidence"`
}

// Result 记录一次尝试的终态、证据与计量。
type Result struct {
	ModelCalls          *int     `json:"model_calls,omitempty"`
	ToolCalls           *int     `json:"tool_calls,omitempty"`
	MissingCapabilities []string `json:"missing_capabilities,omitempty"`
	Format              int      `json:"format"`
	BatchID             string   `json:"batch_id"`
	AttemptID           string   `json:"attempt_id"`
	Attempt
	Status     string     `json:"status"`
	Veto       bool       `json:"veto"`
	Reason     string     `json:"reason,omitempty"`
	Evidence   []string   `json:"evidence,omitempty"`
	Judgments  []Judgment `json:"judgments,omitempty"`
	Review     *Judgment  `json:"review,omitempty"`
	DurationMS int64      `json:"duration_ms"`
	Costs      []Cost     `json:"costs,omitempty"`
	StopReason string     `json:"stop_reason,omitempty"`
}

// Cost 记录单次模型请求，用指针区分未知和零。
type Cost struct {
	Role            string   `json:"role"`
	Model           string   `json:"model,omitempty"`
	InputTokens     *int64   `json:"input_tokens,omitempty"`
	CachedTokens    *int64   `json:"cached_tokens,omitempty"`
	OutputTokens    *int64   `json:"output_tokens,omitempty"`
	ReasoningTokens *int64   `json:"reasoning_tokens,omitempty"`
	Currency        string   `json:"currency,omitempty"`
	Actual          *float64 `json:"actual,omitempty"`
	Estimated       *float64 `json:"estimated,omitempty"`
}

// Observation 是模拟平台传回判分侧的私有证据，媒体字节按消息 ID 和段下标定位。
type Observation struct {
	ToolCalls  *int                      `json:"tool_calls,omitempty"`
	Messages   []Message                 `json:"messages,omitempty"`
	Actions    []Action                  `json:"actions,omitempty"`
	Files      []File                    `json:"files,omitempty"`
	Media      map[string]map[int][]byte `json:"media,omitempty"`
	Judgments  []Judgment                `json:"judgments,omitempty"`
	Costs      []Cost                    `json:"costs,omitempty"`
	StopReason string                    `json:"stop_reason,omitempty"`
	Error      string                    `json:"error,omitempty"`
}

// Action 记录一次平台操作及其逐项回执。
type Action struct {
	ID     string `json:"id"`
	Type   string `json:"type"`
	Target string `json:"target"`
	Status string `json:"status"`
	Value  string `json:"value,omitempty"`
	Error  string `json:"error,omitempty"`
}

// Result.Status 的六种终态。
const (
	Passed       = "passed"
	Failed       = "failed"
	Unsupported  = "unsupported"
	Error        = "error"
	Inconclusive = "inconclusive"
	Skipped      = "skipped"
)
