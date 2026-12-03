package main

import (
	"bytes"
	"encoding/json"
	"regexp"
)

type stepInfo struct {
	Name  string `json:"name"`
	Step  string `json:"step"`
	Title string `json:"title"`
	Of    int    `json:"of"`
	Done  int    `json:"done"`
}

var sessionID = regexp.MustCompile(`^[\w-]+$`)

func runSteps(ids []string) map[string]*stepInfo {
	out := map[string]*stepInfo{}
	for _, id := range ids {
		if !sessionID.MatchString(id) {
			continue
		}
		path, ok := transcriptOf(id)
		if !ok {
			continue
		}
		data, _ := readTail(path, 16<<20)
		plan := lastPlanIn(data)
		if plan == "" {
			continue
		}
		pf, ok := readPlan(plan)
		if !ok || len(pf.Steps) == 0 {
			continue
		}
		info := &stepInfo{Name: pf.Name, Step: "0", Of: len(pf.Steps)}
		for _, s := range pf.Steps {
			if s.Checked {
				info.Done++
			}
		}
		for line := range bytes.SplitSeq(data, []byte("\n")) {
			if !bytes.Contains(line, []byte(`"assistant"`)) || !(bytes.Contains(line, []byte("tep ")) || bytes.Contains(line, []byte("ff plan")) || bytes.Contains(line, []byte("orking on task"))) {
				continue
			}
			var r record
			if json.Unmarshal(line, &r) != nil || r.Type != "assistant" || r.IsSidechain {
				continue
			}
			for _, b := range r.Message.blocks() {
				if b.Type != "text" {
					continue
				}
				for _, m := range markers(b.Text, pf.Steps) {
					if m.kind == "off" {
						info.Step = "0"
					} else {
						info.Step = m.step
					}
				}
			}
		}
		for _, s := range pf.Steps {
			if s.ID == info.Step {
				info.Title = s.Title
			}
		}
		out[id] = info
	}
	return out
}
