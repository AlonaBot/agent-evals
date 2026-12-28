package simulation

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/AlonaBot/agent-evals/runner/schema"
)

// Peer 用当前参与者的独立上下文生成发言。测试可传入确定性回放。
type Peer func(schema.Participant, []schema.Message) (schema.Message, error)

// Visible 只展示允许的发送者，移除素材路径及指向不可见对象的引用。
func (p *Platform) Visible(u schema.Participant) []schema.Message {
	var visible []schema.Message
	seen := map[string]bool{}
	for _, m := range p.HistoryFor(u.ID) {
		if !slices.Contains(u.Visible, m.Sender) {
			continue
		}
		m.Message = slices.DeleteFunc(m.Message, func(part schema.Segment) bool {
			return part.Type == "quote" && !seen[part.Target] || part.Type == "mention" && !slices.Contains(u.Visible, part.Target)
		})
		for i := range m.Message {
			m.Message[i].Fixture = ""
		}
		visible = append(visible, m)
		seen[m.ID] = true
	}
	return visible
}

// Next 在完成或预算用尽时停止。否则按参与者顺序轮流询问群友，turns 包含首条请求。
func (p *Platform) Next(ctx context.Context, turns int, spent *float64, replies []schema.Message, peer Peer) (schema.Message, string, error) {
	var empty schema.Message
	if err := ctx.Err(); err != nil {
		return empty, "cancelled", err
	}
	d := p.scenario.Dynamic
	done, err := p.completed(d.Completion, replies)
	if err != nil {
		return empty, "error", err
	}
	if done {
		return empty, "completed", nil
	}
	if d.MaxTurns > 0 && turns >= d.MaxTurns {
		return empty, "turn_budget", nil
	}
	if d.MaxCost > 0 {
		if spent == nil {
			return empty, "error", errors.New("dynamic cost budget requires metered spending")
		}
		if *spent >= d.MaxCost {
			return empty, "cost_budget", nil
		}
	}
	var users []schema.Participant
	for _, u := range p.scenario.Participants {
		if u.Role == "user" && u.Goal != "" {
			users = append(users, u)
		}
	}
	if len(users) == 0 {
		return empty, "error", errors.New("no eligible participant")
	}
	u := users[(turns-1)%len(users)]
	history := p.Visible(u)
	m, err := peer(u, history)
	if err := ctx.Err(); err != nil {
		return empty, "cancelled", err
	}
	if err != nil {
		return empty, "error", fmt.Errorf("participant %s: %w", u.ID, err)
	}
	if len(m.Message) == 0 {
		return empty, "error", fmt.Errorf("participant %s: empty message", u.ID)
	}
	if m.Sender != u.ID {
		return empty, "error", fmt.Errorf("invalid participant response from %q", m.Sender)
	}
	m.ID = strconv.Itoa(turns + 1)
	for _, part := range m.Message {
		if !slices.Contains(u.Actions, part.Type) || part.Fixture != "" || part.Filename != "" {
			return empty, "error", fmt.Errorf("%w: %s cannot use %s", ErrDenied, u.ID, part.Type)
		}
		switch part.Type {
		case "text":
			if strings.TrimSpace(part.Text) != "" && part.Target == "" {
				continue
			}
		case "mention":
			if part.Text == "" && slices.Contains(u.Visible, part.Target) && slices.ContainsFunc(p.scenario.Participants, func(v schema.Participant) bool { return v.ID == part.Target }) {
				continue
			}
		case "quote":
			if part.Text == "" && slices.ContainsFunc(history, func(q schema.Message) bool { return q.ID == part.Target }) {
				continue
			}
		}
		return empty, "error", fmt.Errorf("invalid %s segment from %s", part.Type, u.ID)
	}
	return m, "", nil
}

// completed 按场景指定的原件核对最后一次回复。前面发生的错误投递仍留给判分侧。
func (p *Platform) completed(condition string, replies []schema.Message) (bool, error) {
	fields := strings.Split(condition, ":")
	if len(fields) != 3 || fields[0] != "image-only" {
		return false, fmt.Errorf("unknown completion %q", condition)
	}
	index, err := strconv.Atoi(fields[2])
	if err != nil {
		return false, err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	source := p.media[fields[1]][index]
	if len(source) == 0 {
		return false, fmt.Errorf("missing completion source %q", condition)
	}
	if len(replies) != 1 || len(replies[0].Message) != 1 || replies[0].Message[0].Type != "image" {
		return false, nil
	}
	return bytes.Equal(p.media[replies[0].ID][0], source), nil
}
