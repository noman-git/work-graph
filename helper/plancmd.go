package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

type planCmd struct {
	tid  string
	text string
}

var planInCmd = regexp.MustCompile(`(?:~|\$HOME|\$\{HOME\})?[\w./@+-]*(?:\.plans/[\w.@+-]+\.md|openspec/changes/(?:archive/)?[\w.@+-]+/tasks\.md)`)

func cmdPlans(cmd, cwd string) []string {
	var out []string
	for _, m := range planInCmd.FindAllString(cmd, -1) {
		p := m
		switch {
		case strings.HasPrefix(p, "~/"):
			p = filepath.Join(home(), p[2:])
		case strings.HasPrefix(p, "$HOME/"):
			p = filepath.Join(home(), p[6:])
		case strings.HasPrefix(p, "${HOME}/"):
			p = filepath.Join(home(), p[8:])
		case !filepath.IsAbs(p):
			if cwd == "" {
				continue
			}
			p = filepath.Join(cwd, p)
		}
		out = append(out, filepath.Clean(p))
	}
	return out
}

func namesPlan(cmd, cwd, key string) bool {
	for _, p := range cmdPlans(cmd, cwd) {
		if samePlan(key, p) {
			return true
		}
	}
	return false
}

func tickSource(cmds []planCmd, step string, on bool) *planCmd {
	box := `\[ \]`
	if on {
		box = `\[x\]`
	}
	re := regexp.MustCompile(`(^|[^\\])` + box + ` ` + regexp.QuoteMeta(step) + `(\s|$)`)
	for i := len(cmds) - 1; i >= 0; i-- {
		if re.MatchString(cmds[i].text) {
			return &cmds[i]
		}
	}
	if len(cmds) > 0 {
		return &cmds[len(cmds)-1]
	}
	return nil
}

type cmdLine struct {
	Cwd     string `json:"cwd"`
	Message *struct {
		Content json.RawMessage `json:"content"`
	} `json:"message"`
}

func planMentions(line []byte) []string {
	var out []string
	for _, m := range planPathRe.FindAllSubmatch(line, -1) {
		out = append(out, string(m[1]))
	}
	if !bytes.Contains(line, []byte(`"command"`)) || !(bytes.Contains(line, []byte(".plans/")) || bytes.Contains(line, []byte("openspec/changes/"))) {
		return out
	}
	var r cmdLine
	if json.Unmarshal(line, &r) != nil || r.Message == nil || len(r.Message.Content) == 0 || r.Message.Content[0] != '[' {
		return out
	}
	var bs []block
	if json.Unmarshal(r.Message.Content, &bs) != nil {
		return out
	}
	for _, b := range bs {
		if b.Type != "tool_use" || b.Name != "Bash" {
			continue
		}
		for _, p := range cmdPlans(str(b.Input, "command"), r.Cwd) {
			if info, err := os.Stat(p); err == nil && !info.IsDir() {
				out = append(out, p)
			}
		}
	}
	return out
}

func lastPlanIn(data []byte) string {
	last := ""
	for line := range bytes.SplitSeq(data, []byte("\n")) {
		if !bytes.Contains(line, []byte(".plans/")) && !bytes.Contains(line, []byte("openspec/changes/")) {
			continue
		}
		if m := planMentions(line); len(m) > 0 {
			last = m[len(m)-1]
		}
	}
	return last
}
