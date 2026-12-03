package main

import (
	"bufio"
	"encoding/json"
	"io"
	"os"
	"strings"
	"time"
)

type block struct {
	Type      string         `json:"type"`
	Name      string         `json:"name"`
	ID        string         `json:"id"`
	Input     map[string]any `json:"input"`
	ToolUseID string         `json:"tool_use_id"`
	IsError   bool           `json:"is_error"`
	Text      string         `json:"text"`
}

type message struct {
	Content    json.RawMessage `json:"content"`
	StopReason *string         `json:"stop_reason"`
	Usage      map[string]any  `json:"usage"`
}

type record struct {
	Type             string          `json:"type"`
	IsSidechain      bool            `json:"isSidechain"`
	IsMeta           bool            `json:"isMeta"`
	IsCompactSummary bool            `json:"isCompactSummary"`
	Timestamp        string          `json:"timestamp"`
	Origin           *origin         `json:"origin"`
	Message          *message        `json:"message"`
	ToolUseResult    json.RawMessage `json:"toolUseResult"`
}

type origin struct {
	Kind string `json:"kind"`
}

func (m *message) text() (string, bool) {
	if m == nil || len(m.Content) == 0 || m.Content[0] != '"' {
		return "", false
	}
	var s string
	if json.Unmarshal(m.Content, &s) != nil {
		return "", false
	}
	return s, true
}

func (m *message) blocks() []block {
	if m == nil || len(m.Content) == 0 || m.Content[0] != '[' {
		return nil
	}
	var bs []block
	if json.Unmarshal(m.Content, &bs) != nil {
		return nil
	}
	return bs
}

func millis(ts string) *int64 {
	if ts == "" {
		return nil
	}
	t, err := time.Parse(time.RFC3339Nano, ts)
	if err != nil {
		return nil
	}
	v := t.UnixMilli()
	return &v
}

func isPrompt(r record) bool {
	if r.Type != "user" || r.IsSidechain || r.IsMeta || r.IsCompactSummary {
		return false
	}
	if r.Origin != nil && r.Origin.Kind != "" {
		return r.Origin.Kind == "human"
	}
	if s, ok := r.Message.text(); ok {
		return !strings.HasPrefix(strings.TrimSpace(s), "<")
	}
	hasText, hasResult := false, false
	for _, b := range r.Message.blocks() {
		hasText = hasText || b.Type == "text"
		hasResult = hasResult || b.Type == "tool_result"
	}
	return hasText && !hasResult
}

func eachLine(path string, offset int64, fn func(pos int64, line []byte)) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	if _, err := f.Seek(offset, io.SeekStart); err != nil {
		return err
	}
	reader := bufio.NewReaderSize(f, 1<<20)
	pos := offset
	for {
		line, err := reader.ReadBytes('\n')
		if len(line) > 0 {
			fn(pos, line)
			pos += int64(len(line))
		}
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

const maxScan = 32 << 20

var (
	userMark    = []byte(`"type":"user"`)
	humanMark   = []byte(`"human"`)
	contentMark = []byte(`"content":"`)
)

type turnCache struct {
	Offset int64 `json:"offset"`
	Size   int64 `json:"size"`
}

func promptAt(line []byte) bool {
	var r record
	return json.Unmarshal(line, &r) == nil && isPrompt(r)
}

func firstLine(path string, offset int64) []byte {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	if _, err := f.Seek(offset, io.SeekStart); err != nil {
		return nil
	}
	line, _ := bufio.NewReaderSize(f, 1<<20).ReadBytes('\n')
	return line
}
