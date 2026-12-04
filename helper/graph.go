package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

type gAction struct {
	Seq  int      `json:"seq"`
	Lid  string   `json:"lid"`
	A    string   `json:"a"`
	Step string   `json:"s"`
	K    string   `json:"k"`
	T    string   `json:"t"`
	Path string   `json:"path,omitempty"`
	St   string   `json:"st"`
	At   int64    `json:"at"`
	Add  int      `json:"add"`
	Del  int      `json:"del"`
	D    []string `json:"d,omitempty"`
	Sub  string   `json:"sub,omitempty"`
	Tid  string   `json:"tid,omitempty"`
	ord  int
}

type gAgent struct {
	Letter    string `json:"letter"`
	Kind      string `json:"kind"`
	Session   string `json:"session,omitempty"`
	Cwd       string `json:"cwd,omitempty"`
	Branch    string `json:"branch,omitempty"`
	Type      string `json:"type,omitempty"`
	Desc      string `json:"desc,omitempty"`
	ParentSeq int    `json:"parentSeq,omitempty"`
	Start     int64  `json:"start,omitempty"`
	End       int64  `json:"end,omitempty"`
	Status    string `json:"status"`
	Step      string `json:"step,omitempty"`
	Focused   bool   `json:"focused,omitempty"`
	Live      bool   `json:"live,omitempty"`
	File      string `json:"file,omitempty"`
	parentTid string
	first     int64
	ord       int
}

type gBack struct {
	A     string `json:"a"`
	From  string `json:"from"`
	To    string `json:"to"`
	At    int    `json:"at"`
	Ret   int    `json:"ret,omitempty"`
	Cause string `json:"cause,omitempty"`
	Why   string `json:"why"`
	t     int64
	tRet  int64
	ord   int
}

type gCheck struct {
	Step string `json:"step"`
	On   bool   `json:"on"`
	At   int    `json:"at"`
	tid  string
	ord  int
}

type graphOut struct {
	State      string             `json:"state"`
	Session    string             `json:"session,omitempty"`
	Transcript string             `json:"transcript,omitempty"`
	Cwd        string             `json:"cwd,omitempty"`
	Plan       *planFile          `json:"plan,omitempty"`
	Agents     map[string]*gAgent `json:"agents,omitempty"`
	Order      []string           `json:"order,omitempty"`
	Actions    []*gAction         `json:"actions,omitempty"`
	Backs      []*gBack           `json:"backs,omitempty"`
	Checks     []*gCheck          `json:"checks,omitempty"`
	Count      int                `json:"count,omitempty"`
	Git        []*gitRepo         `json:"git,omitempty"`
	Now        int64              `json:"now"`
}

type resultBlock struct {
	Type      string          `json:"type"`
	ToolUseID string          `json:"tool_use_id"`
	IsError   bool            `json:"is_error"`
	Content   json.RawMessage `json:"content"`
}

type walker struct {
	letter  string
	plan    string
	step    string
	actions []*gAction
	calls   map[string]*gAction
	subs    []*gAgent
	backs   []*gBack
	checks  []*gCheck
	marks   bool
	cwd     string
	cmds    []planCmd
	steps   []planStep
	ver     []planStep
	verOrd  int
	bashOrd int
	stepOrd int
	n       int
}

const maxActions = 600

func resultText(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	if raw[0] == '"' {
		var s string
		json.Unmarshal(raw, &s)
		return s
	}
	var parts []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	json.Unmarshal(raw, &parts)
	var b strings.Builder
	for _, p := range parts {
		if p.Type == "text" {
			b.WriteString(p.Text)
			b.WriteString("\n")
		}
	}
	return b.String()
}

func lines(s string) []string {
	s = strings.TrimRight(s, "\n")
	if s == "" {
		return nil
	}
	return strings.Split(s, "\n")
}

func diffLines(old, new string) (int, int, []string) {
	a, b := lines(old), lines(new)
	i := 0
	for i < len(a) && i < len(b) && a[i] == b[i] {
		i++
	}
	j := 0
	for j < len(a)-i && j < len(b)-i && a[len(a)-1-j] == b[len(b)-1-j] {
		j++
	}
	da, db := a[i:len(a)-j], b[i:len(b)-j]
	var d []string
	for k, l := range da {
		if k >= 3 {
			break
		}
		d = append(d, "-"+clip(l, 110))
	}
	for k, l := range db {
		if k >= 4 {
			break
		}
		d = append(d, "+"+clip(l, 110))
	}
	return len(db), len(da), d
}

func lastLines(s string, n int) []string {
	var out []string
	ls := lines(s)
	for k := len(ls) - 1; k >= 0 && len(out) < n; k-- {
		l := strings.TrimRight(ls[k], " \t\r")
		if strings.TrimSpace(l) == "" {
			continue
		}
		out = append([]string{clip(l, 110)}, out...)
	}
	return out
}

func kindOf(name string) string {
	switch name {
	case "Read":
		return "R"
	case "Edit", "MultiEdit", "NotebookEdit":
		return "E"
	case "Write":
		return "W"
	case "Bash":
		return "$"
	case "Grep", "Glob":
		return "?"
	case "Agent", "Task":
		return "A"
	}
	return "O"
}

func (w *walker) toolUse(b block, at int64) {
	if internalTools[b.Name] {
		return
	}
	a := &gAction{A: w.letter, Step: w.step, K: kindOf(b.Name), St: "run", At: at, Tid: b.ID}
	a.ord = w.tick()
	switch a.K {
	case "R", "E", "W":
		a.Path = firstOf(b.Input, "file_path", "notebook_path")
		a.T = a.Path
	case "$":
		cmd := strings.TrimSpace(str(b.Input, "command"))
		if i := strings.IndexByte(cmd, '\n'); i >= 0 {
			cmd = cmd[:i] + " …"
		}
		a.T = clip(cmd, 120)
		if full := str(b.Input, "command"); w.plan != "" && namesPlan(full, w.cwd, w.plan) {
			w.cmds = append(w.cmds, planCmd{tid: b.ID, text: full})
			w.bashOrd = a.ord
		}
	case "?":
		a.T = short(str(b.Input, "pattern"), 80)
		if p := str(b.Input, "path"); p != "" {
			a.T += " in " + filepath.Base(p)
		}
	case "A":
		a.T = firstOf(b.Input, "description", "subagent_type")
		w.subs = append(w.subs, &gAgent{Kind: "sub", Type: str(b.Input, "subagent_type"), Desc: str(b.Input, "description"), Start: at, Status: "run", Step: w.step, parentTid: b.ID, ord: a.ord})
	default:
		a.T, _ = label(b.Name, b.Input)
	}
	switch b.Name {
	case "Edit":
		a.Add, a.Del, a.D = diffLines(str(b.Input, "old_string"), str(b.Input, "new_string"))
	case "MultiEdit":
		if edits, ok := b.Input["edits"].([]any); ok {
			for _, e := range edits {
				if m, ok := e.(map[string]any); ok {
					ad, de, d := diffLines(str(m, "old_string"), str(m, "new_string"))
					a.Add += ad
					a.Del += de
					if len(a.D) < 7 {
						a.D = append(a.D, d...)
					}
				}
			}
		}
	case "Write":
		ls := lines(str(b.Input, "content"))
		a.Add = len(ls)
		for k, l := range ls {
			if k >= 3 {
				break
			}
			a.D = append(a.D, "+"+clip(l, 110))
		}
	}
	if w.plan != "" && a.Path != "" && samePlan(w.plan, a.Path) && (b.Name == "Edit" || b.Name == "MultiEdit") {
		var pairs [][2]string
		if b.Name == "Edit" {
			pairs = append(pairs, [2]string{str(b.Input, "old_string"), str(b.Input, "new_string")})
		} else if edits, ok := b.Input["edits"].([]any); ok {
			for _, e := range edits {
				if m, ok := e.(map[string]any); ok {
					pairs = append(pairs, [2]string{str(m, "old_string"), str(m, "new_string")})
				}
			}
		}
		ord := w.tick()
		for _, p := range pairs {
			on, off := checkChanges(p[0], p[1])
			for _, s := range on {
				w.checks = append(w.checks, &gCheck{Step: s, On: true, tid: b.ID, ord: ord})
			}
			for _, s := range off {
				w.checks = append(w.checks, &gCheck{Step: s, On: false, tid: b.ID, ord: ord})
			}
		}
	}
	w.actions = append(w.actions, a)
	w.calls[b.ID] = a
}

func (w *walker) toolResult(r resultBlock, at int64, raw json.RawMessage) {
	a := w.calls[r.ToolUseID]
	if a == nil {
		return
	}
	a.St = "ok"
	if !r.IsError {
		w.planResult(a, raw)
	}
	text := resultText(r.Content)
	if r.IsError {
		a.St = "fail"
		switch {
		case gateStop.MatchString(text):
			a.St = "gate"
		case denied.MatchString(text):
			a.St = "deny"
		}
	}
	switch a.K {
	case "$":
		if r.IsError {
			a.D = lastLines(text, 3)
		} else {
			a.D = lastLines(text, 1)
		}
	case "A":
		for _, s := range w.subs {
			if s.parentTid == r.ToolUseID {
				s.End = at
				s.Status = a.St
			}
		}
		if t := strings.TrimSpace(text); t != "" {
			a.D = []string{"Result: " + clip(strings.Join(strings.Fields(t), " "), 160)}
		}
	case "E", "W":
		if r.IsError {
			a.D = lastLines(text, 1)
		}
	}
	if r.IsError {
		var kept []*gCheck
		for _, c := range w.checks {
			if c.tid != r.ToolUseID {
				kept = append(kept, c)
			}
		}
		w.checks = kept
		var cmds []planCmd
		for _, c := range w.cmds {
			if c.tid != r.ToolUseID {
				cmds = append(cmds, c)
			}
		}
		w.cmds = cmds
	}
}

func (w *walker) text(t string, at int64) {
	if !w.marks {
		return
	}
	list := w.ver
	if list == nil || w.bashOrd > w.verOrd {
		list = w.steps
	}
	for _, m := range markers(t, list) {
		ord := w.tick()
		switch m.kind {
		case "step":
			for _, b := range w.backs {
				if b.tRet == 0 && b.From == m.step {
					b.tRet = at
				}
			}
			w.step = m.step
		case "back":
			w.backs = append(w.backs, &gBack{A: w.letter, From: w.step, To: m.step, Why: m.text, t: at, ord: ord})
			w.step = m.step
		case "off":
			w.step = "0"
		}
		w.stepOrd = ord
	}
}

func (w *walker) walk(path string, offset int64) {
	eachLine(path, offset, func(_ int64, line []byte) { w.line(line) })
}

func (w *walker) line(line []byte) {
	var r record
	if json.Unmarshal(line, &r) != nil || r.Message == nil {
		return
	}
	ts := millis(r.Timestamp)
	var at int64
	if ts != nil {
		at = *ts
	}
	switch r.Type {
	case "assistant":
		for _, b := range r.Message.blocks() {
			switch b.Type {
			case "text":
				w.text(b.Text, at)
			case "tool_use":
				w.toolUse(b, at)
			}
		}
	case "user":
		if len(r.Message.Content) == 0 || r.Message.Content[0] != '[' {
			return
		}
		var rs []resultBlock
		if json.Unmarshal(r.Message.Content, &rs) != nil {
			return
		}
		for _, b := range rs {
			if b.Type == "tool_result" {
				w.toolResult(b, at, r.ToolUseResult)
			}
		}
	}
}

var (
	nonWord  = regexp.MustCompile(`[^A-Za-z0-9]`)
	gateStop = regexp.MustCompile(`no step line (was written|follows)|Work Graph: (plan steps|tasks) must be numbered`)
	denied   = regexp.MustCompile(`(?i)requires approval|requested permissions|permission to use \w+ has been denied|was blocked|user (rejected|denied|doesn't want)|hook error`)
)

func projectDir(cwd string) string {
	return filepath.Join(home(), ".claude", "projects", nonWord.ReplaceAllString(cwd, "-"))
}

func gitOut(dir string, args ...string) string {
	out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func worktrees(cwd string) []string {
	out := gitOut(cwd, "worktree", "list", "--porcelain")
	var list []string
	for _, l := range strings.Split(out, "\n") {
		if p, ok := strings.CutPrefix(l, "worktree "); ok {
			list = append(list, p)
		}
	}
	if len(list) == 0 {
		list = []string{cwd}
	}
	return list
}

type scanEntry struct {
	Size int64  `json:"size"`
	Plan string `json:"plan"`
	Hit  string `json:"hit"`
}

func scanCachePath() string {
	return filepath.Join(home(), ".cache", "work-graph", "scan.json")
}

func otherSessions(key, cwd, self string) map[string]string {
	cache := map[string]scanEntry{}
	if raw, err := os.ReadFile(scanCachePath()); err == nil {
		json.Unmarshal(raw, &cache)
	}
	found := map[string]string{}
	cutoff := time.Now().Add(-14 * 24 * time.Hour)
	for _, wt := range worktrees(cwd) {
		files, _ := filepath.Glob(filepath.Join(projectDir(wt), "*.jsonl"))
		for _, f := range files {
			if f == self {
				continue
			}
			info, err := os.Stat(f)
			if err != nil || info.ModTime().Before(cutoff) {
				continue
			}
			e, ok := cache[f]
			if !ok || e.Size != info.Size() || e.Plan != key {
				e = scanEntry{Size: info.Size(), Plan: key}
				if raw, err := os.ReadFile(f); err == nil {
					for _, m := range planPathRe.FindAllSubmatch(raw, -1) {
						if samePlan(key, string(m[1])) {
							e.Hit = string(m[1])
							break
						}
					}
				}
				cache[f] = e
			}
			if e.Hit != "" {
				found[f] = e.Hit
			}
		}
	}
	os.MkdirAll(filepath.Dir(scanCachePath()), 0o755)
	if out, err := json.Marshal(cache); err == nil {
		os.WriteFile(scanCachePath(), out, 0o644)
	}
	return found
}

func sessionCwd(path string) string {
	var cwd string
	eachLine(path, 0, func(_ int64, line []byte) {
		if cwd != "" {
			return
		}
		var r struct {
			Cwd string `json:"cwd"`
		}
		if json.Unmarshal(line, &r) == nil && r.Cwd != "" {
			cwd = r.Cwd
		}
	})
	return cwd
}

var skipWords = map[string]bool{"write": true, "add": true, "find": true, "fix": true, "run": true, "check": true, "update": true, "make": true, "create": true, "build": true, "review": true, "read": true, "explore": true, "search": true, "look": true, "get": true, "set": true, "do": true, "implement": true, "refactor": true, "remove": true, "the": true, "a": true, "an": true, "for": true, "of": true, "to": true, "and": true, "in": true, "on": true, "test": true, "tests": true}

func pickLetter(desc string, used map[string]bool) string {
	words := strings.Fields(strings.ToLower(nonWord.ReplaceAllString(desc, " ")))
	var main, rest []string
	for _, w := range words {
		if skipWords[w] {
			rest = append(rest, w)
		} else {
			main = append(main, w)
		}
	}
	for _, w := range append(main, rest...) {
		if s := strings.ToUpper(w[:1]); s[0] >= 'A' && s[0] <= 'Z' && !used[s] {
			used[s] = true
			return s
		}
	}
	for _, w := range append(main, rest...) {
		for _, r := range strings.ToUpper(w) {
			if s := string(r); r >= 'A' && r <= 'Z' && !used[s] {
				used[s] = true
				return s
			}
		}
	}
	for r := 'A'; r <= 'Z'; r++ {
		if s := string(r); !used[s] {
			used[s] = true
			return s
		}
	}
	return "?"
}

func readSubMetas(transcript string) map[string]agentMeta {
	return readMetas(transcript, strings.TrimSuffix(filepath.Base(transcript), ".jsonl"))
}

func runGraph(address string, bases map[string]string) any {
	fg, ok := foregroundOf(address)
	if !ok {
		return map[string]any{"state": "no-terminal", "address": address, "now": time.Now().UnixMilli()}
	}
	s, ok := sessionOf(fg.Pid)
	if !ok {
		return map[string]any{"state": "no-claude", "address": address, "now": time.Now().UnixMilli()}
	}
	path, ok := transcriptOf(s.ID)
	if !ok {
		return map[string]any{"state": "no-transcript", "session": s.ID, "cwd": s.Cwd, "now": time.Now().UnixMilli()}
	}
	return buildGraph(path, s.ID, s.Cwd, bases)
}

func buildGraph(path, id, cwd string, bases map[string]string) graphOut {
	g := buildGraphOf(path, id, cwd, bases)
	g.Transcript = path
	return g
}

func buildGraphOf(path, id, cwd string, bases map[string]string) graphOut {
	now := time.Now().UnixMilli()
	plan := latestPlan(path)
	if plan == "" {
		return graphOut{State: "no-plan", Session: id, Cwd: cwd, Now: now}
	}
	pf, ok := readPlan(plan)
	if !ok {
		return graphOut{State: "no-plan", Session: id, Cwd: cwd, Now: now}
	}
	key := planKey(plan)
	sessions := map[string]string{path: plan}
	for f, hit := range otherSessions(key, cwd, path) {
		sessions[f] = hit
	}
	type sess struct {
		file, hit string
		start     int64
		first     int64
	}
	var list []*sess
	for f, hit := range sessions {
		st := planStart(f, hit)
		var first int64
		if l := firstLine(f, st); l != nil {
			var r record
			if json.Unmarshal(l, &r) == nil {
				if t := millis(r.Timestamp); t != nil {
					first = *t
				}
			}
		}
		list = append(list, &sess{file: f, hit: hit, start: st, first: first})
	}
	sort.Slice(list, func(i, j int) bool { return list[i].first < list[j].first })
	letters := []string{"M", "W", "V", "U", "T", "S"}
	used := map[string]bool{}
	for _, l := range letters {
		used[l] = true
	}
	agents := map[string]*gAgent{}
	var order []string
	var all []*gAction
	var backs []*gBack
	var checks []*gCheck
	var cmds []planCmd
	for i, se := range list {
		if i >= len(letters) {
			break
		}
		letter := letters[i]
		sid := strings.TrimSuffix(filepath.Base(se.file), ".jsonl")
		scwd := cwd
		if se.file != path {
			scwd = sessionCwd(se.file)
		}
		ag := &gAgent{Letter: letter, Kind: "session", Session: sid, Cwd: scwd, Branch: gitOut(scwd, "branch", "--show-current"), Status: "ok", Focused: se.file == path, Step: "0", File: se.file}
		if info, err := os.Stat(se.file); err == nil {
			ag.Live = time.Since(info.ModTime()) < 3*time.Minute
		}
		agents[letter] = ag
		order = append(order, letter)
		w := &walker{letter: letter, plan: key, step: "0", calls: map[string]*gAction{}, marks: true, cwd: scwd, steps: pf.Steps}
		w.walkCached(se.file, se.start)
		w.settle(pf.Steps)
		ag.Step = w.step
		if len(w.actions) > 0 {
			ag.Start = w.actions[0].At
			ag.End = w.actions[len(w.actions)-1].At
		}
		metas := readSubMetas(se.file)
		for _, sub := range w.subs {
			sub.Letter = pickLetter(sub.Desc, used)
			meta, hasMeta := metas[sub.parentTid]
			sub.File = meta.file
			if sub.Type == "" {
				sub.Type = meta.AgentType
			}
			agents[sub.Letter] = sub
			order = append(order, sub.Letter)
			if parent := w.calls[sub.parentTid]; parent != nil {
				parent.Sub = sub.Letter
			}
			if sub.File == "" {
				continue
			}
			sw := &walker{letter: sub.Letter, step: sub.Step, calls: map[string]*gAction{}}
			sw.walkCached(sub.File, 0)
			all = append(all, sw.actions...)
			if hasMeta && meta.RequestShape == "background" {
				sub.Status = "run"
				if meta.Finished {
					sub.Status = "ok"
				}
				if len(sw.actions) > 0 {
					sub.End = sw.actions[len(sw.actions)-1].At
				}
				if sub.Status == "run" {
					sub.End = 0
				}
			}
		}
		all = append(all, w.actions...)
		backs = append(backs, w.backs...)
		checks = append(checks, w.checks...)
		cmds = append(cmds, w.cmds...)
	}
	sort.SliceStable(all, func(i, j int) bool { return all[i].At < all[j].At })
	count := len(all)
	if len(all) > maxActions {
		all = all[len(all)-maxActions:]
	}
	byTid := map[string]*gAction{}
	counters := map[string]int{}
	for i, a := range all {
		a.Seq = count - len(all) + i + 1
		byTid[a.Tid] = a
	}
	for _, a := range all {
		counters[a.A]++
	}
	seen := map[string]int{}
	for i := len(all) - 1; i >= 0; i-- {
		a := all[i]
		n := counters[a.A] - seen[a.A]
		seen[a.A]++
		if a.A == "M" {
			a.Lid = "#" + strconv.Itoa(n)
		} else {
			a.Lid = a.A + strconv.Itoa(n)
		}
	}
	ownerOf := map[string]string{}
	for _, ag := range agents {
		if ag.Kind == "sub" {
			if p := byTid[ag.parentTid]; p != nil {
				ag.ParentSeq = p.Seq
				ownerOf[ag.Letter] = p.A
			}
		}
	}
	firstAfter := func(letter string, t int64) int {
		for _, a := range all {
			if a.A == letter && a.At >= t {
				return a.Seq
			}
		}
		return 0
	}
	for _, b := range backs {
		b.At = firstAfter(b.A, b.t)
		if b.tRet > 0 {
			b.Ret = firstAfter(b.A, b.tRet)
		}
		for _, a := range all {
			if a.At > b.t {
				break
			}
			mine := a.A == b.A || (agents[a.A] != nil && agents[a.A].Kind == "sub" && ownerOf[a.A] == b.A)
			if a.St == "fail" && mine && a.Step == b.From {
				b.Cause = a.Lid
			}
		}
	}
	var kept []*gCheck
	for _, c := range checks {
		if a := byTid[c.tid]; a != nil {
			c.At = a.Seq
			kept = append(kept, c)
		}
	}
	sort.SliceStable(kept, func(i, j int) bool { return kept[i].At < kept[j].At })
	kept = bashTicks(pf, kept, cmds, byTid)
	if all == nil {
		all = []*gAction{}
	}
	return graphOut{State: "ok", Session: id, Cwd: cwd, Plan: &pf, Agents: agents, Order: order, Actions: all, Backs: backs, Checks: kept, Count: count, Git: gitRepos(agents, order, bases), Now: now}
}

func bashTicks(pf planFile, kept []*gCheck, cmds []planCmd, byTid map[string]*gAction) []*gCheck {
	final := map[string]bool{}
	for _, c := range kept {
		final[c.Step] = c.On
	}
	added := false
	for _, s := range pf.Steps {
		if s.Checked == final[s.ID] {
			continue
		}
		src := tickSource(cmds, s.ID, s.Checked)
		if src == nil {
			continue
		}
		if a := byTid[src.tid]; a != nil {
			kept = append(kept, &gCheck{Step: s.ID, On: s.Checked, At: a.Seq, tid: src.tid})
			added = true
		}
	}
	if added {
		sort.SliceStable(kept, func(i, j int) bool { return kept[i].At < kept[j].At })
	}
	return kept
}
