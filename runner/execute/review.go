package execute

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"

	"github.com/AlonaBot/agent-evals/runner/grading"
	"github.com/AlonaBot/agent-evals/runner/schema"
)

// Review 仅使用已完成批次的本地证据，保存首次判定后更新单轮与批次索引。
func Review(root, batch, id, file string) error {
	if !filepath.IsLocal(id) || filepath.Base(id) != id || !strings.HasPrefix(id, "attempt-") {
		return fmt.Errorf("invalid attempt ID %q", id)
	}
	catalog, err := schema.Load(root)
	if err != nil {
		return err
	}
	raw, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	var j schema.Judgment
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&j); err != nil {
		return fmt.Errorf("manual judgment: %w", err)
	}
	if dec.Decode(new(any)) != io.EOF || !slices.Contains([]string{schema.Passed, schema.Failed, schema.Inconclusive}, j.Verdict) || j.Scores == nil || strings.TrimSpace(j.Reason) == "" || j.Evidence == nil {
		return fmt.Errorf("invalid manual judgment")
	}
	batch, err = filepath.Abs(batch)
	if err != nil {
		return err
	}
	dir, err := os.OpenRoot(batch)
	if err != nil {
		return err
	}
	defer dir.Close()
	// 同批次的两次复核会改写同一份索引，先独占暂存目录再读取。
	const stage = ".review"
	if err := dir.Mkdir(stage, 0700); err != nil {
		return err
	}
	defer dir.RemoveAll(stage)
	read := func(name string, v any) error {
		data, err := dir.ReadFile(name)
		if err != nil {
			return err
		}
		if err := json.Unmarshal(data, v); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		return nil
	}
	var results []schema.Result
	if err := read("results.json", &results); err != nil {
		return err
	}
	idx := slices.IndexFunc(results, func(r schema.Result) bool { return r.AttemptID == id })
	if idx < 0 {
		return fmt.Errorf("attempt %q absent from batch", id)
	}
	target := filepath.Join(id, "result.json")
	var r schema.Result
	if err := read(target, &r); err != nil {
		return err
	}
	if r.Format != schema.Version || r.BatchID != filepath.Base(batch) || !reflect.DeepEqual(r, results[idx]) {
		return fmt.Errorf("%s: inconsistent batch and attempt result", id)
	}
	if r.Review != nil {
		return fmt.Errorf("%s already reviewed", id)
	}
	q, s := catalog.Cases[r.CaseID], catalog.Scenarios[r.ScenarioID]
	if q.ID == "" || s.ID == "" || q.Version != r.CaseVersion || s.Version != r.ScenarioVersion || !slices.Contains(q.Scenarios, s.ID) {
		return fmt.Errorf("%s: case or scenario version mismatch (%s@%s, %s@%s)", id, r.CaseID, r.CaseVersion, r.ScenarioID, r.ScenarioVersion)
	}
	var obs *schema.Observation
	if err := read(filepath.Join(id, "observation.json"), &obs); err != nil {
		return err
	}
	if obs == nil || r.Status == schema.Skipped || r.Status == schema.Unsupported || len(r.MissingCapabilities) > 0 {
		return fmt.Errorf("%s: no execution observation", id)
	}
	// Judge 晚于 observation.json 执行，单轮结果持有完整判词和费用。
	obs.Judgments, obs.Costs = r.Judgments, r.Costs
	reviewed := grading.Review(q, s, *obs, j)
	if reviewed.Status != schema.Passed && reviewed.Status != schema.Failed {
		return fmt.Errorf("%s: review %s, no changes saved: %s", id, reviewed.Status, reviewed.Reason)
	}
	old := r.Status
	r.Status, r.Veto, r.Reason, r.Review = reviewed.Status, reviewed.Veto, reviewed.Reason, reviewed.Review
	for _, e := range reviewed.Evidence {
		if !slices.Contains(r.Evidence, e) {
			r.Evidence = append(r.Evidence, e)
		}
	}
	results[idx] = r
	failed := []schema.Attempt{}
	for _, item := range results {
		if item.Status != schema.Passed {
			failed = append(failed, item.Attempt)
		}
	}
	if err := publishReview(dir, stage, target, r, results, failed); err != nil {
		return err
	}
	fmt.Println(id, old, "->", r.Status)
	return nil
}

// publishReview 先写好全部新文件，用硬链接保留旧文件，替换中途失败时回滚。
func publishReview(dir *os.Root, stage, target string, r schema.Result, results []schema.Result, failed []schema.Attempt) error {
	names := []string{target, "results.json", "failed.json"}
	for i, v := range []any{r, results, failed} {
		name := filepath.Base(names[i])
		if err := save(filepath.Join(dir.Name(), stage, name), v); err != nil {
			return err
		}
		if err := dir.Link(names[i], filepath.Join(stage, "old-"+name)); err != nil {
			return err
		}
	}
	original := filepath.Join(r.AttemptID, "result.original.json")
	if err := dir.Link(target, original); err != nil {
		return err
	}
	for i, path := range names {
		if err := dir.Rename(filepath.Join(stage, filepath.Base(path)), path); err != nil {
			var rollback error
			for _, prev := range names[:i] {
				rollback = errors.Join(rollback, dir.Rename(filepath.Join(stage, "old-"+filepath.Base(prev)), prev))
			}
			if rollback != nil {
				return errors.Join(err, rollback)
			}
			return errors.Join(err, dir.Remove(original))
		}
	}
	return nil
}
