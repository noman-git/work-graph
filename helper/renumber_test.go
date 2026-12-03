package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type tfix struct {
	t     *testing.T
	dir   string
	plan  string
	lines []byte
}

func newFix(t *testing.T) *tfix {
	dir := t.TempDir()
	plan := filepath.Join(dir, ".plans", "x.md")
	os.MkdirAll(filepath.Dir(plan), 0o755)
	return &tfix{t: t, dir: dir, plan: plan}
}

func (f *tfix) add(rec map[string]any) {
	rec["timestamp"] = "2026-12-03T08:00:00Z"
	raw, _ := json.Marshal(rec)
	f.lines = append(append(f.lines, raw...), '\n')
}

func (f *tfix) say(text string) {
	f.add(map[string]any{"type": "assistant", "message": map[string]any{"content": []any{map[string]any{"type": "text", "text": text}}}})
}

func (f *tfix) call(id, name string, input map[string]any, result any) {
	f.add(map[string]any{"type": "assistant", "message": map[string]any{"content": []any{map[string]any{"type": "tool_use", "id": id, "name": name, "input": input}}}})
	rec := map[string]any{"type": "user", "message": map[string]any{"content": []any{map[string]any{"type": "tool_result", "tool_use_id": id, "content": "ok"}}}}
	if result != nil {
		rec["toolUseResult"] = result
	}
	f.add(rec)
}

func (f *tfix) bash(id string) {
	f.call(id, "Bash", map[string]any{"command": "touch " + id}, nil)
}

func (f *tfix) edit(id, before, old, new string) {
	f.call(id, "Edit", map[string]any{"file_path": f.plan, "old_string": old, "new_string": new}, map[string]any{"filePath": f.plan, "oldString": old, "newString": new, "originalFile": before, "replaceAll": false})
}

func (f *tfix) graph(disk string) graphOut {
	os.WriteFile(f.plan, []byte(disk), 0o644)
	tr := filepath.Join(f.dir, "t.jsonl")
	os.WriteFile(tr, f.lines, 0o644)
	return buildGraph(tr, "t", f.dir, nil)
}

func stepOfTid(g graphOut, tid string) string {
	for _, a := range g.Actions {
		if a.Tid == tid {
			return a.Step
		}
	}
	return "?"
}

const v1 = "# X\n\n- [ ] 1 Alpha one\n- [ ] 2 Bravo two\n- [ ] 3 Charlie three\n- [ ] 4 Delta four\n- [ ] 5 Echo five\n"

func (f *tfix) start() {
	f.call("T0", "Write", map[string]any{"file_path": f.plan, "content": v1}, map[string]any{"type": "create", "filePath": f.plan, "content": v1, "originalFile": nil})
	f.say("Step 1: Alpha one")
	f.bash("T1")
	f.say("Step 5: Echo five")
	f.bash("T2")
	f.say("Back to step 4: redo delta")
	f.bash("T3")
}

func checkRenumber(t *testing.T, g graphOut, after string) {
	t.Helper()
	want := map[string]string{"T1": "1", "T2": "6", "T3": "5", "T5": after}
	for tid, s := range want {
		if got := stepOfTid(g, tid); got != s {
			t.Errorf("%s: step %q, want %q", tid, got, s)
		}
	}
	if len(g.Backs) != 1 || g.Backs[0].From != "6" || g.Backs[0].To != "5" {
		t.Errorf("backs %+v", g.Backs)
	}
	if m := g.Agents["M"].Step; m != after {
		t.Errorf("M step %q, want %q", m, after)
	}
}

func TestRenumberInsert(t *testing.T) {
	f := newFix(t)
	f.start()
	old := "- [ ] 4 Delta four\n- [ ] 5 Echo five"
	new := "- [ ] 4 New step\n- [ ] 5 Delta four\n- [ ] 6 Echo five"
	f.edit("T4", v1, old, new)
	f.say("Step 4: New step")
	f.bash("T5")
	checkRenumber(t, f.graph(strings.Replace(v1, old, new, 1)), "4")
}

func TestRenumberInsertAndRename(t *testing.T) {
	f := newFix(t)
	f.start()
	old := "- [ ] 4 Delta four\n- [ ] 5 Echo five"
	new := "- [ ] 4 New step\n- [ ] 5 Delta four now\n- [ ] 6 Echo five final"
	f.edit("T4", v1, old, new)
	f.say("Step 4: New step")
	f.bash("T5")
	checkRenumber(t, f.graph(strings.Replace(v1, old, new, 1)), "4")
}

func TestRenumberBySed(t *testing.T) {
	f := newFix(t)
	f.start()
	f.call("T4", "Bash", map[string]any{"command": "sed -i '' 's/a/b/' " + f.plan}, nil)
	f.say("Step 5: Delta four")
	f.bash("T5")
	checkRenumber(t, f.graph(strings.Replace(v1, "- [ ] 4 Delta four\n- [ ] 5 Echo five", "- [ ] 4 New step\n- [ ] 5 Delta four\n- [ ] 6 Echo five", 1)), "5")
}

func TestRenumberByOtherSession(t *testing.T) {
	f := newFix(t)
	f.start()
	disk := strings.Replace(v1, "- [ ] 4 Delta four\n- [ ] 5 Echo five", "- [ ] 4 New step\n- [ ] 5 Delta four\n- [ ] 6 Echo five", 1)
	f.edit("T4", disk, "- [ ] 1 Alpha one", "- [x] 1 Alpha one")
	f.say("Step 4: New step")
	f.bash("T5")
	g := f.graph(strings.Replace(disk, "- [ ] 1 Alpha one", "- [x] 1 Alpha one", 1))
	checkRenumber(t, g, "4")
	if len(g.Checks) != 1 || g.Checks[0].Step != "1" || !g.Checks[0].On {
		t.Errorf("checks %+v", g.Checks)
	}
}

func TestTickWithRenumber(t *testing.T) {
	on, off := checkChanges("- [x] 4 Delta four\n- [ ] 5 Echo five", "- [ ] 4 New step\n- [x] 5 Delta four\n- [x] 6 Echo five")
	if len(off) != 0 || len(on) != 1 || on[0] != "6" {
		t.Fatalf("on %v off %v", on, off)
	}
}

func TestAlignSteps(t *testing.T) {
	old := stepsOf(v1)
	cur := stepsOf("- [ ] 1 Alpha one\n- [ ] 2 Totally different words here\n- [ ] 3 Charlie three\n- [ ] 4 Delta four\n")
	m := alignSteps(old, cur)
	if m["1"] != "1" || m["2"] != "2" || m["3"] != "3" || m["4"] != "4" || m["5"] != "0" {
		t.Fatalf("%v", m)
	}
}
