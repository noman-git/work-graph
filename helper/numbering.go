package main

import (
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
)

var groupLine = regexp.MustCompile(`^#{2,3}\s+\**(\d+)\.?\**\s`)

func isPlanPath(p string) bool {
	return (strings.Contains(p, "/.plans/") && strings.HasSuffix(p, ".md")) || (strings.Contains(p, "/openspec/changes/") && strings.HasSuffix(p, "/tasks.md"))
}

func planAfter(in hookInput, path string) (string, string) {
	raw, _ := os.ReadFile(path)
	before := string(raw)
	switch in.ToolName {
	case "Write":
		return before, str(in.ToolInput, "content")
	case "Edit":
		all, _ := in.ToolInput["replace_all"].(bool)
		return before, applyEdit(before, str(in.ToolInput, "old_string"), str(in.ToolInput, "new_string"), all)
	case "MultiEdit":
		after := before
		if edits, ok := in.ToolInput["edits"].([]any); ok {
			for _, e := range edits {
				if m, ok := e.(map[string]any); ok {
					all, _ := m["replace_all"].(bool)
					after = applyEdit(after, str(m, "old_string"), str(m, "new_string"), all)
				}
			}
		}
		return before, after
	}
	return before, before
}

func numberingVerdict(in hookInput) (bool, string) {
	path := firstOf(in.ToolInput, "file_path")
	if path == "" || !isPlanPath(path) {
		return true, ""
	}
	before, after := planAfter(in, path)
	if sameSteps(stepsOf(before), stepsOf(after)) {
		return true, ""
	}
	openspec := strings.HasSuffix(path, "/tasks.md")
	found, want := numbering(after, openspec)
	if strings.Join(found, ",") == strings.Join(want, ",") {
		return true, ""
	}
	if openspec {
		return false, fmt.Sprintf("Work Graph: tasks must be numbered N.1, N.2, … under \"## N.\" groups numbered 1, 2, 3 in order. Found %s; renumber them as %s. Put a new task where it belongs and renumber the tasks after it.", strings.Join(found, ", "), strings.Join(want, ", "))
	}
	return false, fmt.Sprintf("Work Graph: plan steps must be numbered 1 to n in order, with no sub-steps. Found %s; renumber them as %s. Put a new step where it belongs and renumber the steps after it.", strings.Join(found, ", "), strings.Join(want, ", "))
}

func numbering(text string, openspec bool) ([]string, []string) {
	var found, want []string
	group, task, groups := 0, 0, 0
	for line := range strings.SplitSeq(text, "\n") {
		if openspec {
			if g := groupLine.FindStringSubmatch(line); g != nil {
				groups++
				group, task = groups, 0
				found = append(found, "## "+g[1])
				want = append(want, "## "+strconv.Itoa(group))
				continue
			}
		}
		m := stepLine.FindStringSubmatch(line)
		if m == nil || strings.Trim(m[3], "*_ ") == "" {
			continue
		}
		found = append(found, m[2])
		if !openspec {
			want = append(want, strconv.Itoa(len(want)+1))
			continue
		}
		if groups == 0 {
			groups, group = 1, 1
		}
		task++
		want = append(want, strconv.Itoa(group)+"."+strconv.Itoa(task))
	}
	return found, want
}
