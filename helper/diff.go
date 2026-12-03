package main

import (
	"bytes"
	"encoding/json"
	"strings"
)

type hunk struct {
	OldStart int      `json:"oldStart"`
	OldLines int      `json:"oldLines"`
	NewStart int      `json:"newStart"`
	NewLines int      `json:"newLines"`
	Lines    []string `json:"lines"`
}

type diffOut struct {
	State   string   `json:"state"`
	Tool    string   `json:"tool,omitempty"`
	Path    string   `json:"path,omitempty"`
	St      string   `json:"st,omitempty"`
	Add     int      `json:"add"`
	Del     int      `json:"del"`
	Hunks   []hunk   `json:"hunks,omitempty"`
	Out     []string `json:"out,omitempty"`
	More    int      `json:"more,omitempty"`
	Git     string   `json:"git,omitempty"`
	BaseRef string   `json:"baseRef,omitempty"`
}

type useResult struct {
	Type            string `json:"type"`
	Content         string `json:"content"`
	StructuredPatch []hunk `json:"structuredPatch"`
}

const maxOut = 4000

func runDiff(path, tid string) diffOut {
	var use *block
	var res *resultBlock
	var tur json.RawMessage
	needle := []byte(tid)
	eachLine(path, 0, func(_ int64, line []byte) {
		if res != nil || !bytes.Contains(line, needle) {
			return
		}
		var r struct {
			Type          string          `json:"type"`
			Message       *message        `json:"message"`
			ToolUseResult json.RawMessage `json:"toolUseResult"`
		}
		if json.Unmarshal(line, &r) != nil || r.Message == nil {
			return
		}
		switch r.Type {
		case "assistant":
			for _, b := range r.Message.blocks() {
				if b.Type == "tool_use" && b.ID == tid {
					bb := b
					use = &bb
				}
			}
		case "user":
			var rs []resultBlock
			if len(r.Message.Content) == 0 || r.Message.Content[0] != '[' || json.Unmarshal(r.Message.Content, &rs) != nil {
				return
			}
			for _, b := range rs {
				if b.Type == "tool_result" && b.ToolUseID == tid {
					bb := b
					res = &bb
					tur = r.ToolUseResult
				}
			}
		}
	})
	if use == nil {
		return diffOut{State: "not-found"}
	}
	d := diffOut{State: "ok", Tool: use.Name, Path: firstOf(use.Input, "file_path", "notebook_path"), St: "run"}
	if res != nil {
		d.St = "ok"
		if res.IsError {
			d.St = "fail"
		}
	}
	var ur useResult
	if len(tur) > 0 && tur[0] == '{' {
		json.Unmarshal(tur, &ur)
	}
	switch use.Name {
	case "Edit", "MultiEdit", "Write", "NotebookEdit":
		switch {
		case len(ur.StructuredPatch) > 0:
			d.Hunks = ur.StructuredPatch
		case use.Name == "Write":
			d.Hunks = addHunk(str(use.Input, "content"))
		case use.Name == "Edit":
			d.Hunks = pairHunk(str(use.Input, "old_string"), str(use.Input, "new_string"))
		case use.Name == "MultiEdit":
			if edits, ok := use.Input["edits"].([]any); ok {
				for _, e := range edits {
					if m, ok := e.(map[string]any); ok {
						d.Hunks = append(d.Hunks, pairHunk(str(m, "old_string"), str(m, "new_string"))...)
					}
				}
			}
		case use.Name == "NotebookEdit":
			d.Hunks = addHunk(str(use.Input, "new_source"))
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
		if d.St == "fail" && res != nil {
			d.Out = lines(resultText(res.Content))
		}
	default:
		if res != nil {
			d.Out = lines(resultText(res.Content))
		}
	}
	if len(d.Out) > maxOut {
		d.More = len(d.Out) - maxOut
		d.Out = d.Out[:maxOut]
	}
	return d
}

func addHunk(content string) []hunk {
	ls := lines(content)
	out := make([]string, len(ls))
	for i, l := range ls {
		out[i] = "+" + l
	}
	return []hunk{{OldStart: 0, OldLines: 0, NewStart: 1, NewLines: len(ls), Lines: out}}
}

func pairHunk(old, new string) []hunk {
	a, b := lines(old), lines(new)
	var out []string
	for _, l := range a {
		out = append(out, "-"+l)
	}
	for _, l := range b {
		out = append(out, "+"+l)
	}
	return []hunk{{OldLines: len(a), NewLines: len(b), Lines: out}}
}
