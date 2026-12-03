package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

const (
	rulesBegin = "<!-- work-graph -->"
	rulesEnd   = "<!-- /work-graph -->"
	rulesTitle = "## Plan-driven work (Work Graph)"
	gateMatch  = "Edit|MultiEdit|Write|NotebookEdit|Bash|Agent"
)

var gateCommand = regexp.MustCompile(`work-graph(\.exe)?"?\s+gate\b`)

type setupOpts struct {
	home, from, bin string
	dryRun, undo    bool
	out             io.Writer
}

func runSetup(args []string) int {
	o := setupOpts{out: os.Stdout}
	o.home, _ = os.UserHomeDir()
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--dry-run":
			o.dryRun = true
		case "--undo":
			o.undo = true
		case "--home", "--from", "--bin":
			if i+1 >= len(args) {
				fmt.Fprintf(os.Stderr, "%s needs a value\n", args[i])
				return 2
			}
			v := args[i+1]
			i++
			switch args[i-1] {
			case "--home":
				o.home = v
			case "--from":
				o.from = v
			case "--bin":
				o.bin = v
			}
		default:
			fmt.Fprintln(os.Stderr, "usage: work-graph setup [--dry-run] [--undo] [--from <folder with plan-workflow.md>] [--bin <path to work-graph>]")
			return 2
		}
	}
	if o.from == "" {
		o.from = filepath.Join(o.home, ".local", "share", "work-graph", "claude")
	}
	if o.bin == "" {
		if exe, err := os.Executable(); err == nil {
			if real, err := filepath.EvalSymlinks(exe); err == nil {
				exe = real
			}
			o.bin = exe
		}
	}
	if err := setup(o); err != nil {
		fmt.Fprintln(os.Stderr, "work-graph setup:", err)
		return 1
	}
	return 0
}

func setup(o setupOpts) error {
	claude := filepath.Join(o.home, ".claude")
	if o.dryRun {
		fmt.Fprintln(o.out, "Dry run: nothing is written.")
	}
	if err := setupRules(o, filepath.Join(claude, "CLAUDE.md")); err != nil {
		return err
	}
	if err := setupHook(o, filepath.Join(claude, "settings.json")); err != nil {
		return err
	}
	return setupPlanCommand(o, filepath.Join(claude, "commands", "plan.md"))
}

func writeFile(o setupOpts, path string, data []byte) error {
	if o.dryRun {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

func removeFile(o setupOpts, path string) error {
	if o.dryRun {
		return nil
	}
	return os.Remove(path)
}

func readOptional(path string) (string, bool, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return "", false, nil
	}
	return string(b), err == nil, err
}

func setupRules(o setupOpts, path string) error {
	text, exists, err := readOptional(path)
	if err != nil {
		return err
	}
	start := strings.Index(text, rulesBegin)
	end := strings.Index(text, rulesEnd)
	marked := start >= 0 && end > start
	if o.undo {
		if !marked {
			fmt.Fprintln(o.out, "CLAUDE.md: no Work Graph rules to remove")
			return nil
		}
		before, after := text[:start], text[end+len(rulesEnd):]
		after = strings.TrimPrefix(after, "\n")
		if strings.HasSuffix(before, "\n\n") && (after == "" || strings.HasPrefix(after, "\n")) {
			before = before[:len(before)-1]
		}
		rest := before + after
		fmt.Fprintln(o.out, "CLAUDE.md: removed the Work Graph rules")
		if rest == "" {
			return removeFile(o, path)
		}
		return writeFile(o, path, []byte(rest))
	}
	src, err := os.ReadFile(filepath.Join(o.from, "plan-workflow.md"))
	if err != nil {
		return fmt.Errorf("the plan rules are not at %s: %w", o.from, err)
	}
	block := rulesBegin + "\n" + strings.TrimRight(string(src), "\n") + "\n" + rulesEnd
	if marked {
		next := text[:start] + block + text[end+len(rulesEnd):]
		if next == text {
			fmt.Fprintln(o.out, "CLAUDE.md: the Work Graph rules are up to date")
			return nil
		}
		fmt.Fprintln(o.out, "CLAUDE.md: updated the Work Graph rules")
		return writeFile(o, path, []byte(next))
	}
	if strings.Contains(text, rulesTitle) {
		fmt.Fprintln(o.out, "CLAUDE.md: already has plan rules, skipped")
		return nil
	}
	base := text
	if base != "" && !strings.HasSuffix(base, "\n") {
		base += "\n"
	}
	if base != "" {
		base += "\n"
	}
	if exists {
		fmt.Fprintln(o.out, "CLAUDE.md: added the Work Graph rules at the end")
	} else {
		fmt.Fprintln(o.out, "CLAUDE.md: created it with the Work Graph rules")
	}
	return writeFile(o, path, []byte(base+block+"\n"))
}

func setupHook(o setupOpts, path string) error {
	text, exists, err := readOptional(path)
	if err != nil {
		return err
	}
	root := &jnode{kind: '{'}
	if exists && strings.TrimSpace(text) != "" {
		root, err = parseJSON([]byte(text))
		if err != nil {
			return fmt.Errorf("%s is not valid JSON: %w", path, err)
		}
		if root.kind != '{' {
			return fmt.Errorf("%s is not a JSON object", path)
		}
	}
	hooks := root.get("hooks")
	var pre *jnode
	if hooks != nil && hooks.kind == '{' {
		pre = hooks.get("PreToolUse")
	}
	found := false
	if pre != nil && pre.kind == '[' {
		for _, entry := range pre.items {
			if inner := entry.get("hooks"); inner != nil && inner.kind == '[' {
				for _, h := range inner.items {
					if c := h.get("command"); c != nil && gateCommand.MatchString(c.str()) {
						found = true
					}
				}
			}
		}
	}
	if o.undo {
		if !found {
			fmt.Fprintln(o.out, "settings.json: no gate hook to remove")
			return nil
		}
		var keep []*jnode
		for _, entry := range pre.items {
			inner := entry.get("hooks")
			if inner != nil && inner.kind == '[' {
				var left []*jnode
				for _, h := range inner.items {
					if c := h.get("command"); c == nil || !gateCommand.MatchString(c.str()) {
						left = append(left, h)
					}
				}
				if len(left) == 0 {
					continue
				}
				inner.items = left
			}
			keep = append(keep, entry)
		}
		pre.items = keep
		if len(pre.items) == 0 {
			hooks.del("PreToolUse")
		}
		if len(hooks.keys) == 0 {
			root.del("hooks")
		}
		fmt.Fprintln(o.out, "settings.json: removed the gate hook")
		if bak, ok, _ := readOptional(path + ".bak"); ok {
			if br, err := parseJSON([]byte(bak)); err == nil && render(br) == render(root) {
				if o.dryRun {
					return nil
				}
				if err := os.WriteFile(path, []byte(bak), 0o644); err != nil {
					return err
				}
				return os.Remove(path + ".bak")
			}
		}
		if len(root.keys) == 0 {
			return removeFile(o, path)
		}
		return writeSettings(o, path, text, root)
	}
	if found {
		fmt.Fprintln(o.out, "settings.json: the gate hook is already there")
		return nil
	}
	if o.bin == "" {
		return errors.New("cannot tell where the work-graph helper is; pass --bin")
	}
	cmd := filepath.ToSlash(o.bin)
	if strings.ContainsAny(cmd, " \t") {
		cmd = `"` + cmd + `"`
	}
	entry := &jnode{kind: '{'}
	entry.set("matcher", jstring(gateMatch))
	h := &jnode{kind: '{'}
	h.set("type", jstring("command"))
	h.set("command", jstring(cmd+" gate"))
	h.set("timeout", &jnode{kind: 'n', raw: "5"})
	entry.set("hooks", &jnode{kind: '[', items: []*jnode{h}})
	if hooks == nil || hooks.kind != '{' {
		hooks = &jnode{kind: '{'}
		root.set("hooks", hooks)
	}
	if pre == nil || pre.kind != '[' {
		pre = &jnode{kind: '['}
		hooks.set("PreToolUse", pre)
	}
	pre.items = append(pre.items, entry)
	fmt.Fprintf(o.out, "settings.json: added the gate hook (%s gate)\n", cmd)
	return writeSettings(o, path, text, root)
}

func writeSettings(o setupOpts, path, old string, root *jnode) error {
	if old != "" && !o.dryRun {
		if err := os.WriteFile(path+".bak", []byte(old), 0o644); err != nil {
			return err
		}
	}
	return writeFile(o, path, []byte(render(root)))
}

func render(n *jnode) string {
	var b bytes.Buffer
	n.write(&b, "")
	b.WriteByte('\n')
	return b.String()
}

func setupPlanCommand(o setupOpts, path string) error {
	ours, err := os.ReadFile(filepath.Join(o.from, "commands", "plan.md"))
	if err != nil && !o.undo {
		return fmt.Errorf("the /plan command is not at %s: %w", o.from, err)
	}
	have, exists, err := readOptional(path)
	if err != nil {
		return err
	}
	if o.undo {
		if exists && ours != nil && have == string(ours) {
			fmt.Fprintln(o.out, "/plan: removed ~/.claude/commands/plan.md")
			return removeFile(o, path)
		}
		fmt.Fprintln(o.out, "/plan: left as it is")
		return nil
	}
	if !exists {
		fmt.Fprintln(o.out, "/plan: added ~/.claude/commands/plan.md")
		return writeFile(o, path, ours)
	}
	if have == string(ours) {
		fmt.Fprintln(o.out, "/plan: up to date")
		return nil
	}
	fmt.Fprintf(o.out, "/plan: ~/.claude/commands/plan.md is yours and was left as it is; ours is %s\n", filepath.Join(o.from, "commands", "plan.md"))
	return nil
}

type jnode struct {
	kind  byte
	raw   string
	keys  []string
	vals  []*jnode
	items []*jnode
}

func jstring(s string) *jnode {
	b, _ := json.Marshal(s)
	return &jnode{kind: 's', raw: string(b)}
}

func (n *jnode) str() string {
	if n.kind != 's' {
		return ""
	}
	var s string
	json.Unmarshal([]byte(n.raw), &s)
	return s
}

func (n *jnode) get(k string) *jnode {
	if n == nil || n.kind != '{' {
		return nil
	}
	for i, key := range n.keys {
		if key == k {
			return n.vals[i]
		}
	}
	return nil
}

func (n *jnode) set(k string, v *jnode) {
	for i, key := range n.keys {
		if key == k {
			n.vals[i] = v
			return
		}
	}
	n.keys = append(n.keys, k)
	n.vals = append(n.vals, v)
}

func (n *jnode) del(k string) {
	for i, key := range n.keys {
		if key == k {
			n.keys = append(n.keys[:i], n.keys[i+1:]...)
			n.vals = append(n.vals[:i], n.vals[i+1:]...)
			return
		}
	}
}

func parseJSON(data []byte) (*jnode, error) {
	d := json.NewDecoder(bytes.NewReader(data))
	d.UseNumber()
	n, err := parseValue(d)
	if err != nil {
		return nil, err
	}
	if _, err := d.Token(); err != io.EOF {
		return nil, errors.New("extra data after the JSON value")
	}
	return n, nil
}

func parseValue(d *json.Decoder) (*jnode, error) {
	t, err := d.Token()
	if err != nil {
		return nil, err
	}
	switch v := t.(type) {
	case json.Delim:
		switch v {
		case '{':
			n := &jnode{kind: '{'}
			for d.More() {
				kt, err := d.Token()
				if err != nil {
					return nil, err
				}
				k, _ := kt.(string)
				val, err := parseValue(d)
				if err != nil {
					return nil, err
				}
				n.keys = append(n.keys, k)
				n.vals = append(n.vals, val)
			}
			_, err := d.Token()
			return n, err
		case '[':
			n := &jnode{kind: '['}
			for d.More() {
				val, err := parseValue(d)
				if err != nil {
					return nil, err
				}
				n.items = append(n.items, val)
			}
			_, err := d.Token()
			return n, err
		}
		return nil, fmt.Errorf("unexpected %v", v)
	case string:
		return jstring(v), nil
	case json.Number:
		return &jnode{kind: 'n', raw: v.String()}, nil
	case bool:
		if v {
			return &jnode{kind: 'b', raw: "true"}, nil
		}
		return &jnode{kind: 'b', raw: "false"}, nil
	case nil:
		return &jnode{kind: 'z', raw: "null"}, nil
	}
	return nil, fmt.Errorf("unexpected token %v", t)
}

func (n *jnode) write(b *bytes.Buffer, indent string) {
	switch n.kind {
	case '{':
		if len(n.keys) == 0 {
			b.WriteString("{}")
			return
		}
		b.WriteString("{\n")
		for i, k := range n.keys {
			b.WriteString(indent + "  ")
			kb, _ := json.Marshal(k)
			b.Write(kb)
			b.WriteString(": ")
			n.vals[i].write(b, indent+"  ")
			if i < len(n.keys)-1 {
				b.WriteByte(',')
			}
			b.WriteByte('\n')
		}
		b.WriteString(indent + "}")
	case '[':
		if len(n.items) == 0 {
			b.WriteString("[]")
			return
		}
		b.WriteString("[\n")
		for i, v := range n.items {
			b.WriteString(indent + "  ")
			v.write(b, indent+"  ")
			if i < len(n.items)-1 {
				b.WriteByte(',')
			}
			b.WriteByte('\n')
		}
		b.WriteString(indent + "]")
	case 's':
		var s string
		json.Unmarshal([]byte(n.raw), &s)
		var e bytes.Buffer
		enc := json.NewEncoder(&e)
		enc.SetEscapeHTML(false)
		enc.Encode(s)
		b.WriteString(strings.TrimRight(e.String(), "\n"))
	default:
		b.WriteString(n.raw)
	}
}
