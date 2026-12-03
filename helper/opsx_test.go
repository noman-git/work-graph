package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestTaskMarkers(t *testing.T) {
	steps := []planStep{{ID: "1.1", Title: "Bucket package, with tests"}, {ID: "1.2", Title: "Refill timer"}, {ID: "2.1", Title: "Return 429"}}
	cases := map[string]string{
		"Working on task 3/3: 1.2 Refill timer":     "1.2",
		"**Working on task 2/3:** Refill timer":     "1.2",
		"Working on task 3/3: Return 429 from api":  "2.1",
		"Working on task 3/3: something else":       "2.1",
		"Working on task 1/3: 1.1. Bucket package":  "1.1",
		"Working on task 9/9: nothing like a title": "",
	}
	for in, want := range cases {
		ms := markers(in, steps)
		got := ""
		if len(ms) == 1 && ms[0].kind == "step" {
			got = ms[0].step
		}
		if got != want {
			t.Errorf("%q: got %q want %q (%+v)", in, got, want, ms)
		}
	}
	if ms := markers("Working on task 2/7: 1.4 Docs", nil); len(ms) != 1 || ms[0].step != "1.4" {
		t.Errorf("no steps: %+v", ms)
	}
	if ms := markers("Step 2.1: Return 429", steps); len(ms) != 1 || ms[0].step != "2.1" {
		t.Errorf("step line: %+v", ms)
	}
}

func TestArchivedPlan(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "openspec", "changes", "archive", "2026-12-03-rate-limit")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "tasks.md"), []byte("# Tasks\n\n## 1. Bucket\n- [x] 1.1 Bucket package\n- [x] 1.2 Refill timer\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	pf, ok := readPlan(filepath.Join(root, "openspec", "changes", "rate-limit", "tasks.md"))
	if !ok || pf.Name != "rate-limit" || pf.Kind != "openspec" || len(pf.Steps) != 2 || pf.Path != filepath.Join(dir, "tasks.md") {
		t.Fatalf("got %+v %v", pf, ok)
	}
	if _, ok := readPlan(filepath.Join(root, "openspec", "changes", "other", "tasks.md")); ok {
		t.Fatal("other change found")
	}
	line := []byte(`{"type":"assistant","message":{"content":[{"type":"tool_use","name":"Read","input":{"file_path":"` + filepath.Join(dir, "tasks.md") + `"}}]}}`)
	if got := lastPlanIn(line); got != filepath.Join(dir, "tasks.md") {
		t.Fatalf("lastPlanIn %q", got)
	}
}

func TestGateTaskLine(t *testing.T) {
	for _, line := range []string{"Working on task 2/2: Refill timer", ""} {
		dir := t.TempDir()
		plan := filepath.Join(dir, "openspec", "changes", "rl", "tasks.md")
		os.MkdirAll(filepath.Dir(plan), 0o755)
		os.WriteFile(plan, []byte("# Tasks\n\n## 1. Bucket\n- [x] 1.1 Bucket package\n- [ ] 1.2 Refill timer\n"), 0o644)
		var lines []byte
		add := func(blocks ...map[string]any) {
			raw, _ := json.Marshal(map[string]any{"type": "assistant", "timestamp": "2026-12-03T08:00:00Z", "message": map[string]any{"content": blocks}})
			lines = append(append(lines, raw...), '\n')
		}
		add(map[string]any{"type": "tool_use", "id": "T1", "name": "Edit", "input": map[string]any{"file_path": plan, "old_string": "- [ ] 1.1 Bucket package", "new_string": "- [x] 1.1 Bucket package"}})
		if line != "" {
			add(map[string]any{"type": "text", "text": line})
		}
		add(map[string]any{"type": "tool_use", "id": "T2", "name": "Bash", "input": map[string]any{"command": "touch y"}})
		tr := filepath.Join(dir, "t.jsonl")
		os.WriteFile(tr, lines, 0o644)
		ok, msg := gateVerdict(hookInput{TranscriptPath: tr, Cwd: dir, ToolName: "Bash", ToolInput: map[string]any{"command": "touch y"}, ToolUseID: "T2"})
		if ok != (line != "") {
			t.Fatalf("line %q: got %v %q", line, ok, msg)
		}
	}
}
