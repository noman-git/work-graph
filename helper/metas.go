package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

type agentMeta struct {
	Description  string `json:"description"`
	AgentType    string `json:"agentType"`
	ToolUseID    string `json:"toolUseId"`
	Finished     bool   `json:"finished"`
	RequestShape string `json:"requestShape"`
	Model        string `json:"model"`
	file         string
}

func readMetas(transcript, id string) map[string]agentMeta {
	out := map[string]agentMeta{}
	matches, _ := filepath.Glob(filepath.Join(filepath.Dir(transcript), id, "subagents", "*.meta.json"))
	for _, m := range matches {
		raw, err := os.ReadFile(m)
		if err != nil {
			continue
		}
		var meta agentMeta
		if json.Unmarshal(raw, &meta) != nil || meta.ToolUseID == "" {
			continue
		}
		meta.file = strings.TrimSuffix(m, ".meta.json") + ".jsonl"
		out[meta.ToolUseID] = meta
	}
	return out
}
