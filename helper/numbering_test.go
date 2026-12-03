package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func planEdit(t *testing.T, rel, disk string, input map[string]any, tool string) (bool, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), rel)
	os.MkdirAll(filepath.Dir(path), 0o755)
	if disk != "" {
		os.WriteFile(path, []byte(disk), 0o644)
	}
	input["file_path"] = path
	return numberingVerdict(hookInput{ToolName: tool, ToolInput: input})
}

func TestNumberingPlans(t *testing.T) {
	old := "# X\n\n- [x] 1 A\n- [x] 2 B\n- [ ] 3 C\n- [ ] 3.1 D\n- [ ] 4 E\n"
	if ok, msg := planEdit(t, ".plans/x.md", old, map[string]any{"old_string": "- [ ] 3 C", "new_string": "- [x] 3 C"}, "Edit"); !ok {
		t.Errorf("tick on an older plan stopped: %s", msg)
	}
	good := "# X\n\n- [x] 1 A\n- [ ] 2 B\n- [ ] 3 C\n"
	ok, msg := planEdit(t, ".plans/x.md", good, map[string]any{"old_string": "- [ ] 3 C", "new_string": "- [ ] 2.1 New\n- [ ] 3 C"}, "Edit")
	if ok || !strings.Contains(msg, "Found 1, 2, 2.1, 3; renumber them as 1, 2, 3, 4") {
		t.Errorf("sub-step: %v %q", ok, msg)
	}
	if ok, msg := planEdit(t, ".plans/x.md", good, map[string]any{"old_string": "- [ ] 3 C", "new_string": "- [ ] 3 New\n- [ ] 4 C"}, "Edit"); !ok {
		t.Errorf("renumbered insert stopped: %s", msg)
	}
	if ok, _ := planEdit(t, ".plans/y.md", "", map[string]any{"content": "# Y\n\n- [ ] 1 A\n- [ ] 2 B\n- [ ] 4 C\n"}, "Write"); ok {
		t.Error("new plan with a gap passed")
	}
	if ok, _ := planEdit(t, "src/x.md", "", map[string]any{"content": "- [ ] 1 A\n- [ ] 3 B\n"}, "Write"); !ok {
		t.Error("non-plan file stopped")
	}
}

func TestNumberingOpenspec(t *testing.T) {
	rel := "openspec/changes/rl/tasks.md"
	good := "# Tasks\n\n## 1. Bucket\n- [ ] 1.1 A\n- [ ] 1.2 B\n\n## 2. Middleware\n- [ ] 2.1 C\n"
	if ok, msg := planEdit(t, rel, "", map[string]any{"content": good}, "Write"); !ok {
		t.Errorf("good tasks stopped: %s", msg)
	}
	ok, msg := planEdit(t, rel, good, map[string]any{"old_string": "- [ ] 1.2 B", "new_string": "- [ ] 1.2 B\n- [ ] 1.4 New"}, "Edit")
	if ok || !strings.Contains(msg, "Found ## 1, 1.1, 1.2, 1.4, ## 2, 2.1; renumber them as ## 1, 1.1, 1.2, 1.3, ## 2, 2.1") {
		t.Errorf("gap: %v %q", ok, msg)
	}
	if ok, _ := planEdit(t, rel, good, map[string]any{"old_string": "## 2. Middleware\n- [ ] 2.1 C", "new_string": "## 3. Middleware\n- [ ] 3.1 C"}, "Edit"); ok {
		t.Error("group 3 after group 1 passed")
	}
	if ok, msg := planEdit(t, rel, good, map[string]any{"old_string": "## 2. Middleware\n- [ ] 2.1 C", "new_string": "## 2. Limits\n- [ ] 2.1 New\n\n## 3. Middleware\n- [ ] 3.1 C"}, "Edit"); !ok {
		t.Errorf("new group stopped: %s", msg)
	}
}
