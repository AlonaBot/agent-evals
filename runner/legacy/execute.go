// Package legacy 按统一计划调用原场景脚本。
package legacy

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/AlonaBot/agent-evals/runner/schema"
)

var scripts = map[string]string{
	"legacy-live":     "runner/legacy/live/run.sh",
	"legacy-roleplay": "runner/legacy/roleplay/run.sh",
}

// IsTemplate 判断题目是否由原场景脚本执行。
func IsTemplate(extension string) bool { return scripts[extension] != "" }

// Execute 先核对全部组合，再合并使用同一脚本且重复区间相同的相邻题目。
func Execute(ctx context.Context, catalog *schema.Catalog, plan []schema.Attempt, mode, agent, config, out string) error {
	// 脚本和规范套件都来自评测仓，-root 仅提供选题目录。
	canonical, err := schema.Load(".")
	if err != nil {
		return err
	}
	allowed := make(map[schema.Attempt]string)
	for extension := range scripts {
		attempts, err := canonical.Expand(extension)
		if err != nil {
			return err
		}
		for _, a := range attempts {
			allowed[a] = extension
		}
	}
	for _, a := range plan {
		extension := catalog.Cases[a.CaseID].Extension
		if !IsTemplate(extension) {
			return fmt.Errorf("cannot mix template and ordinary cases: %s", a.CaseID)
		}
		if allowed[a] != extension {
			return fmt.Errorf("unsupported %s combination: %+v", extension, a)
		}
	}
	judge, card, original := os.Getenv("LIVE_JUDGE"), os.Getenv("ROLE_CARD"), os.Getenv("ROLE_ORIGINAL")
	for _, path := range []*string{&agent, &config, &out, &judge, &card, &original} {
		if *path != "" {
			*path, err = filepath.Abs(*path)
			if err != nil {
				return err
			}
		}
	}
	for len(plan) > 0 {
		first := plan[0]
		extension := catalog.Cases[first.CaseID].Extension
		repeat := consecutive(plan)
		ids := []string{first.CaseID}
		n := repeat
		for n < len(plan) {
			next := plan[n]
			if catalog.Cases[next.CaseID].Extension != extension || next.Repeat != first.Repeat || consecutive(plan[n:]) != repeat {
				break
			}
			ids = append(ids, next.CaseID)
			n += repeat
		}
		selection := strings.Join(ids, ",")
		args := []string{scripts[extension], mode, selection, strconv.Itoa(repeat)}
		if extension == "legacy-roleplay" {
			args = append(args, card, original)
		}
		for _, a := range plan[:n] {
			fmt.Printf("case_id=%s case_version=%s scenario_id=%s scenario_version=%s variant=%s repeat=%d\n", a.CaseID, a.CaseVersion, a.ScenarioID, a.ScenarioVersion, a.Variant, a.Repeat)
		}
		cmd := exec.CommandContext(ctx, "sh", args...)
		cmd.Env = append(os.Environ(),
			"AGENT_DIR="+agent, "LIVE_EXACT_IDS=1", "LIVE_ATTEMPT_START="+strconv.Itoa(first.Repeat),
			"LIVE_CONFIG="+config, "LIVE_OUT="+out, "LIVE_JUDGE="+judge, "LIVE_CASES=",
		)
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("%s %s %s repeat %d: %w", extension, mode, selection, first.Repeat, err)
		}
		plan = plan[n:]
	}
	return nil
}

// consecutive 返回首题从当前序号起连续选中的次数。
func consecutive(plan []schema.Attempt) int {
	n := 1
	for n < len(plan) && plan[n].CaseID == plan[0].CaseID && plan[n].Repeat == plan[0].Repeat+n {
		n++
	}
	return n
}
