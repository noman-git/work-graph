package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "work-graph-walk")
	if err != nil {
		panic(err)
	}
	walkRoot = dir
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

func freshCache(t *testing.T) {
	t.Helper()
	old := walkRoot
	walkRoot = t.TempDir()
	t.Cleanup(func() { walkRoot = old })
}

func plain(t *testing.T, g graphOut) string {
	t.Helper()
	g.Now = 0
	for _, a := range g.Agents {
		a.Live = false
	}
	raw, err := json.Marshal(g)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func (f *tfix) write(disk string, lines []byte) string {
	os.WriteFile(f.plan, []byte(disk), 0o644)
	tr := filepath.Join(f.dir, "t.jsonl")
	os.WriteFile(tr, lines, 0o644)
	return tr
}

func fullRead(t *testing.T, f *tfix, disk string, lines []byte) string {
	t.Helper()
	old := walkRoot
	walkRoot = t.TempDir()
	defer func() { walkRoot = old }()
	return plain(t, buildGraph(f.write(disk, lines), "t", f.dir, nil))
}

func cachedOffsets(t *testing.T) []int64 {
	t.Helper()
	files, _ := filepath.Glob(filepath.Join(walkRoot, "*.json"))
	var out []int64
	for _, p := range files {
		if strings.HasPrefix(filepath.Base(p), "start-") {
			continue
		}
		raw, _ := os.ReadFile(p)
		var st walkState
		json.Unmarshal(raw, &st)
		out = append(out, st.Offset)
	}
	return out
}

func TestCachedWalkMatchesFullRead(t *testing.T) {
	freshCache(t)
	f := newFix(t)
	f.start()
	first := len(f.lines)
	buildGraph(f.write(v1, f.lines), "t", f.dir, nil)
	if got := cachedOffsets(t); len(got) != 1 || got[0] != int64(first) {
		t.Fatalf("cache offsets %v, want [%d]", got, first)
	}
	old := "- [ ] 1 Alpha one"
	f.edit("T4", v1, old, "- [x] 1 Alpha one")
	f.say("Step 2: Bravo two")
	f.call("T5", "Agent", map[string]any{"description": "Check bravo", "subagent_type": "Explore"}, nil)
	f.bash("T6")
	disk := strings.Replace(v1, old, "- [x] 1 Alpha one", 1)
	got := plain(t, buildGraph(f.write(disk, f.lines), "t", f.dir, nil))
	if want := fullRead(t, f, disk, f.lines); got != want {
		t.Errorf("cached read differs from a full read:\n got %s\nwant %s", got, want)
	}
	if got := cachedOffsets(t); len(got) != 1 || got[0] != int64(len(f.lines)) {
		t.Errorf("cache offsets %v, want [%d]", got, len(f.lines))
	}
}

func TestCachedWalkWaitsForAWholeLine(t *testing.T) {
	freshCache(t)
	f := newFix(t)
	f.start()
	f.bash("T4")
	cut := len(f.lines) - 20
	buildGraph(f.write(v1, f.lines[:cut]), "t", f.dir, nil)
	got := plain(t, buildGraph(f.write(v1, f.lines), "t", f.dir, nil))
	if want := fullRead(t, f, v1, f.lines); got != want {
		t.Errorf("read after a half line differs from a full read:\n got %s\nwant %s", got, want)
	}
}

func TestCacheNotUsedForChangedFileOrPlan(t *testing.T) {
	freshCache(t)
	f := newFix(t)
	f.start()
	f.bash("T4")
	buildGraph(f.write(v1, f.lines), "t", f.dir, nil)

	other := newFix(t)
	other.dir, other.plan = f.dir, f.plan
	other.start()
	other.bash("T9")
	if len(other.lines) != len(f.lines) {
		t.Fatalf("fixture lengths %d and %d", len(other.lines), len(f.lines))
	}
	got := plain(t, buildGraph(f.write(v1, other.lines), "t", f.dir, nil))
	if want := fullRead(t, other, v1, other.lines); got != want {
		t.Errorf("same length, other content: got %s\nwant %s", got, want)
	}

	short := other.lines[:bytes.LastIndexByte(other.lines[:len(other.lines)-1], '\n')+1]
	got = plain(t, buildGraph(f.write(v1, short), "t", f.dir, nil))
	if want := fullRead(t, other, v1, short); got != want {
		t.Errorf("shorter file: got %s\nwant %s", got, want)
	}

	renamed := strings.Replace(v1, "Bravo two", "Bravo renamed", 1)
	got = plain(t, buildGraph(f.write(renamed, other.lines), "t", f.dir, nil))
	if want := fullRead(t, other, renamed, other.lines); got != want {
		t.Errorf("renamed step: got %s\nwant %s", got, want)
	}
}

func oldPlanStart(raw []byte, plan string) int64 {
	i := bytes.Index(raw, []byte(`"file_path":"`+plan+`"`))
	if i < 0 {
		return 0
	}
	return int64(bytes.LastIndexByte(raw[:i], '\n') + 1)
}

func TestPlanStartInParts(t *testing.T) {
	freshCache(t)
	dir := t.TempDir()
	tr := filepath.Join(dir, "t.jsonl")
	plan := "/x/.plans/p.md"
	needle := `"file_path":"` + plan + `"`
	long := strings.Repeat("a", (1<<20)-7)
	var b strings.Builder
	b.WriteString(`{"n":1}` + "\n")
	b.WriteString(`{"pad":"` + long + `"}` + "\n")
	os.WriteFile(tr, []byte(b.String()), 0o644)
	if got := planStart(tr, plan); got != 0 {
		t.Fatalf("no plan yet: %d", got)
	}
	b.WriteString(`{"pad":"` + long + `",` + needle + "}\n")
	b.WriteString(`{"n":2,` + needle + "}\n")
	raw := []byte(b.String())
	os.WriteFile(tr, raw, 0o644)
	want := oldPlanStart(raw, plan)
	if got := planStart(tr, plan); got != want || want == 0 {
		t.Errorf("planStart %d, want %d", got, want)
	}
	if got := planStart(tr, plan); got != want {
		t.Errorf("planStart from cache %d, want %d", got, want)
	}
	for _, at := range []int{1 << 19, (1 << 20) - 3, (1 << 20) + 5} {
		freshCache(t)
		line := `{"pad":"` + strings.Repeat("b", at) + `",` + needle + `,"t":"` + strings.Repeat("c", 1<<20) + "\"}\n"
		raw := []byte(`{"n":1}` + "\n" + line)
		os.WriteFile(tr, raw, 0o644)
		if got, want := planStart(tr, plan), oldPlanStart(raw, plan); got != want {
			t.Errorf("needle at %d: planStart %d, want %d", at, got, want)
		}
	}
}
