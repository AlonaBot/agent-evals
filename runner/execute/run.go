package execute

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/AlonaBot/agent-evals/runner/schema"
)

// Model 只包含测试进程需要的模型能力和人格。
type Model struct {
	Model           string   `json:"model"`
	Protocol        string   `json:"protocol"`
	ContextWindow   int      `json:"context_window"`
	MaxOutputTokens int      `json:"max_output_tokens"`
	InputModalities []string `json:"input_modalities"`
	Persona         string   `json:"persona,omitempty"`
}

// Config 的服务地址、凭据和回放脚本仅供宿主使用。
type Config struct {
	Model
	Baseline     bool              `json:"baseline,omitempty"`
	Capabilities []string          `json:"capabilities,omitempty"`
	Skip         map[string]string `json:"skip,omitempty"`
	Judge        *JudgeConfig      `json:"judge,omitempty"`
	MaxRequests  int               `json:"max_requests,omitempty"`
	remaining    *int
	BaseURL      string            `json:"base_url,omitempty"`
	APIKey       string            `json:"api_key,omitempty"`
	Replay       []json.RawMessage `json:"replay,omitempty"`
}

// ReadConfig 仅在显式授权的 live 模式启用带凭据的宿主转发。
func ReadConfig(path string, live bool) (Config, error) {
	var c Config
	f, err := os.Open(path)
	if err != nil {
		return c, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return c, err
	}
	if info.Mode().Perm()&0077 != 0 {
		return c, fmt.Errorf("private config requires owner-only permissions")
	}
	dec := json.NewDecoder(f)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&c); err != nil {
		return c, err
	}
	if err := dec.Decode(new(any)); err != io.EOF {
		return c, fmt.Errorf("unexpected trailing config data: %v", err)
	}
	if c.Model.Model == "" || c.ContextWindow <= 0 || c.MaxOutputTokens <= 0 || len(c.InputModalities) == 0 || c.Protocol != "openai" && c.Protocol != "openai-compatible" {
		return c, fmt.Errorf("missing model settings or unsupported protocol")
	}
	if live {
		if !endpoint(c.BaseURL, c.APIKey) || c.Replay != nil || c.MaxRequests <= 0 {
			return c, fmt.Errorf("live requires HTTPS base_url, api_key and positive max_requests without replay")
		}
		c.remaining = new(c.MaxRequests)
	} else if c.BaseURL != "" || c.APIKey != "" || len(c.Replay) == 0 {
		return c, fmt.Errorf("offline run requires replay without credentials")
	}
	if j := c.Judge; j != nil && (j.Model == "" || live && (!endpoint(j.BaseURL, j.APIKey) || j.Replay != nil) || !live && (j.BaseURL != "" || j.APIKey != "" || j.Replay == nil)) {
		return c, fmt.Errorf("invalid judge model or connection for selected mode")
	}
	return c, nil
}

func endpoint(base, key string) bool {
	u, err := url.Parse(base)
	return err == nil && u.Scheme == "https" && u.Host != "" && u.User == nil && u.RawQuery == "" && u.Fragment == "" && key != ""
}

// relay 返回一条完整的 Chat Completions SSE 流。回放每次消费一个 delta。
func (c Config) relay(ctx context.Context, body []byte, index int) ([]byte, error) {
	if c.Replay != nil {
		if index >= len(c.Replay) {
			return nil, fmt.Errorf("replay exhausted at request %d", index+1)
		}
		var delta map[string]any
		if err := json.Unmarshal(c.Replay[index], &delta); err != nil {
			return nil, err
		}
		finish := "stop"
		if delta["tool_calls"] != nil {
			finish = "tool_calls"
		}
		raw, err := json.Marshal(delta)
		if err != nil {
			return nil, err
		}
		return fmt.Appendf(nil, "data: {\"id\":\"replay\",\"object\":\"chat.completion.chunk\",\"choices\":[{\"index\":0,\"delta\":%s,\"finish_reason\":null}]}\n\ndata: {\"id\":\"replay\",\"object\":\"chat.completion.chunk\",\"choices\":[{\"index\":0,\"delta\":{},\"finish_reason\":%q}]}\n\ndata: [DONE]\n\n", raw, finish), nil
	}
	var req struct{ Model string }
	if err := json.Unmarshal(body, &req); err != nil {
		return nil, err
	}
	if req.Model != c.Model.Model {
		return nil, fmt.Errorf("unexpected requested model %q", req.Model)
	}
	return c.post(ctx, c.BaseURL, c.APIKey, body)
}

func (c Config) post(ctx context.Context, base, key string, body []byte) ([]byte, error) {
	if c.remaining == nil || *c.remaining <= 0 {
		return nil, fmt.Errorf("request budget exhausted")
	}
	r, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(base, "/")+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Authorization", "Bearer "+key)
	client := http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	*c.remaining--
	res, err := client.Do(r)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	data, err := io.ReadAll(res.Body)
	if err != nil {
		return nil, err
	}
	if res.StatusCode/100 != 2 {
		return nil, fmt.Errorf("upstream %s: %s", res.Status, bytes.ReplaceAll(data, []byte(key), []byte("[REDACTED]")))
	}
	return data, nil
}

// Run 启动单轮无外网容器。仅挂载测试程序和本轮素材，宿主私有目录保存请求与原始回执。
func (b Build) Run(ctx context.Context, dir, fixtures string, s schema.Scenario, input []schema.Message, c Config) (schema.Observation, error) {
	var obs schema.Observation
	assets := filepath.Join(dir, "fixtures")
	if err := os.Mkdir(assets, 0755); err != nil {
		return obs, err
	}
	var source *os.Root
	defer func() {
		if source != nil {
			source.Close()
		}
	}()
	copyAsset := func(name string) error {
		if name == "" {
			return nil
		}
		if !filepath.IsLocal(name) {
			return fmt.Errorf("invalid fixture %q", name)
		}
		to := filepath.Join(assets, name)
		if err := os.MkdirAll(filepath.Dir(to), 0755); err != nil {
			return err
		}
		if source == nil {
			r, err := os.OpenRoot(fixtures)
			if err != nil {
				return err
			}
			source = r
		}
		data, err := source.ReadFile(name)
		if err != nil {
			return err
		}
		if err := os.WriteFile(to, data, 0644); err != nil {
			return err
		}
		return os.Chmod(to, 0644)
	}
	for _, m := range append(s.History[:len(s.History):len(s.History)], input...) {
		for _, seg := range m.Message {
			if err := copyAsset(seg.Fixture); err != nil {
				return obs, err
			}
		}
	}
	for _, f := range s.Files {
		if err := copyAsset(f.Fixture); err != nil {
			return obs, err
		}
	}
	// 即使宿主 umask 为 077，也要允许容器内的非特权进程遍历只读素材目录。
	if err := filepath.WalkDir(assets, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return os.Chmod(path, 0755)
		}
		return nil
	}); err != nil {
		return obs, err
	}
	// plugintest 用 go list 定位插件包。仅提供包标识，让 Agent 从真实编译产物内嵌的 component.FromFS 加载资源。
	cmd := exec.CommandContext(ctx, "docker", "run", "--pull=never", "--rm", "--log-driver=none", "-i",
		"--network=none", "--read-only", "--cap-drop=ALL", "--security-opt=no-new-privileges", "--user=65534:65534",
		"--tmpfs=/tmp:rw,exec,mode=1777", "-e", "HOME=/tmp", "-w", "/tmp", "-e", "GOPROXY=off", "-e", "GOTOOLCHAIN=local",
		"-v", b.Binary+":/attempt:ro", "-v", assets+":/fixtures:ro", "golang:1.27-alpine", "sh", "-ec", `mkdir /tmp/project && cd /tmp/project
 printf "module %s\n" "$1" >go.mod
 echo "package agent" >agent.go
 exec /attempt -test.run=^TestAttempt$ -test.v`, "sh", agentModule)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return obs, err
	}
	defer stdin.Close()
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return obs, err
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		return obs, err
	}
	enc := json.NewEncoder(stdin)
	err = enc.Encode(struct {
		Model
		Scenario schema.Scenario
		Input    []schema.Message
	}{c.Model, s, input})
	reader := bufio.NewReader(stdout)
	seen := false
	count := 0
	tools := 0
	var costs []schema.Cost
	var log bytes.Buffer
	for err == nil {
		var line string
		line, err = reader.ReadString('\n')
		if err == io.EOF {
			err = nil
			break
		}
		if err != nil {
			break
		}
		switch {
		case strings.HasPrefix(line, "EVAL_REQUEST "), strings.HasPrefix(line, "EVAL_PARTICIPANT "):
			prefixName, raw, _ := strings.Cut(line, " ")
			role := "agent"
			if prefixName == "EVAL_PARTICIPANT" {
				role = "participant"
			}
			body := []byte(raw)
			count++
			prefix := filepath.Join(dir, fmt.Sprintf("call-%d", count))
			err = os.WriteFile(prefix+".json", body, 0600)
			if err != nil {
				break
			}
			var reply []byte
			before := 0
			if c.remaining != nil {
				before = *c.remaining
			}
			reply, err = c.relay(ctx, body, count-1)
			if err != nil && (c.remaining == nil || before == *c.remaining) {
				break
			}
			cost := schema.Cost{Role: role, Model: c.Model.Model}
			if err == nil {
				err = os.WriteFile(prefix+".sse", reply, 0600)
			}
			if err == nil {
				err = meter(reply, &cost, &tools)
			}
			costs = append(costs, cost)
			if err == nil {
				err = enc.Encode(reply)
			}
		case strings.HasPrefix(line, "EVAL_OBSERVATION "):
			err = json.Unmarshal([]byte(strings.TrimPrefix(line, "EVAL_OBSERVATION ")), &obs)
			seen = true
		default:
			log.WriteString(line)
		}
	}
	stdin.Close()
	if err != nil {
		stdout.Close()
	}
	wait := cmd.Wait()
	obs.Costs = append(obs.Costs, costs...)
	if err == nil && wait == nil && seen {
		obs.ToolCalls = &tools
	}
	if err != nil || wait != nil {
		return obs, fmt.Errorf("attempt: %w\n%s%s", errors.Join(err, wait), log.String(), stderr.String())
	}
	if !seen {
		return obs, fmt.Errorf("missing observation: %s", log.String())
	}
	return obs, nil
}
