package main

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"time"
)

const walkVersion = 2

const fpLen = 64 << 10

type cAction struct {
	gAction
	Ord int `json:"ord"`
}

type cSub struct {
	gAgent
	ParentTid string `json:"parentTid"`
	First     int64  `json:"first"`
	Ord       int    `json:"ord"`
}

type cBack struct {
	gBack
	T    int64 `json:"t"`
	TRet int64 `json:"tRet"`
	Ord  int   `json:"ord"`
}

type cCheck struct {
	gCheck
	Tid string `json:"tid"`
	Ord int    `json:"ord"`
}

type cCmd struct {
	Tid  string `json:"tid"`
	Text string `json:"text"`
}

type walkState struct {
	Version int        `json:"version"`
	Key     string     `json:"key"`
	Offset  int64      `json:"offset"`
	Print   string     `json:"print"`
	Step    string     `json:"step"`
	Actions []cAction  `json:"actions"`
	Subs    []cSub     `json:"subs"`
	Backs   []cBack    `json:"backs"`
	Checks  []cCheck   `json:"checks"`
	Cmds    []cCmd     `json:"cmds"`
	Ver     []planStep `json:"ver"`
	VerOrd  int        `json:"verOrd"`
	BashOrd int        `json:"bashOrd"`
	StepOrd int        `json:"stepOrd"`
	N       int        `json:"n"`
}

var walkRoot string

func walkDir() string {
	if walkRoot != "" {
		return walkRoot
	}
	return filepath.Join(home(), ".cache", "work-graph", "walk")
}

func (w *walker) cacheKey(path string, start int64) string {
	type stepKey struct {
		ID    string `json:"id"`
		Title string `json:"title"`
	}
	var steps []stepKey
	for _, s := range w.steps {
		steps = append(steps, stepKey{s.ID, s.Title})
	}
	raw, _ := json.Marshal(map[string]any{
		"v": walkVersion, "file": path, "start": start, "letter": w.letter, "plan": w.plan,
		"step": w.step, "marks": w.marks, "cwd": w.cwd, "steps": steps,
	})
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func fingerprint(path string, offset int64) string {
	if offset <= 0 {
		return ""
	}
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	h := sha256.New()
	head := make([]byte, min(offset, fpLen))
	if _, err := f.ReadAt(head, 0); err != nil {
		return ""
	}
	h.Write(head)
	from := max(offset-fpLen, int64(len(head)))
	tail := make([]byte, offset-from)
	if _, err := f.ReadAt(tail, from); err != nil {
		return ""
	}
	h.Write(tail)
	return hex.EncodeToString(h.Sum(nil))
}

func loadWalk(key, path string, start int64) *walkState {
	raw, err := os.ReadFile(filepath.Join(walkDir(), key+".json"))
	if err != nil {
		return nil
	}
	var st walkState
	if json.Unmarshal(raw, &st) != nil || st.Version != walkVersion || st.Key != key || st.Offset < start {
		return nil
	}
	info, err := os.Stat(path)
	if err != nil || info.Size() < st.Offset || fingerprint(path, st.Offset) != st.Print {
		return nil
	}
	return &st
}

func saveWalk(st *walkState) {
	dir := walkDir()
	if os.MkdirAll(dir, 0o755) != nil {
		return
	}
	raw, err := json.Marshal(st)
	if err != nil {
		return
	}
	tmp, err := os.CreateTemp(dir, st.Key+".*.tmp")
	if err != nil {
		return
	}
	_, werr := tmp.Write(raw)
	cerr := tmp.Close()
	if werr != nil || cerr != nil || os.Rename(tmp.Name(), filepath.Join(dir, st.Key+".json")) != nil {
		os.Remove(tmp.Name())
		return
	}
	pruneWalks(dir)
}

func pruneWalks(dir string) {
	files, _ := filepath.Glob(filepath.Join(dir, "*"))
	cutoff := time.Now().Add(-14 * 24 * time.Hour)
	for _, f := range files {
		if info, err := os.Stat(f); err == nil && info.ModTime().Before(cutoff) {
			os.Remove(f)
		}
	}
}

func (w *walker) restore(st *walkState) {
	w.step = st.Step
	w.actions = nil
	w.calls = map[string]*gAction{}
	for _, c := range st.Actions {
		a := c.gAction
		a.ord = c.Ord
		w.actions = append(w.actions, &a)
		w.calls[a.Tid] = &a
	}
	w.subs = nil
	for _, c := range st.Subs {
		s := c.gAgent
		s.parentTid, s.first, s.ord = c.ParentTid, c.First, c.Ord
		w.subs = append(w.subs, &s)
	}
	w.backs = nil
	for _, c := range st.Backs {
		b := c.gBack
		b.t, b.tRet, b.ord = c.T, c.TRet, c.Ord
		w.backs = append(w.backs, &b)
	}
	w.checks = nil
	for _, c := range st.Checks {
		k := c.gCheck
		k.tid, k.ord = c.Tid, c.Ord
		w.checks = append(w.checks, &k)
	}
	w.cmds = nil
	for _, c := range st.Cmds {
		w.cmds = append(w.cmds, planCmd{tid: c.Tid, text: c.Text})
	}
	w.ver, w.verOrd, w.bashOrd, w.stepOrd, w.n = st.Ver, st.VerOrd, st.BashOrd, st.StepOrd, st.N
}

func (w *walker) snapshot(key, path string, offset int64) *walkState {
	st := &walkState{Version: walkVersion, Key: key, Offset: offset, Print: fingerprint(path, offset), Step: w.step,
		Ver: w.ver, VerOrd: w.verOrd, BashOrd: w.bashOrd, StepOrd: w.stepOrd, N: w.n}
	for _, a := range w.actions {
		st.Actions = append(st.Actions, cAction{gAction: *a, Ord: a.ord})
	}
	for _, s := range w.subs {
		st.Subs = append(st.Subs, cSub{gAgent: *s, ParentTid: s.parentTid, First: s.first, Ord: s.ord})
	}
	for _, b := range w.backs {
		st.Backs = append(st.Backs, cBack{gBack: *b, T: b.t, TRet: b.tRet, Ord: b.ord})
	}
	for _, c := range w.checks {
		st.Checks = append(st.Checks, cCheck{gCheck: *c, Tid: c.tid, Ord: c.ord})
	}
	for _, c := range w.cmds {
		st.Cmds = append(st.Cmds, cCmd{Tid: c.tid, Text: c.text})
	}
	return st
}

func (w *walker) walkCached(path string, start int64) {
	key := w.cacheKey(path, start)
	from := start
	if st := loadWalk(key, path, start); st != nil {
		w.restore(st)
		from = st.Offset
	}
	end := eachFullLine(path, from, func(line []byte) { w.line(line) })
	if end > from {
		saveWalk(w.snapshot(key, path, end))
	}
}

func eachFullLine(path string, offset int64, fn func(line []byte)) int64 {
	f, err := os.Open(path)
	if err != nil {
		return offset
	}
	defer f.Close()
	if _, err := f.Seek(offset, io.SeekStart); err != nil {
		return offset
	}
	reader := bufio.NewReaderSize(f, 1<<20)
	pos := offset
	for {
		line, err := reader.ReadBytes('\n')
		if err != nil {
			return pos
		}
		fn(line)
		pos += int64(len(line))
	}
}

type startState struct {
	Version int    `json:"version"`
	Found   bool   `json:"found"`
	Offset  int64  `json:"offset"`
	Scanned int64  `json:"scanned"`
	Print   string `json:"print"`
}

func startKey(transcript, plan string) string {
	sum := sha256.Sum256([]byte(transcript + "\n" + plan))
	return "start-" + hex.EncodeToString(sum[:])
}

func planStart(transcript, plan string) int64 {
	key := startKey(transcript, plan)
	path := filepath.Join(walkDir(), key+".json")
	var st startState
	if raw, err := os.ReadFile(path); err != nil || json.Unmarshal(raw, &st) != nil || st.Version != walkVersion {
		st = startState{Version: walkVersion}
	}
	info, err := os.Stat(transcript)
	if err != nil {
		return 0
	}
	if st.Scanned > info.Size() || fingerprint(transcript, st.Scanned) != st.Print {
		st = startState{Version: walkVersion}
	}
	if st.Found {
		return st.Offset
	}
	needle := []byte(`"file_path":"` + plan + `"`)
	found, at, scanned := scanFor(transcript, st.Scanned, needle)
	if found {
		st.Found, st.Offset = true, at
	}
	if scanned != st.Scanned || found {
		st.Scanned, st.Print = scanned, fingerprint(transcript, scanned)
		if raw, err := json.Marshal(st); err == nil && os.MkdirAll(walkDir(), 0o755) == nil {
			tmp := path + ".tmp"
			if os.WriteFile(tmp, raw, 0o644) == nil {
				os.Rename(tmp, path)
			}
		}
	}
	if !found {
		return 0
	}
	return at
}

func scanFor(path string, from int64, needle []byte) (bool, int64, int64) {
	f, err := os.Open(path)
	if err != nil {
		return false, 0, from
	}
	defer f.Close()
	if _, err := f.Seek(from, io.SeekStart); err != nil {
		return false, 0, from
	}
	reader := bufio.NewReaderSize(f, 1<<20)
	lineStart, pos := from, from
	var carry []byte
	for {
		chunk, err := reader.ReadSlice('\n')
		if bytes.Contains(chunk, needle) || (len(carry) > 0 && bytes.Contains(append(carry, chunk[:min(len(chunk), len(needle)-1)]...), needle)) {
			return true, lineStart, lineStart
		}
		pos += int64(len(chunk))
		switch err {
		case nil:
			lineStart, carry = pos, nil
		case bufio.ErrBufferFull:
			carry = append([]byte{}, chunk[max(len(chunk)-len(needle)+1, 0):]...)
		default:
			return false, 0, lineStart
		}
	}
}
