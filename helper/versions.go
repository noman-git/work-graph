package main

import (
	"encoding/json"
	"strings"
)

type planUse struct {
	FilePath     string  `json:"filePath"`
	OldString    string  `json:"oldString"`
	NewString    string  `json:"newString"`
	ReplaceAll   bool    `json:"replaceAll"`
	OriginalFile *string `json:"originalFile"`
	Content      *string `json:"content"`
	File         *struct {
		Content    string `json:"content"`
		NumLines   int    `json:"numLines"`
		StartLine  int    `json:"startLine"`
		TotalLines int    `json:"totalLines"`
	} `json:"file"`
}

func stepsOf(text string) []planStep {
	_, steps := parsePlanText(text)
	return steps
}

func sameIDs(a, b []planStep) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].ID != b[i].ID {
			return false
		}
	}
	return true
}

func sameSteps(a, b []planStep) bool {
	if !sameIDs(a, b) {
		return false
	}
	for i := range a {
		if plainTitle(a[i].Title) != plainTitle(b[i].Title) {
			return false
		}
	}
	return true
}

func titleMatch(a, b string) bool {
	pa, pb := plainTitle(a), plainTitle(b)
	return pa != "" && pb != "" && (pa == pb || strings.HasPrefix(pa, pb) || strings.HasPrefix(pb, pa))
}

func similarity(a, b string) float64 {
	wa, wb := map[string]bool{}, map[string]bool{}
	for _, w := range strings.Fields(plainTitle(a)) {
		wa[w] = true
	}
	for _, w := range strings.Fields(plainTitle(b)) {
		wb[w] = true
	}
	if len(wa) == 0 || len(wb) == 0 {
		return 0
	}
	both := 0
	for w := range wa {
		if wb[w] {
			both++
		}
	}
	return float64(both) / float64(len(wa)+len(wb)-both)
}

func alignSteps(old, cur []planStep) map[string]string {
	out := map[string]string{}
	if sameIDs(old, cur) {
		for _, s := range old {
			out[s.ID] = s.ID
		}
		return out
	}
	n, m := len(old), len(cur)
	ta, tb := make([]string, n), make([]string, m)
	for i, s := range old {
		ta[i] = plainTitle(s.Title)
	}
	for j, s := range cur {
		tb[j] = plainTitle(s.Title)
	}
	dp := make([][]int, n+1)
	for i := range dp {
		dp[i] = make([]int, m+1)
	}
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			if ta[i] != "" && ta[i] == tb[j] {
				dp[i][j] = dp[i+1][j+1] + 1
			} else {
				dp[i][j] = max(dp[i+1][j], dp[i][j+1])
			}
		}
	}
	pair := make([]int, n)
	used := make([]bool, m)
	for i := range pair {
		pair[i] = -1
	}
	for i, j := 0, 0; i < n && j < m; {
		switch {
		case ta[i] != "" && ta[i] == tb[j]:
			pair[i], used[j] = j, true
			i++
			j++
		case dp[i+1][j] >= dp[i][j+1]:
			i++
		default:
			j++
		}
	}
	for i := range old {
		for j := range cur {
			if pair[i] < 0 && !used[j] && ta[i] != "" && ta[i] == tb[j] {
				pair[i], used[j] = j, true
			}
		}
	}
	gapOld, gapNew := map[int][]int{}, map[int][]int{}
	key := -1
	for i := range old {
		if pair[i] >= 0 {
			key = pair[i]
			continue
		}
		gapOld[key] = append(gapOld[key], i)
	}
	key = -1
	for j := range cur {
		if used[j] {
			key = j
			continue
		}
		gapNew[key] = append(gapNew[key], j)
	}
	for k, os := range gapOld {
		ns := gapNew[k]
		if len(os) == len(ns) {
			for x, i := range os {
				pair[i], used[ns[x]] = ns[x], true
			}
			continue
		}
		for {
			bi, bj, best := -1, -1, 0.34
			for _, i := range os {
				for _, j := range ns {
					if pair[i] < 0 && !used[j] {
						if s := similarity(old[i].Title, cur[j].Title); s >= best {
							bi, bj, best = i, j, s
						}
					}
				}
			}
			if bi < 0 {
				break
			}
			pair[bi], used[bj] = bj, true
		}
	}
	for i, s := range old {
		if pair[i] >= 0 {
			out[s.ID] = cur[pair[i]].ID
		} else {
			out[s.ID] = "0"
		}
	}
	return out
}

func applyEdit(text, old, new string, all bool) string {
	if old == "" {
		return text
	}
	if all {
		return strings.ReplaceAll(text, old, new)
	}
	return strings.Replace(text, old, new, 1)
}

func (w *walker) tick() int {
	w.n++
	return w.n
}

func (w *walker) remap(m map[string]string, limit int) {
	f := func(id string) string {
		if v, ok := m[id]; ok && id != "" && id != "0" {
			return v
		}
		return id
	}
	for _, a := range w.actions {
		if a.ord < limit {
			a.Step = f(a.Step)
		}
	}
	for _, s := range w.subs {
		if s.ord < limit {
			s.Step = f(s.Step)
		}
	}
	for _, b := range w.backs {
		if b.ord < limit {
			b.From, b.To = f(b.From), f(b.To)
		}
	}
	for _, c := range w.checks {
		if c.ord < limit {
			c.Step = f(c.Step)
		}
	}
	if w.stepOrd < limit {
		w.step = f(w.step)
	}
}

func (w *walker) observe(steps []planStep, limit int) {
	if len(steps) == 0 {
		return
	}
	if w.ver != nil && !sameSteps(w.ver, steps) {
		w.remap(alignSteps(w.ver, steps), limit)
	}
	w.ver = steps
	w.verOrd = w.n
}

func (w *walker) outside(limit int) int {
	if w.bashOrd > w.verOrd {
		return w.bashOrd + 1
	}
	return limit
}

func (w *walker) settle(steps []planStep) {
	w.observe(steps, w.outside(w.n+1))
}

func (w *walker) planResult(a *gAction, raw json.RawMessage) {
	if !w.marks || w.plan == "" || a.Path == "" || !samePlan(w.plan, a.Path) || len(raw) == 0 || raw[0] != '{' {
		return
	}
	var r planUse
	if json.Unmarshal(raw, &r) != nil {
		return
	}
	switch a.K {
	case "R":
		if f := r.File; f != nil && f.StartLine <= 1 && f.NumLines >= f.TotalLines {
			w.observe(stepsOf(f.Content), w.outside(a.ord+1))
		}
	case "E":
		if r.OriginalFile == nil {
			return
		}
		w.observe(stepsOf(*r.OriginalFile), w.outside(a.ord+1))
		if r.OldString != "" {
			w.observe(stepsOf(applyEdit(*r.OriginalFile, r.OldString, r.NewString, r.ReplaceAll)), a.ord+1)
		}
	case "W":
		if r.OriginalFile != nil {
			w.observe(stepsOf(*r.OriginalFile), w.outside(a.ord+1))
		}
		if r.Content != nil {
			w.observe(stepsOf(*r.Content), a.ord+1)
		}
	}
}
