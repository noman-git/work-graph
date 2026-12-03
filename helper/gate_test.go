package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func gateFixture(t *testing.T, step bool, withCall bool) hookInput {
	dir := t.TempDir()
	plan := filepath.Join(dir, ".plans", "x.md")
	os.MkdirAll(filepath.Dir(plan), 0o755)
	os.WriteFile(plan, []byte("# X\n\n- [x] 1 A\n- [ ] 2 B\n"), 0o644)
	var lines []byte
	add := func(blocks ...map[string]any) {
		raw, _ := json.Marshal(map[string]any{"type": "assistant", "timestamp": "2026-12-02T08:00:00Z", "message": map[string]any{"content": blocks}})
		lines = append(append(lines, raw...), '\n')
	}
	add(map[string]any{"type": "tool_use", "id": "T1", "name": "Edit", "input": map[string]any{"file_path": plan, "old_string": "- [ ] 1 A", "new_string": "- [x] 1 A"}})
	if step {
		add(map[string]any{"type": "text", "text": "Step 2: B"})
	}
	if withCall {
		add(map[string]any{"type": "tool_use", "id": "T2", "name": "Bash", "input": map[string]any{"command": "touch y"}})
	}
	tr := filepath.Join(dir, "t.jsonl")
	os.WriteFile(tr, lines, 0o644)
	return hookInput{TranscriptPath: tr, Cwd: dir, ToolName: "Bash", ToolInput: map[string]any{"command": "touch y"}, ToolUseID: "T2"}
}

func TestGate(t *testing.T) {
	cases := []struct {
		step, call, want bool
	}{
		{false, true, false},
		{true, true, true},
		{false, false, true},
	}
	for _, c := range cases {
		ok, msg := gateVerdict(gateFixture(t, c.step, c.call))
		if ok != c.want {
			t.Fatalf("step=%v call=%v: got %v %q", c.step, c.call, ok, msg)
		}
	}
}
