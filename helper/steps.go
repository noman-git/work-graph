package main

import (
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
		w := &walker{letter: "M", plan: planKey(plan), step: "0", calls: map[string]*gAction{}, marks: true, cwd: sessionCwd(path), steps: pf.Steps}
		w.walk(path, planStart(path, plan))
		w.settle(pf.Steps)
		info.Step = w.step
		for _, s := range pf.Steps {
			if s.ID == info.Step {
				info.Title = s.Title
			}
		}
		out[id] = info
	}
	return out
}
