package main

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func tree(t *testing.T, home string) map[string]string {
	t.Helper()
	m := map[string]string{}
	filepath.WalkDir(home, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || strings.HasSuffix(p, ".bak") {
			return nil
		}
		b, _ := os.ReadFile(p)
		rel, _ := filepath.Rel(home, p)
		m[filepath.ToSlash(rel)] = string(b)
		return nil
	})
	return m
}

func put(t *testing.T, home, rel, text string) {
	t.Helper()
	p := filepath.Join(home, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func runIn(t *testing.T, home string, undo, dry bool) string {
	t.Helper()
	var out bytes.Buffer
	o := setupOpts{home: home, from: "../claude", bin: "/opt/wg/work-graph", undo: undo, dryRun: dry, out: &out}
	if err := setup(o); err != nil {
		t.Fatalf("setup: %v\n%s", err, out.String())
	}
	return out.String()
}

func ours(t *testing.T, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "claude", filepath.FromSlash(rel)))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func gateHooks(t *testing.T, text string) []string {
	t.Helper()
	root, err := parseJSON([]byte(text))
	if err != nil {
		t.Fatalf("settings.json: %v", err)
	}
	var cmds []string
	for _, e := range root.get("hooks").get("PreToolUse").items {
		for _, h := range e.get("hooks").items {
			if c := h.get("command").str(); gateCommand.MatchString(c) {
				cmds = append(cmds, c)
			}
		}
	}
	return cmds
}

func TestSetupEmptyHome(t *testing.T) {
	home := t.TempDir()
	runIn(t, home, false, false)
	got := tree(t, home)
	md := got[".claude/CLAUDE.md"]
	if !strings.HasPrefix(md, rulesBegin+"\n"+rulesTitle) || !strings.HasSuffix(md, rulesEnd+"\n") {
		t.Fatalf("CLAUDE.md:\n%s", md)
	}
	if !strings.Contains(md, strings.TrimRight(ours(t, "plan-workflow.md"), "\n")) {
		t.Fatal("CLAUDE.md does not have the plan rules")
	}
	if c := gateHooks(t, got[".claude/settings.json"]); !reflect.DeepEqual(c, []string{"/opt/wg/work-graph gate"}) {
		t.Fatalf("gate hooks %v", c)
	}
	if got[".claude/commands/plan.md"] != ours(t, "commands/plan.md") {
		t.Fatal("plan.md is not our copy")
	}
	runIn(t, home, false, false)
	if again := tree(t, home); !reflect.DeepEqual(again, got) {
		t.Fatalf("second run changed files:\n%v\n%v", got, again)
	}
	runIn(t, home, true, false)
	if left := tree(t, home); len(left) != 0 {
		t.Fatalf("undo left files: %v", left)
	}
}

const ownSettings = `{
  "model": "opus",
  "hooks": {
    "PreToolUse": [
      { "matcher": "Bash", "hooks": [ { "type": "command", "command": "my-check" } ] }
    ],
    "Stop": [ { "hooks": [ { "type": "command", "command": "say done" } ] } ]
  },
  "permissions": { "allow": ["Bash(ls:*)", "Read(<docs>/**)"] },
  "env": { "A": "1" }
}
`

func ownHome(t *testing.T) string {
	home := t.TempDir()
	put(t, home, ".claude/CLAUDE.md", "# My rules\n\nUse tabs.\n")
	put(t, home, ".claude/settings.json", ownSettings)
	put(t, home, ".claude/commands/plan.md", "my own plan\n")
	put(t, home, ".claude/commands/other.md", "other\n")
	return home
}

func TestSetupKeepsOwnFiles(t *testing.T) {
	home := ownHome(t)
	before := tree(t, home)
	out := runIn(t, home, false, false)
	got := tree(t, home)
	md := got[".claude/CLAUDE.md"]
	if !strings.HasPrefix(md, "# My rules\n\nUse tabs.\n\n"+rulesBegin+"\n") {
		t.Fatalf("CLAUDE.md:\n%s", md)
	}
	s := got[".claude/settings.json"]
	order := []string{`"model": "opus"`, `"PreToolUse"`, `"my-check"`, `/opt/wg/work-graph gate`, `"Stop"`, `"say done"`, `"permissions"`, `"Read(<docs>/**)"`, `"env"`}
	at := -1
	for _, k := range order {
		i := strings.Index(s, k)
		if i <= at {
			t.Fatalf("%s is missing or out of order:\n%s", k, s)
		}
		at = i
	}
	if b, _ := os.ReadFile(filepath.Join(home, ".claude", "settings.json.bak")); string(b) != ownSettings {
		t.Fatal("settings.json.bak is not the old file")
	}
	if got[".claude/commands/plan.md"] != "my own plan\n" || !strings.Contains(out, "is yours") {
		t.Fatalf("own /plan was changed or not reported:\n%s", out)
	}
	runIn(t, home, false, false)
	if again := tree(t, home); !reflect.DeepEqual(again, got) {
		t.Fatal("second run changed files")
	}
	runIn(t, home, true, false)
	if after := tree(t, home); !reflect.DeepEqual(after, before) {
		t.Fatalf("undo did not give back the old files:\n%v\n%v", before, after)
	}
	if _, err := os.Stat(filepath.Join(home, ".claude", "settings.json.bak")); !os.IsNotExist(err) {
		t.Fatal("undo left settings.json.bak")
	}
}

func TestUndoAfterEdit(t *testing.T) {
	home := ownHome(t)
	runIn(t, home, false, false)
	p := filepath.Join(home, ".claude", "settings.json")
	b, _ := os.ReadFile(p)
	os.WriteFile(p, bytes.Replace(b, []byte(`"opus"`), []byte(`"sonnet"`), 1), 0o644)
	runIn(t, home, true, false)
	s := tree(t, home)[".claude/settings.json"]
	if len(gateHooks(t, s)) != 0 || !strings.Contains(s, `"sonnet"`) || !strings.Contains(s, "my-check") || !strings.Contains(s, "say done") {
		t.Fatalf("settings.json after undo:\n%s", s)
	}
}

func TestDryRun(t *testing.T) {
	home := ownHome(t)
	before := tree(t, home)
	out := runIn(t, home, false, true)
	if !strings.Contains(out, "added the gate hook") || !strings.Contains(out, "added the Work Graph rules") {
		t.Fatalf("dry run output:\n%s", out)
	}
	if after := tree(t, home); !reflect.DeepEqual(after, before) {
		t.Fatal("dry run wrote files")
	}
	if _, err := os.Stat(filepath.Join(home, ".claude", "settings.json.bak")); !os.IsNotExist(err) {
		t.Fatal("dry run wrote settings.json.bak")
	}
}

func TestHandWrittenRules(t *testing.T) {
	home := t.TempDir()
	text := "# Mine\n\n" + rulesTitle + "\n\n- my copy\n"
	put(t, home, ".claude/CLAUDE.md", text)
	out := runIn(t, home, false, false)
	if tree(t, home)[".claude/CLAUDE.md"] != text || !strings.Contains(out, "already has plan rules, skipped") {
		t.Fatalf("hand-written rules were changed or not reported:\n%s", out)
	}
}

func TestUpdatesBlockInPlace(t *testing.T) {
	home := t.TempDir()
	put(t, home, ".claude/CLAUDE.md", "top\n\n"+rulesBegin+"\nold rules\n"+rulesEnd+"\n\nbottom\n")
	runIn(t, home, false, false)
	md := tree(t, home)[".claude/CLAUDE.md"]
	if strings.Contains(md, "old rules") || !strings.HasPrefix(md, "top\n\n"+rulesBegin+"\n"+rulesTitle) || !strings.HasSuffix(md, rulesEnd+"\n\nbottom\n") {
		t.Fatalf("CLAUDE.md:\n%s", md)
	}
	runIn(t, home, true, false)
	if md := tree(t, home)[".claude/CLAUDE.md"]; md != "top\n\nbottom\n" {
		t.Fatalf("CLAUDE.md after undo:\n%q", md)
	}
}

func TestFindsQuotedGate(t *testing.T) {
	for _, c := range []string{`"C:\Program Files\work-graph\work-graph.exe" gate`, `work-graph gate`, `/x/work-graph gate --quiet`} {
		if !gateCommand.MatchString(c) {
			t.Errorf("not found: %s", c)
		}
	}
	for _, c := range []string{`work-graph graph`, `my-gate`} {
		if gateCommand.MatchString(c) {
			t.Errorf("found by mistake: %s", c)
		}
	}
}
