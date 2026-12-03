package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"
)

func gitFixture(t *testing.T) string {
	dir := t.TempDir()
	run := func(args ...string) {
		cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false"}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	write := func(name, body string) {
		os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o755)
		os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644)
	}
	run("init", "-q", "-b", "main")
	write("a.go", "package a\n")
	write("b.go", "package b\n")
	write(".gitignore", ".plans/\n")
	run("add", ".")
	run("commit", "-q", "-m", "one")
	run("branch", "develop")
	write("b.go", "package b\n\nvar X = 1\n")
	run("commit", "-q", "-am", "two")
	run("checkout", "-q", "-b", "feature/x")
	write("a.go", "package a\n\nvar Y = 2\n")
	write("new.go", "package n\n")
	write(".plans/p.md", "# P\n")
	return dir
}

func TestFileDiffStates(t *testing.T) {
	dir := gitFixture(t)
	cases := []struct {
		file, base, git string
		add             int
	}{
		{"a.go", "", "changed", 2},
		{"b.go", "", "same", 0},
		{"b.go", "develop", "changed", 2},
		{"new.go", "", "untracked", 1},
		{".plans/p.md", "", "ignored", 0},
	}
	for _, c := range cases {
		d := runFileDiff(dir, filepath.Join(dir, c.file), c.base)
		if d.State != "ok" || d.Git != c.git || d.Add != c.add {
			t.Errorf("%s base %q: state %s git %s add %d, want git %s add %d", c.file, c.base, d.State, d.Git, d.Add, c.git, c.add)
		}
	}
	if d := runFileDiff(dir, filepath.Join(dir, "b.go"), "develop"); d.BaseRef != "develop" {
		t.Errorf("base ref %q, want develop", d.BaseRef)
	}
	if d := runFileDiff(dir, filepath.Join(dir, "b.go"), "nope"); d.BaseRef != "feature/x" {
		t.Errorf("unknown base falls back to %q, want the current branch feature/x", d.BaseRef)
	}
}

func TestGitRepoBase(t *testing.T) {
	dir := gitFixture(t)
	names := func(g *gitRepo) []string {
		var out []string
		for _, f := range g.Files {
			out = append(out, filepath.Base(f.Path))
		}
		return out
	}
	g := gitRepoOf(dir, "")
	if g.BaseRef != "feature/x" || g.Default != "feature/x" || !reflect.DeepEqual(names(g), []string{"a.go", "new.go"}) {
		t.Errorf("default: ref %s default %s files %v", g.BaseRef, g.Default, names(g))
	}
	g = gitRepoOf(dir, "develop")
	if g.BaseRef != "develop" || g.Default != "feature/x" || !reflect.DeepEqual(names(g), []string{"a.go", "b.go", "new.go"}) {
		t.Errorf("develop: ref %s default %s files %v", g.BaseRef, g.Default, names(g))
	}
}

func TestBranches(t *testing.T) {
	dir := gitFixture(t)
	b := runBranches(dir)
	if b.State != "ok" || b.Current != "feature/x" || b.Default != "feature/x" || !reflect.DeepEqual(b.Local, []string{"feature/x", "develop", "main"}) || len(b.Origin) != 0 {
		t.Errorf("branches: %+v", b)
	}
}

func TestBaseFlags(t *testing.T) {
	got := baseFlags([]string{"--base", "/r/a=develop", "x", "--base", "origin/main"})
	want := map[string]string{"/r/a": "develop", "": "origin/main"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("baseFlags: %v", got)
	}
}

func TestCurrentBranchBase(t *testing.T) {
	up := t.TempDir()
	git := func(dir string, args ...string) {
		cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false"}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	commit := func(dir, name string) {
		os.WriteFile(filepath.Join(dir, name), []byte(name+"\n"), 0o644)
		git(dir, "add", ".")
		git(dir, "commit", "-q", "-m", name)
	}
	git(up, "init", "-q", "-b", "main")
	commit(up, "one")
	git(up, "checkout", "-q", "-b", "develop")
	commit(up, "two")
	git(up, "checkout", "-q", "main")
	clone := filepath.Join(t.TempDir(), "clone")
	if out, err := exec.Command("git", "clone", "-q", up, clone).CombinedOutput(); err != nil {
		t.Fatalf("clone: %v %s", err, out)
	}
	cases := []struct{ checkout, want string }{
		{"main", "origin/main"},
		{"develop", "origin/develop"},
	}
	for _, c := range cases {
		git(clone, "checkout", "-q", c.checkout)
		if got, _ := gitBase(clone); got != c.want {
			t.Errorf("on %s: base %q, want %q", c.checkout, got, c.want)
		}
	}
	commit(clone, "three")
	if g := gitRepoOf(clone, ""); g == nil || g.BaseRef != "origin/develop" || len(g.Files) != 1 {
		t.Errorf("an unpushed commit on develop: want origin/develop and 1 file, got %+v", g)
	}
	git(clone, "checkout", "-q", "-b", "feature/y")
	if got, base := gitBase(clone); got != "feature/y" || base == "" {
		t.Errorf("new branch with no upstream: base %q, want feature/y", got)
	}
	if g := gitRepoOf(clone, ""); g == nil || !g.Auto {
		t.Errorf("no saved base: want baseAuto")
	}
	if g := gitRepoOf(clone, "origin/main"); g == nil || g.Auto || g.BaseRef != "origin/main" {
		t.Errorf("saved base origin/main: got %+v", g)
	}
}
