package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestCmdPlans(t *testing.T) {
	h := home()
	cases := []struct {
		cmd, cwd, want string
	}{
		{`sed -i '' 's/^- \[ \] 2 B/- [x] 2 B/' ~/code/r/.plans/x.md`, "", filepath.Join(h, "code/r/.plans/x.md")},
		{`sed -i '' 's/a/b/' .plans/x.md`, "/repo", "/repo/.plans/x.md"},
		{`grep -c x "$HOME/r/openspec/changes/add-y/tasks.md"`, "", filepath.Join(h, "r/openspec/changes/add-y/tasks.md")},
		{`sed -i '' 's/a/b/' .plans/x.md`, "", ""},
	}
	for _, c := range cases {
		got := cmdPlans(c.cmd, c.cwd)
		if c.want == "" {
			if len(got) != 0 {
				t.Errorf("%q: got %v, want none", c.cmd, got)
			}
			continue
		}
		if len(got) != 1 || got[0] != c.want {
			t.Errorf("%q: got %v, want %s", c.cmd, got, c.want)
		}
	}
}

func TestTickSource(t *testing.T) {
	cmds := []planCmd{
		{tid: "A", text: `sed -i '' 's/^- \[ \] 1 A/- [x] 1 A/' .plans/x.md`},
		{tid: "B", text: `sed -i '' 's/^- \[x\] 1 A/- [ ] 1 A/' .plans/x.md`},
		{tid: "C", text: `grep -c x .plans/x.md`},
		{tid: "D", text: `sed -i '' 's/^- \[ \] 7.1 Z/- [x] 7.1 Z/' .plans/x.md`},
	}
	cases := []struct {
		step string
		on   bool
		want string
	}{
		{"1", true, "A"},
		{"1", false, "B"},
		{"7.1", true, "D"},
		{"7", true, "D"},
		{"3", true, "D"},
	}
	for _, c := range cases {
		got := tickSource(cmds, c.step, c.on)
		if got == nil || got.tid != c.want {
			t.Errorf("step %s on=%v: got %v, want %s", c.step, c.on, got, c.want)
		}
	}
}

func bashFixture(t *testing.T, stepLine bool) (string, hookInput) {
	dir := t.TempDir()
	plan := filepath.Join(dir, ".plans", "x.md")
	os.MkdirAll(filepath.Dir(plan), 0o755)
	os.WriteFile(plan, []byte("# X\n\n- [x] 1 A\n- [ ] 2 B\n"), 0o644)
	other := filepath.Join(dir, ".plans", "old.md")
	os.WriteFile(other, []byte("# Old\n\n- [ ] 1 Q\n"), 0o644)
	var lines []byte
	add := func(blocks ...map[string]any) {
		raw, _ := json.Marshal(map[string]any{"type": "assistant", "cwd": dir, "timestamp": "2026-12-02T08:00:00Z", "message": map[string]any{"content": blocks}})
		lines = append(append(lines, raw...), '\n')
	}
	add(map[string]any{"type": "tool_use", "id": "T0", "name": "Read", "input": map[string]any{"file_path": other}})
	add(map[string]any{"type": "text", "text": "Step 1: A"})
	add(map[string]any{"type": "tool_use", "id": "T1", "name": "Bash", "input": map[string]any{"command": `sed -i '' 's/^- \[ \] 1 A/- [x] 1 A/' .plans/x.md`}})
	if stepLine {
		add(map[string]any{"type": "text", "text": "Step 2: B"})
	}
	add(map[string]any{"type": "tool_use", "id": "T3", "name": "Bash", "input": map[string]any{"command": "cat > x_test.go <<'EOF'\nplan := \".plans/missing.md\"\nEOF"}})
	add(map[string]any{"type": "tool_use", "id": "T2", "name": "Bash", "input": map[string]any{"command": "touch y"}})
	tr := filepath.Join(dir, "t.jsonl")
	os.WriteFile(tr, lines, 0o644)
	return plan, hookInput{TranscriptPath: tr, Cwd: dir, ToolName: "Bash", ToolInput: map[string]any{"command": "touch y"}, ToolUseID: "T2"}
}

func TestBashTicks(t *testing.T) {
	plan, in := bashFixture(t, false)
	if got := latestPlan(in.TranscriptPath); got != plan {
		t.Fatalf("latest plan %q, want %q", got, plan)
	}
	g := buildGraph(in.TranscriptPath, "", in.Cwd, nil)
	if g.State != "ok" || len(g.Checks) != 1 || g.Checks[0].Step != "1" || !g.Checks[0].On || g.Checks[0].At != 2 {
		raw, _ := json.Marshal(g.Checks)
		t.Fatalf("graph checks %s (state %s)", raw, g.State)
	}
	if ok, _ := gateVerdict(in); ok {
		t.Fatal("gate let a call through after a Bash tick with no step line")
	}
	_, in = bashFixture(t, true)
	if ok, msg := gateVerdict(in); !ok {
		t.Fatalf("gate stopped a call after a step line: %s", msg)
	}
}
