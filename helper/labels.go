package main

import (
	"path/filepath"
	"strings"
)

var internalTools = map[string]bool{
	"SubagentHandback": true, "ToolSearch": true, "TaskCreate": true, "TaskUpdate": true,
	"TaskGet": true, "TaskList": true, "TodoWrite": true,
}

var fileTools = map[string]string{
	"Read": "read", "Edit": "edit", "MultiEdit": "edit", "Write": "write", "NotebookEdit": "edit",
}

func str(m map[string]any, key string) string {
	if v, ok := m[key].(string); ok {
		return v
	}
	return ""
}

func firstOf(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if v := str(m, k); v != "" {
			return v
		}
	}
	return ""
}

func short(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		s = string(r[:n-1]) + "…"
	}
	return strings.ReplaceAll(s, "\n", " ")
}

func label(name string, input map[string]any) (string, string) {
	if name == "Bash" {
		return "bash · " + short(firstOf(input, "description", "command"), 60), "bash"
	}
	if act, ok := fileTools[name]; ok {
		return strings.ToLower(name) + " · " + filepath.Base(firstOf(input, "file_path", "notebook_path")), act
	}
	switch name {
	case "Grep", "Glob":
		return "search · " + short(str(input, "pattern"), 50), "search"
	case "WebFetch", "WebSearch":
		return "web · " + short(firstOf(input, "url", "query"), 50), "web"
	case "Skill":
		return "skill · " + str(input, "skill"), "skill"
	}
	if strings.HasPrefix(name, "mcp__") {
		parts := strings.Split(name, "__")
		server, tool := "mcp", name
		if len(parts) > 1 {
			server = parts[1]
		}
		if len(parts) > 2 {
			tool = parts[len(parts)-1]
		}
		return server + " · " + tool, "mcp"
	}
	return name, "tool"
}

func clip(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		return string(r[:n])
	}
	return s
}
