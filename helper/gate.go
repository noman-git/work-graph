package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"
)

type hookInput struct {
	SessionID      string         `json:"session_id"`
	TranscriptPath string         `json:"transcript_path"`
	Cwd            string         `json:"cwd"`
	ToolName       string         `json:"tool_name"`
	ToolInput      map[string]any `json:"tool_input"`
	AgentID        string         `json:"agent_id"`
	ToolUseID      string         `json:"tool_use_id"`
}

var readOnly = regexp.MustCompile(`^\s*(git\s+(status|log|diff|show|branch|rev-parse|worktree\s+list|remote|config\s+--get)|ls|cat|head|tail|wc|rg|grep|find|pwd|echo|which|tree|file|stat|openspec\s+(list|show|status|validate|instructions)|work-graph|go\s+(env|version|list)|node\s+--version|date)\b`)

func gateVerdict(in hookInput) (bool, string) {
	if ok, msg := numberingVerdict(in); !ok {
		return false, msg
	}
	if in.AgentID != "" || in.TranscriptPath == "" {
		return true, ""
	}
	if in.ToolName == "Bash" {
		cmd := str(in.ToolInput, "command")
		if readOnly.MatchString(cmd) && !strings.ContainsAny(cmd, ">;&|`$") {
			return true, ""
		}
	}
	plan := latestPlan(in.TranscriptPath)
	if plan == "" {
		return true, ""
	}
	if p := firstOf(in.ToolInput, "file_path", "notebook_path"); p != "" && samePlan(planKey(plan), p) {
		return true, ""
	}
	pf, ok := readPlan(plan)
	if !ok || len(pf.Steps) == 0 {
		return true, ""
	}
	open := false
	for _, s := range pf.Steps {
		open = open || !s.Checked
	}
	if !open {
		return true, ""
	}
	w := &walker{letter: "M", plan: planKey(plan), step: "", calls: map[string]*gAction{}, marks: true, cwd: in.Cwd, steps: pf.Steps}
	at := map[string]int{}
	lastMark, lastCheck, n := -1, -1, 0
	checked := ""
	stop := false
	seen := false
	eachLine(in.TranscriptPath, planStart(in.TranscriptPath, plan), func(_ int64, line []byte) {
		if stop {
			return
		}
		var r record
		if json.Unmarshal(line, &r) != nil || r.Message == nil {
			return
		}
		switch r.Type {
		case "assistant":
			for _, b := range r.Message.blocks() {
				n++
				switch b.Type {
				case "text":
					if len(markers(b.Text, pf.Steps)) > 0 {
						lastMark = n
					}
				case "tool_use":
					if in.ToolUseID != "" && b.ID == in.ToolUseID {
						stop = true
						seen = true
						return
					}
					before := len(w.checks)
					w.toolUse(b, 0)
					at[b.ID] = n
					for _, c := range w.checks[before:] {
						if c.On {
							lastCheck = n
							checked = c.Step
						}
					}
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
				if b.Type == "tool_result" && b.IsError {
					before := len(w.checks)
					w.toolResult(b, 0, nil)
					if len(w.checks) < before && len(w.checks) == 0 {
						lastCheck = -1
					}
				}
			}
		}
	})
	final := map[string]bool{}
	for _, c := range w.checks {
		final[c.Step] = c.On
	}
	for _, s := range pf.Steps {
		if !s.Checked || final[s.ID] {
			continue
		}
		if src := tickSource(w.cmds, s.ID, true); src != nil && at[src.tid] > lastCheck {
			lastCheck = at[src.tid]
			checked = s.ID
		}
	}
	if lastMark > lastCheck || (in.ToolUseID != "" && !seen) {
		return true, ""
	}
	line := "\"Step N: <title>\""
	if pf.Kind == "openspec" {
		line = "\"Step 1.2: <title>\" or \"Working on task 3/7: 1.2 <title>\""
	}
	if lastMark < 0 {
		return false, fmt.Sprintf("Work Graph: plan %q is active and no step line was written. Write one line %s for the step you work on now (or \"Off plan: <reason>\"), then do this again.", pf.Name, line)
	}
	return false, fmt.Sprintf("Work Graph: step %s was checked and no step line follows. Write one line %s for the next step (or \"Off plan: <reason>\"), then do this again.", checked, line)
}

func runGate() {
	raw, err := io.ReadAll(os.Stdin)
	if err != nil {
		os.Exit(0)
	}
	var in hookInput
	if json.Unmarshal(raw, &in) != nil {
		os.Exit(0)
	}
	ok, msg := gateVerdict(in)
	if ok {
		os.Exit(0)
	}
	fmt.Fprintln(os.Stderr, msg)
	os.Exit(2)
}
