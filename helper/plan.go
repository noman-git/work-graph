package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

var (
	stepLine   = regexp.MustCompile(`^\s*[-*]\s+\[([ xX])\]\s+\**(\d+(?:\.\d+)*)\.?\**(?:\s+(.*?))?\s*$`)
	titleLine  = regexp.MustCompile(`^#\s+(.+?)\s*$`)
	planPathRe = regexp.MustCompile(`"file_path":"([^"]*?(?:/\.plans/[^"/]+\.md|/openspec/changes/(?:archive/)?[^"/]+/tasks\.md))"`)
	markerRe   = regexp.MustCompile(`(?mi)^[\s>*_#]*(back to step|step|off plan|working on task)\s*(\d+(?:\.\d+)*)?(?:\s*/\s*\d+)?\s*[*_]*\s*:\s*[*_]*\s*(.*)$`)
	taskIDRe   = regexp.MustCompile(`^\**(\d+(?:\.\d+)*)\.?\**(?:\s|$)`)
	archiveRe  = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}-`)
)

type planStep struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Checked bool   `json:"checked"`
}

type planFile struct {
	Path  string     `json:"path"`
	Name  string     `json:"name"`
	Kind  string     `json:"kind"`
	Title string     `json:"title"`
	Steps []planStep `json:"steps"`
}

type marker struct {
	kind string
	step string
	text string
}

func parsePlanText(text string) (string, []planStep) {
	title := ""
	steps := []planStep{}
	for line := range strings.SplitSeq(text, "\n") {
		if title == "" {
			if m := titleLine.FindStringSubmatch(line); m != nil {
				title = strings.Trim(m[1], "*_ ")
				continue
			}
		}
		if m := stepLine.FindStringSubmatch(line); m != nil && strings.Trim(m[3], "*_ ") != "" {
			steps = append(steps, planStep{ID: m[2], Title: strings.Trim(m[3], "*_ "), Checked: m[1] != " "})
		}
	}
	return title, steps
}

func archived(path string) string {
	i := strings.Index(path, "/openspec/changes/")
	if i < 0 || strings.Contains(path, "/openspec/changes/archive/") {
		return ""
	}
	name := filepath.Base(filepath.Dir(path))
	found, _ := filepath.Glob(filepath.Join(path[:i], "openspec", "changes", "archive", "*-"+name, "tasks.md"))
	for j := len(found) - 1; j >= 0; j-- {
		if archiveRe.ReplaceAllString(filepath.Base(filepath.Dir(found[j])), "") == name {
			return found[j]
		}
	}
	return ""
}

func readPlan(path string) (planFile, bool) {
	raw, err := os.ReadFile(path)
	if err != nil {
		if path = archived(path); path == "" {
			return planFile{}, false
		}
		if raw, err = os.ReadFile(path); err != nil {
			return planFile{}, false
		}
	}
	p := planFile{Path: path, Kind: "plan", Name: strings.TrimSuffix(filepath.Base(path), ".md")}
	if strings.Contains(path, "/openspec/changes/") {
		p.Kind = "openspec"
		p.Name = archiveRe.ReplaceAllString(filepath.Base(filepath.Dir(path)), "")
	}
	p.Title, p.Steps = parsePlanText(string(raw))
	if p.Title == "" {
		p.Title = p.Name
	}
	return p, true
}

func planKey(path string) string {
	if i := strings.Index(path, "/openspec/changes/"); i >= 0 {
		return path[i:]
	}
	return path
}

func samePlan(key, path string) bool {
	if strings.HasPrefix(key, "/openspec/") {
		return strings.HasSuffix(path, key)
	}
	return path == key
}

func checkState(text string) map[string]bool {
	out := map[string]bool{}
	for line := range strings.SplitSeq(text, "\n") {
		if m := stepLine.FindStringSubmatch(line); m != nil {
			out[m[2]] = m[1] != " "
		}
	}
	return out
}

func checkChanges(before, after string) ([]string, []string) {
	a, b := stepsOf(before), stepsOf(after)
	if len(a) == 0 || len(b) == 0 {
		return checkByID(before, after)
	}
	var on, off []string
	usedA := make([]bool, len(a))
	pairOf := make([]int, len(b))
	for j, s := range b {
		pairOf[j] = -1
		for i, o := range a {
			if !usedA[i] && plainTitle(o.Title) == plainTitle(s.Title) {
				pairOf[j], usedA[i] = i, true
				break
			}
		}
	}
	for j, s := range b {
		for i, o := range a {
			if pairOf[j] < 0 && !usedA[i] && o.ID == s.ID {
				pairOf[j], usedA[i] = i, true
			}
		}
	}
	for j, s := range b {
		if pairOf[j] < 0 {
			continue
		}
		was := a[pairOf[j]].Checked
		if s.Checked && !was {
			on = append(on, s.ID)
		}
		if !s.Checked && was {
			off = append(off, s.ID)
		}
	}
	return on, off
}

func checkByID(before, after string) ([]string, []string) {
	a, b := checkState(before), checkState(after)
	var on, off []string
	for id, now := range b {
		was, ok := a[id]
		if !ok {
			continue
		}
		if now && !was {
			on = append(on, id)
		}
		if !now && was {
			off = append(off, id)
		}
	}
	return on, off
}

func markers(text string, steps []planStep) []marker {
	var out []marker
	for _, m := range markerRe.FindAllStringSubmatch(text, -1) {
		kind := strings.ToLower(m[1])
		switch kind {
		case "step":
			if m[2] == "" {
				continue
			}
			out = append(out, marker{kind: "step", step: stepByLine(m[2], m[3], steps), text: strings.TrimSpace(m[3])})
		case "back to step":
			if m[2] == "" {
				continue
			}
			out = append(out, marker{kind: "back", step: m[2], text: strings.TrimSpace(m[3])})
		case "working on task":
			if id := taskStep(m[2], strings.TrimSpace(m[3]), steps); id != "" {
				out = append(out, marker{kind: "step", step: id, text: strings.TrimSpace(m[3])})
			}
		default:
			out = append(out, marker{kind: "off", text: strings.TrimSpace(m[3])})
		}
	}
	return out
}

func stepByLine(id, text string, steps []planStep) string {
	for _, s := range steps {
		if s.ID == id && (titleMatch(s.Title, text) || plainTitle(text) == "") {
			return id
		}
	}
	for _, s := range steps {
		if titleMatch(s.Title, text) {
			return s.ID
		}
	}
	return id
}

func taskStep(nth, text string, steps []planStep) string {
	if m := taskIDRe.FindStringSubmatch(text); m != nil {
		if len(steps) == 0 {
			return m[1]
		}
		for _, s := range steps {
			if s.ID == m[1] {
				return s.ID
			}
		}
	}
	want := plainTitle(text)
	for _, s := range steps {
		if t := plainTitle(s.Title); want != "" && t != "" && (t == want || strings.HasPrefix(t, want) || strings.HasPrefix(want, t)) {
			return s.ID
		}
	}
	if i, err := strconv.Atoi(nth); err == nil && i >= 1 && i <= len(steps) {
		return steps[i-1].ID
	}
	return ""
}

func plainTitle(s string) string {
	return strings.Join(strings.Fields(strings.ToLower(nonWord.ReplaceAllString(s, " "))), " ")
}

func readTail(path string, n int64) ([]byte, int64) {
	f, err := os.Open(path)
	if err != nil {
		return nil, 0
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, 0
	}
	from := max(0, info.Size()-n)
	if _, err := f.Seek(from, io.SeekStart); err != nil {
		return nil, 0
	}
	data, _ := io.ReadAll(f)
	return data, from
}

func latestPlan(transcript string) string {
	for _, n := range []int64{16 << 20, 1 << 40} {
		data, from := readTail(transcript, n)
		if p := lastPlanIn(data); p != "" {
			return p
		}
		if from == 0 {
			return ""
		}
	}
	return ""
}

func planStart(transcript, plan string) int64 {
	raw, err := os.ReadFile(transcript)
	if err != nil {
		return 0
	}
	i := bytes.Index(raw, []byte(`"file_path":"`+plan+`"`))
	if i < 0 {
		return 0
	}
	return int64(bytes.LastIndexByte(raw[:i], '\n') + 1)
}
