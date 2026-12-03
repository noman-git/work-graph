package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

type gitFile struct {
	Path  string `json:"path"`
	St    string `json:"st"`
	Add   int    `json:"add"`
	Del   int    `json:"del"`
	Dirty bool   `json:"dirty,omitempty"`
}

type gitRepo struct {
	Root    string     `json:"root"`
	Branch  string     `json:"branch,omitempty"`
	BaseRef string     `json:"baseRef,omitempty"`
	Base    string     `json:"base,omitempty"`
	Default string     `json:"default,omitempty"`
	Agents  []string   `json:"agents"`
	Files   []*gitFile `json:"files"`
	More    int        `json:"more,omitempty"`
}

const maxGitFiles = 500

func gitRaw(dir string, args ...string) string {
	out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).Output()
	if err != nil {
		return ""
	}
	return string(out)
}

type gitBranches struct {
	State   string   `json:"state"`
	Root    string   `json:"root,omitempty"`
	Current string   `json:"current,omitempty"`
	Default string   `json:"default,omitempty"`
	Local   []string `json:"local"`
	Origin  []string `json:"origin"`
}

func gitOK(dir string, args ...string) bool {
	return exec.Command("git", append([]string{"-C", dir}, args...)...).Run() == nil
}

func gitBaseOf(dir, want string) (string, string) {
	if want != "" && gitOut(dir, "rev-parse", "--verify", "--quiet", want) != "" {
		if base := gitOut(dir, "merge-base", "HEAD", want); base != "" {
			return want, base
		}
	}
	return gitBase(dir)
}

func gitBase(dir string) (string, string) {
	var refs []string
	if r := gitOut(dir, "symbolic-ref", "--short", "refs/remotes/origin/HEAD"); r != "" {
		refs = append(refs, r)
	}
	for _, b := range []string{"main", "dev", "master"} {
		refs = append(refs, b, "origin/"+b)
	}
	for _, r := range refs {
		if gitOut(dir, "rev-parse", "--verify", "--quiet", r) == "" {
			continue
		}
		if base := gitOut(dir, "merge-base", "HEAD", r); base != "" {
			return r, base
		}
	}
	return "", gitOut(dir, "rev-parse", "--verify", "--quiet", "HEAD")
}

func gitRepoOf(dir, want string) *gitRepo {
	root := gitOut(dir, "rev-parse", "--show-toplevel")
	if root == "" {
		return nil
	}
	g := &gitRepo{Root: root, Branch: gitOut(root, "branch", "--show-current")}
	g.Default, _ = gitBase(root)
	g.BaseRef, g.Base = gitBaseOf(root, want)
	files := map[string]*gitFile{}
	get := func(rel string) *gitFile {
		p := filepath.Join(root, rel)
		f := files[p]
		if f == nil {
			f = &gitFile{Path: p}
			files[p] = f
		}
		return f
	}
	if g.Base != "" {
		for l := range strings.SplitSeq(gitOut(root, "diff", "--no-renames", "--name-status", g.Base), "\n") {
			if st, rel, ok := strings.Cut(l, "\t"); ok {
				get(rel).St = st[:1]
			}
		}
		for l := range strings.SplitSeq(gitOut(root, "diff", "--no-renames", "--numstat", g.Base), "\n") {
			parts := strings.SplitN(l, "\t", 3)
			if len(parts) == 3 {
				f := get(parts[2])
				f.Add, _ = strconv.Atoi(parts[0])
				f.Del, _ = strconv.Atoi(parts[1])
			}
		}
	}
	for l := range strings.SplitSeq(gitRaw(root, "status", "--porcelain", "-z", "--no-renames", "--untracked-files=all"), "\x00") {
		if len(l) < 4 {
			continue
		}
		rel := l[3:]
		f := get(rel)
		f.Dirty = true
		if l[:2] == "??" {
			f.St = "?"
			f.Add = countLines(filepath.Join(root, rel))
		} else if f.St == "" {
			f.St = strings.TrimSpace(l[:2])[:1]
		}
	}
	for _, f := range files {
		g.Files = append(g.Files, f)
	}
	sort.Slice(g.Files, func(i, j int) bool { return g.Files[i].Path < g.Files[j].Path })
	if len(g.Files) > maxGitFiles {
		g.More = len(g.Files) - maxGitFiles
		g.Files = g.Files[:maxGitFiles]
	}
	if g.Files == nil {
		g.Files = []*gitFile{}
	}
	return g
}

func countLines(path string) int {
	info, err := os.Stat(path)
	if err != nil || info.IsDir() || info.Size() > 4<<20 {
		return 0
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return 0
	}
	return len(lines(string(raw)))
}

func gitRepos(agents map[string]*gAgent, order []string, bases map[string]string) []*gitRepo {
	byRoot := map[string]*gitRepo{}
	var out []*gitRepo
	for _, k := range order {
		ag := agents[k]
		if ag == nil || ag.Kind != "session" || ag.Cwd == "" {
			continue
		}
		root := gitOut(ag.Cwd, "rev-parse", "--show-toplevel")
		if root == "" {
			continue
		}
		if g := byRoot[root]; g != nil {
			g.Agents = append(g.Agents, k)
			continue
		}
		g := gitRepoOf(root, bases[root])
		if g == nil {
			continue
		}
		g.Agents = []string{k}
		byRoot[root] = g
		out = append(out, g)
	}
	return out
}

func runFileDiff(cwd, path, want string) diffOut {
	root := gitOut(cwd, "rev-parse", "--show-toplevel")
	if root == "" {
		return diffOut{State: "no-git", Path: path}
	}
	ref, base := gitBaseOf(root, want)
	rel, err := filepath.Rel(realPath(root), realPath(path))
	if err != nil || strings.HasPrefix(rel, "..") {
		return diffOut{State: "outside", Path: path}
	}
	d := diffOut{State: "ok", Tool: "git", Path: path, St: "ok", BaseRef: ref}
	tracked := gitOut(root, "ls-files", "--", rel) != ""
	var out string
	switch {
	case tracked && base != "":
		d.Git = "changed"
		out = gitRaw(root, "diff", "--no-renames", "--no-color", "-U3", base, "--", rel)
	case tracked:
		d.Git = "same"
	case gitOK(root, "check-ignore", "-q", "--", rel):
		d.Git = "ignored"
		return d
	default:
		d.Git = "untracked"
		raw, err := os.ReadFile(path)
		if err != nil {
			return diffOut{State: "missing", Path: path}
		}
		d.Hunks = addHunk(string(raw))
	}
	if out != "" {
		d.Hunks = parseHunks(out)
	}
	if d.Git == "changed" && len(d.Hunks) == 0 {
		d.Git = "same"
	}
	for _, h := range d.Hunks {
		for _, l := range h.Lines {
			switch {
			case strings.HasPrefix(l, "+"):
				d.Add++
			case strings.HasPrefix(l, "-"):
				d.Del++
			}
		}
	}
	return d
}

var hunkHead = regexp.MustCompile(`^@@ -(\d+)(?:,(\d+))? \+(\d+)(?:,(\d+))? @@`)

func parseHunks(out string) []hunk {
	var hs []hunk
	var cur *hunk
	num := func(s string) int {
		if s == "" {
			return 1
		}
		n, _ := strconv.Atoi(s)
		return n
	}
	for l := range strings.SplitSeq(out, "\n") {
		if m := hunkHead.FindStringSubmatch(l); m != nil {
			hs = append(hs, hunk{OldStart: num(m[1]), OldLines: num(m[2]), NewStart: num(m[3]), NewLines: num(m[4])})
			cur = &hs[len(hs)-1]
			continue
		}
		if cur == nil || l == "" {
			continue
		}
		switch l[0] {
		case ' ', '+', '-', '\\':
			cur.Lines = append(cur.Lines, l)
		}
	}
	return hs
}

func runBranches(cwd string) gitBranches {
	root := gitOut(cwd, "rev-parse", "--show-toplevel")
	if root == "" {
		return gitBranches{State: "no-git", Local: []string{}, Origin: []string{}}
	}
	b := gitBranches{State: "ok", Root: root, Current: gitOut(root, "branch", "--show-current"), Local: []string{}, Origin: []string{}}
	b.Default, _ = gitBase(root)
	def := strings.TrimPrefix(b.Default, "origin/")
	for l := range strings.SplitSeq(gitOut(root, "for-each-ref", "--format=%(refname:short)", "refs/heads", "refs/remotes/origin"), "\n") {
		switch {
		case l == "" || l == "origin" || l == "origin/HEAD":
		case strings.HasPrefix(l, "origin/"):
			b.Origin = append(b.Origin, l)
		default:
			b.Local = append(b.Local, l)
		}
	}
	first := func(list []string, name string) {
		for i, n := range list {
			if n == name && i > 0 {
				copy(list[1:i+1], list[0:i])
				list[0] = name
				return
			}
		}
	}
	first(b.Local, def)
	first(b.Origin, "origin/"+def)
	return b
}

func realPath(p string) string {
	if r, err := filepath.EvalSymlinks(p); err == nil {
		return r
	}
	if r, err := filepath.EvalSymlinks(filepath.Dir(p)); err == nil {
		return filepath.Join(r, filepath.Base(p))
	}
	return p
}
