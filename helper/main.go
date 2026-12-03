package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

var version = "dev"

func main() {
	if len(os.Args) < 2 {
		usage()
	}
	switch os.Args[1] {
	case "version", "--version":
		fmt.Println(version)
	case "graph":
		if len(os.Args) < 3 {
			usage()
		}
		emit(runGraph(os.Args[2], baseFlags(os.Args[3:])))
	case "graph-file":
		if len(os.Args) < 4 {
			usage()
		}
		emit(buildGraph(os.Args[2], "", os.Args[3], baseFlags(os.Args[4:])))
	case "diff":
		if len(os.Args) < 4 {
			usage()
		}
		emit(runDiff(os.Args[2], os.Args[3]))
	case "filediff":
		if len(os.Args) < 4 {
			usage()
		}
		emit(runFileDiff(os.Args[2], os.Args[3], baseFlags(os.Args[4:])[""]))
	case "branches":
		if len(os.Args) < 3 {
			usage()
		}
		emit(runBranches(os.Args[2]))
	case "gate":
		runGate()
	case "steps":
		emit(runSteps(os.Args[2:]))
	case "setup":
		os.Exit(runSetup(os.Args[2:]))
	default:
		usage()
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: work-graph graph <terminal> [--base <root>=<ref>]... | graph-file <transcript> <cwd> [--base <root>=<ref>]... | diff <transcript> <tool use id> | filediff <cwd> <path> [--base <ref>] | branches <cwd> | gate | steps <session id>... | setup [--dry-run] [--undo] | version")
	os.Exit(2)
}

func baseFlags(args []string) map[string]string {
	bases := map[string]string{}
	for i := 0; i+1 < len(args); i++ {
		if args[i] != "--base" {
			continue
		}
		i++
		if root, ref, ok := strings.Cut(args[i], "="); ok {
			bases[root] = ref
		} else {
			bases[""] = args[i]
		}
	}
	return bases
}

func emit(v any) {
	out, err := json.Marshal(v)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	os.Stdout.Write(out)
}
