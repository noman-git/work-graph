package main

import (
	"slices"
	"testing"
)

func TestParsePlanText(t *testing.T) {
	title, steps := parsePlanText("# Rate limit\n\nGoal.\n\n- [x] 1 Add limiter\n- [ ] 2. Wire it\n- [ ] **3** Tests\n- [ ] 2.1 Extra\n- [ ] note without number\n")
	if title != "Rate limit" {
		t.Fatalf("title %q", title)
	}
	var ids []string
	for _, s := range steps {
		ids = append(ids, s.ID)
	}
	if !slices.Equal(ids, []string{"1", "2", "3", "2.1"}) || !steps[0].Checked || steps[1].Checked || steps[2].Title != "Tests" {
		t.Fatalf("steps %+v", steps)
	}
}

func TestOpenspecTasks(t *testing.T) {
	_, steps := parsePlanText("## 1. Setup\n\n- [x] 1.1 Create table\n- [ ] 1.2 Add index\n\n## 2. API\n\n- [ ] 2.1 Endpoint\n")
	if len(steps) != 3 || steps[0].ID != "1.1" || steps[2].ID != "2.1" {
		t.Fatalf("steps %+v", steps)
	}
}

func TestCheckChangesShortEdit(t *testing.T) {
	on, off := checkChanges("- [ ] 1 ", "- [x] 1 ")
	if !slices.Equal(on, []string{"1"}) || len(off) != 0 {
		t.Fatalf("on %v off %v", on, off)
	}
	on, off = checkChanges("- [x] 4 Tests", "- [ ] 4 Tests")
	if len(on) != 0 || !slices.Equal(off, []string{"4"}) {
		t.Fatalf("on %v off %v", on, off)
	}
}

func TestMarkers(t *testing.T) {
	ms := markers("Step 3: Per-tenant limits\nsome text\n**Back to step 1:** key ignores route\nOff plan: check git ignore\nStep 4 of the plan is next", nil)
	if len(ms) != 3 || ms[0].kind != "step" || ms[0].step != "3" || ms[1].kind != "back" || ms[1].step != "1" || ms[2].kind != "off" {
		t.Fatalf("markers %+v", ms)
	}
}

func TestPickLetter(t *testing.T) {
	used := map[string]bool{"M": true, "W": true}
	if l := pickLetter("Write limiter tests", used); l != "L" {
		t.Fatalf("got %s", l)
	}
	if l := pickLetter("Write router test", used); l != "R" {
		t.Fatalf("got %s", l)
	}
	if l := pickLetter("Find Redis helpers", used); l != "H" {
		t.Fatalf("got %s", l)
	}
}

func TestParseHunks(t *testing.T) {
	out := "diff --git a/x b/x\nindex 1..2 100644\n--- a/x\n+++ b/x\n@@ -1,3 +1,4 @@ func x\n a\n-b\n+c\n+d\n e\n@@ -10 +11,0 @@\n-z\n\\ No newline at end of file\n"
	hs := parseHunks(out)
	if len(hs) != 2 || hs[0].OldStart != 1 || hs[0].NewLines != 4 || len(hs[0].Lines) != 5 || hs[1].OldLines != 1 || hs[1].NewLines != 0 || len(hs[1].Lines) != 2 {
		t.Fatalf("%+v", hs)
	}
}
