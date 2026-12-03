package main

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"time"
)

type foreground struct {
	Pid  int      `json:"pid"`
	Argv []string `json:"argv"`
}

type claudeSession struct {
	ID  string `json:"sessionId"`
	Cwd string `json:"cwd"`
}

func home() string {
	h, _ := os.UserHomeDir()
	return h
}

func hcPath() string {
	if p, err := exec.LookPath("hc"); err == nil {
		return p
	}
	if runtime.GOOS == "windows" {
		return filepath.Join(home(), ".local", "bin", "hc.exe")
	}
	return filepath.Join(home(), ".local", "bin", "hc")
}

func foregroundOf(address string) (foreground, bool) {
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, hcPath(), "get", address, "--json").Output()
	if err != nil {
		return foreground{}, false
	}
	var r struct {
		Foreground *foreground `json:"foreground"`
	}
	if json.Unmarshal(out, &r) != nil || r.Foreground == nil || r.Foreground.Pid == 0 {
		return foreground{}, false
	}
	return *r.Foreground, true
}

func sessionOf(pid int) (claudeSession, bool) {
	raw, err := os.ReadFile(filepath.Join(home(), ".claude", "sessions", strconv.Itoa(pid)+".json"))
	if err != nil {
		return claudeSession{}, false
	}
	var s claudeSession
	if json.Unmarshal(raw, &s) != nil || s.ID == "" {
		return claudeSession{}, false
	}
	return s, true
}

func transcriptOf(id string) (string, bool) {
	matches, _ := filepath.Glob(filepath.Join(home(), ".claude", "projects", "*", id+".jsonl"))
	if len(matches) == 0 {
		return "", false
	}
	return matches[0], true
}
