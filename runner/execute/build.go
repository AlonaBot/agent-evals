// Package execute 在私有临时目录组装目标 Agent 和模拟平台，并运行独立的测试进程。
package execute

import (
	"debug/buildinfo"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const (
	agentModule = "github.com/AlonaBot/alonabot-agent"
	coreModule  = "github.com/AlonaBot/AlonaBot"
	evalModule  = "github.com/AlonaBot/agent-evals"
)

// Target 指定源码。无 .git 的快照需另指定对应 Git 仓库和提交。
type Target struct{ Path, Repo, Revision string }

// Source 记录实际参与编译的源码及本地差异。
type Source struct {
	Path    string `json:"path"`
	Commit  string `json:"commit"`
	Changes string `json:"changes,omitempty"`
}

// Build 记录构建时选择的模块及产物中核实的依赖。
type Build struct {
	Agent       Source  `json:"agent"`
	Core        *Source `json:"core,omitempty"`
	CoreVersion string  `json:"core_version"`
	CoreDir     string  `json:"core_dir"`
	SDK         string  `json:"sdk"`
	GoVersion   string  `json:"go_version"`
	Simulation  Source  `json:"simulation"`
	Binary      string  `json:"-"`
}

func command(dir, name string, args ...string) (string, error) {
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	cmd.Env = append(cmd.Environ(), "GOWORK=off", "GOPROXY=off", "GOFLAGS=-mod=readonly", "GOOS=linux", "CGO_ENABLED=0", "GIT_OPTIONAL_LOCKS=0")
	b, err := cmd.Output()
	if err != nil {
		if e, ok := err.(*exec.ExitError); ok {
			return "", fmt.Errorf("%s: %w: %s", cmd, err, e.Stderr)
		}
		return "", err
	}
	return strings.TrimSuffix(string(b), "\n"), nil
}

func copyFile(from, to string) error {
	b, err := os.ReadFile(from)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(to), 0700); err != nil {
		return err
	}
	return os.WriteFile(to, b, 0600)
}

// snapshot 保留本地修改和删除，并纳入工作树新增的 Go 源码。
func snapshot(t Target, dest string) (Source, error) {
	root, err := filepath.Abs(t.Path)
	if err != nil {
		return Source{}, err
	}
	repo := t.Repo
	if repo == "" {
		repo = root
	}
	rev := t.Revision
	if rev == "" {
		rev = "HEAD"
	}
	commit, err := command(repo, "git", "rev-parse", "--verify", rev+"^{commit}")
	if err != nil {
		return Source{}, err
	}
	files, err := command(repo, "git", "ls-tree", "-rz", "--name-only", commit)
	if err != nil {
		return Source{}, err
	}
	if t.Repo == "" {
		extra, err := command(repo, "git", "ls-files", "-z", "--cached", "--others", "--exclude-standard", "--", "*.go")
		if err != nil {
			return Source{}, err
		}
		files += extra
	}
	copied := map[string]bool{}
	var added []string
	for _, name := range strings.Split(strings.TrimSuffix(files, "\x00"), "\x00") {
		if copied[name] {
			continue
		}
		copied[name] = true
		path := filepath.Join(root, name)
		info, err := os.Lstat(path)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return Source{}, err
		}
		if !info.Mode().IsRegular() {
			return Source{}, fmt.Errorf("expected regular file %s", path)
		}
		to := filepath.Join(dest, name)
		if err := copyFile(path, to); err != nil {
			return Source{}, err
		}
		if info.Mode()&0100 != 0 {
			if err := os.Chmod(to, 0700); err != nil {
				return Source{}, err
			}
		}
	}
	changes, err := command(repo, "git", "--work-tree="+dest, "diff", "--no-ext-diff", "--name-status", commit, "--")
	if err != nil {
		return Source{}, err
	}
	if t.Repo == "" {
		untracked, err := command(repo, "git", "ls-files", "--others", "--exclude-standard", "--", "*.go")
		if err != nil {
			return Source{}, err
		}
		if untracked != "" {
			added = append(added, untracked)
		}
	}
	return Source{root, commit, strings.TrimSpace(changes + "\n" + strings.Join(added, "\n"))}, nil
}

// Compile 在调用方持有的空临时目录内构建 Linux 测试程序，调用方负责清理。
func Compile(work, root string, agent, core Target) (Build, error) {
	var b Build
	src := filepath.Join(work, "agent")
	var err error
	b.Agent, err = snapshot(agent, src)
	if err != nil {
		return b, err
	}
	goCmd := func(args ...string) (string, error) { return command(src, "go", args...) }
	if core.Path != "" {
		path := filepath.Join(work, "core")
		source, err := snapshot(core, path)
		if err != nil {
			return b, err
		}
		b.Core = &source
		if _, err = goCmd("mod", "edit", "-replace="+coreModule+"="+path); err != nil {
			return b, err
		}
	}
	// 只将共享类型和模拟代码编入测试程序，题库和判分代码留在宿主。
	local := filepath.Join(work, "evals")
	sim, err := os.ReadDir(filepath.Join(root, "runner/simulation"))
	if err != nil {
		return b, err
	}
	for _, f := range sim {
		if strings.HasSuffix(f.Name(), ".go") && !strings.HasSuffix(f.Name(), "_test.go") {
			name := filepath.Join("runner/simulation", f.Name())
			if err := copyFile(filepath.Join(root, name), filepath.Join(local, name)); err != nil {
				return b, err
			}
		}
	}
	for _, name := range []string{"go.mod", "runner/schema/types.go"} {
		if err := copyFile(filepath.Join(root, name), filepath.Join(local, name)); err != nil {
			return b, err
		}
	}
	for from, to := range map[string]string{"execute/worker.go.txt": "worker_test.go", "simulation/bridge.go.txt": "bridge_test.go"} {
		if err := copyFile(filepath.Join(root, "runner", from), filepath.Join(src, "eval", to)); err != nil {
			return b, err
		}
	}
	if _, err = goCmd("mod", "edit", "-require="+evalModule+"@v0.0.0", "-replace="+evalModule+"="+local); err != nil {
		return b, err
	}
	modules, err := goCmd("list", "-f", `{{.Module.Path}}|{{.Module.Version}}|{{.Module.Dir}}|{{if .Module.Replace}}{{.Module.Replace.Path}}{{end}}`, agentModule, coreModule+"/plugintest", coreModule+"/sdk")
	if err != nil {
		return b, err
	}
	lines := strings.Split(modules, "\n")
	if len(lines) != 3 || lines[0] != agentModule+"||"+src+"|" || lines[1] != lines[2] {
		return b, fmt.Errorf("unexpected agent/core/sdk resolution: %s", modules)
	}
	parts := strings.Split(lines[1], "|")
	b.CoreVersion = parts[1]
	b.CoreDir = parts[2]
	b.SDK = lines[2]
	if parts[0] != coreModule || b.CoreVersion == "" || b.Core == nil && parts[3] != "" || b.Core != nil && (parts[3] != filepath.Join(work, "core") || b.CoreDir != parts[3]) {
		return b, fmt.Errorf("unexpected core replacement: %s", lines[1])
	}
	b.Binary = filepath.Join(work, "eval.test")
	if _, err = goCmd("test", "-c", "-o", b.Binary, "./eval"); err != nil {
		return b, err
	}
	if err := os.Chmod(b.Binary, 0755); err != nil {
		return b, err
	}
	info, err := buildinfo.ReadFile(b.Binary)
	if err != nil {
		return b, err
	}
	b.GoVersion = info.GoVersion
	if info.Main.Path != agentModule {
		return b, fmt.Errorf("unexpected main module %s", info.Main.Path)
	}
	for _, dep := range info.Deps {
		if dep.Path == coreModule && dep.Version == b.CoreVersion && (dep.Replace == nil && b.Core == nil || dep.Replace != nil && dep.Replace.Path == b.CoreDir) {
			return b, nil
		}
	}
	return b, fmt.Errorf("compiled core does not match %s", lines[1])
}

func save(path string, v any) error {
	raw, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(raw, '\n'), 0600)
}
