package execute

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"github.com/AlonaBot/agent-evals/runner/grading"
	"github.com/AlonaBot/agent-evals/runner/schema"
)

// JudgeConfig 独立配置评审模型，离线时 replay 为固定判词。
type JudgeConfig struct {
	Model   string          `json:"model"`
	BaseURL string          `json:"base_url,omitempty"`
	APIKey  string          `json:"api_key,omitempty"`
	Replay  json.RawMessage `json:"replay,omitempty"`
}

type usage struct {
	Input  *int64 `json:"prompt_tokens"`
	Output *int64 `json:"completion_tokens"`
	Prompt struct {
		Cached *int64 `json:"cached_tokens"`
	} `json:"prompt_tokens_details"`
	Completion struct {
		Reasoning *int64 `json:"reasoning_tokens"`
	} `json:"completion_tokens_details"`
}

func (u usage) record(c *schema.Cost) {
	c.InputTokens = u.Input
	c.OutputTokens = u.Output
	c.CachedTokens = u.Prompt.Cached
	c.ReasoningTokens = u.Completion.Reasoning
}

// meter 采用本次流最后一份累计用量，缺失字段保留未知。
func meter(stream []byte, c *schema.Cost, tools *int) error {
	seen := map[[2]int]bool{}
	for line := range bytes.Lines(stream) {
		data, ok := bytes.CutPrefix(line, []byte("data:"))
		if !ok {
			continue
		}
		data = bytes.TrimSpace(data)
		if bytes.Equal(data, []byte("[DONE]")) {
			continue
		}
		var chunk struct {
			Usage   *usage
			Choices []struct {
				Index int
				Delta struct {
					Tools []struct{ Index int } `json:"tool_calls"`
				}
			}
		}
		if err := json.Unmarshal(data, &chunk); err != nil {
			return fmt.Errorf("decode usage: %w", err)
		}
		for _, choice := range chunk.Choices {
			for _, call := range choice.Delta.Tools {
				seen[[2]int{choice.Index, call.Index}] = true
			}
		}
		if chunk.Usage != nil {
			chunk.Usage.record(c)
		}
	}
	*tools += len(seen)
	return nil
}

func (c Config) preflight(q schema.Case, s schema.Scenario) (schema.Result, bool) {
	var missing []string
	for _, name := range q.Requires {
		if !slices.Contains(s.Capabilities, name) || c.Capabilities != nil && !slices.Contains(c.Capabilities, name) {
			missing = append(missing, name)
		}
	}
	return grading.Preflight(missing, c.Baseline, c.Skip[q.ID])
}

func (c Config) grade(ctx context.Context, dir string, q schema.Case, s schema.Scenario, o schema.Observation) schema.Result {
	j := c.Judge
	if j == nil {
		return grading.Grade(q, s, o)
	}
	called := false
	result := grading.GradeWithJudge(ctx, q, s, o, grading.Judge{Model: j.Model, Complete: func(ctx context.Context, model, system, input string) ([]byte, schema.Cost, error) {
		var cost schema.Cost
		body, err := json.Marshal(map[string]any{"model": model, "messages": []map[string]string{{"role": "system", "content": system}, {"role": "user", "content": input}}})
		if err != nil {
			return nil, cost, err
		}
		if err := os.WriteFile(filepath.Join(dir, "judge-request.json"), body, 0600); err != nil {
			return nil, cost, err
		}
		if j.Replay != nil {
			called = true
			return j.Replay, cost, os.WriteFile(filepath.Join(dir, "judge-response.json"), j.Replay, 0600)
		}
		before := *c.remaining
		raw, err := c.post(ctx, j.BaseURL, j.APIKey, body)
		called = before != *c.remaining
		if err != nil {
			return nil, cost, err
		}
		if err := os.WriteFile(filepath.Join(dir, "judge-response.json"), raw, 0600); err != nil {
			return nil, cost, err
		}
		var response struct {
			Usage   usage
			Choices []struct{ Message struct{ Content string } }
		}
		if err := json.Unmarshal(raw, &response); err != nil {
			return nil, cost, err
		}
		response.Usage.record(&cost)
		if len(response.Choices) == 0 {
			return nil, cost, fmt.Errorf("judge returned no choices")
		}
		return []byte(response.Choices[0].Message.Content), cost, nil
	}})
	// 判分器为回调预留一笔费用，预算拒绝或写入请求失败时未发起调用。
	if !called && len(result.Costs) > len(o.Costs) {
		result.Costs = result.Costs[:len(o.Costs)]
	}
	return result
}
