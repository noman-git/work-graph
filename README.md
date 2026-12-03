# Work Graph

A [Herdr](https://herdr.dev) mod that shows what a Claude Code session does against its plan.
It follows the Claude Code session in the focused terminal and shows the plan's steps, every
action of the session, its subagents and the other sessions on the same plan (worktrees too),
the full diff of each edit, the files the plan changed, and the git changes of the repo since a base branch.

<p align="center">
  <img src="docs/tour.gif" alt="A captioned tour of the Work Graph panel and wide tab: each click is marked, then the result is outlined" width="760">
</p>

## What it shows

- **Panel** (a side block, under 760 px wide):
  - a step bar
  - filters for agents and kinds of action
  - Fold chips (Reads, Subagents, Tests)
  - a route log of every action, grouped by step, with a track for each session and subagent
  - a sheet under the log for the clicked row
  - the plan itself, as formatted Markdown: click the plan name in the title bar
- **Sheets:**
  - a command's output
  - a subagent's actions
  - a file's diff, with three views: Git (against a base branch), This edit, and All agent edits
  - the Changes list: the files this plan's agents wrote (the count on the Changes button), or the git changes since a base branch
  - the plan file, with done steps and the current step tinted in their step colors; for an
    OpenSpec change, Tasks, Proposal and Design tabs
- **Wide tab** (⤢):
  - lanes, one per step, with time from left to right
  - the log and an inspector below the lanes
  - a Code view with file cards
- **Plan gate:** a Claude Code hook that stops edits and commands until Claude writes a step line
  for the step it works on.

Everything is read from local files: the Claude Code transcripts in `~/.claude/projects`, the
plan file and git. The mod and helper make no network calls and never write to your repo.

## Needs

- Herdr (the app, with `hc`, which ships with it)
- Claude Code
- git

Go is needed only to build the helper from source.

## Install

macOS and Linux:

```sh
curl -fsSL https://raw.githubusercontent.com/noman-git/work-graph/main/scripts/install.sh | sh
```

Windows (PowerShell, not tested yet):

```powershell
irm https://raw.githubusercontent.com/noman-git/work-graph/main/scripts/install.ps1 | iex
```

Or ask the agent running in Herdr:

```text
Read ~/.config/herdr-app/AGENTS.md, then add this mod: https://github.com/noman-git/work-graph
```

The script downloads the latest release for your system and checks it against the release's
`checksums.txt`. Then it:
- installs the helper to `~/.local/bin/work-graph` (`work-graph.exe` on Windows); set
  `WORK_GRAPH_BIN` to use another folder
- copies the mod to `~/.config/herdr-app/mods/work-graph`, or to `$HERDR_APP_HOME/mods/work-graph`
- runs `herdr-app check` on the mod
- adds the `/plan` command to `~/.claude/commands/` if you have none, and puts the plan rules in
  `~/.local/share/work-graph/claude/`
- prints the next steps (layout block, plan rules, gate hook). It does not edit your Claude
  settings, `CLAUDE.md` or layouts.

Run the same command again to update. `WORK_GRAPH_VERSION=0.1.0` installs one version.

To build from source (Go 1.24 or later):

```sh
git clone https://github.com/noman-git/work-graph
work-graph/scripts/install.sh --from-source
```

The mod finds the helper on your PATH, or in `~/.local/bin`, `~/go/bin`, `/opt/homebrew/bin` or
`/usr/local/bin`. The mod is copied, not linked, because Herdr does not reload a mod whose folder is
a symlink.

Then show the mod in one of these ways:
- **As a tab:** command palette, "Work Graph".
- **As a side panel:** add a block to your layout, for example as the last child of the row that
  holds your tabs:

  ```json
  { "id": "work-graph", "type": "block", "size": { "px": 420 }, "content": { "mod": "work-graph" } }
  ```

  The ⤢ button opens the wide tab and hides that panel; "⤡ Back to panel" or closing the tab
  shows it again.

The diff view uses JetBrains Mono NL (no ligatures), which is in `mods/work-graph/fonts` under the
SIL Open Font License. Herdr loads it from there.

## The plan workflow

Work Graph reads the plan that the session last read, edited or named in a command:
- `.plans/<name>.md` in the repo, or
- an OpenSpec change's `openspec/changes/<name>/tasks.md`. After `openspec archive`, Work Graph
  finds the file in `openspec/changes/archive/<date>-<name>/`.

A plan is a list of numbered checkbox lines:

```markdown
# Rate limit

- [ ] 1 Token bucket package
- [ ] 2 Middleware that returns 429
- [ ] 3 Retry-After header
```

Steps are numbered 1, 2, 3 with no gaps and no sub-steps. An OpenSpec change numbers its tasks 1.1,
1.2, 2.1 under `## 1.` and `## 2.` groups. To add a step, put it where it belongs and renumber the
steps after it. Work Graph follows the renumbering: each Edit, Write or Read of the plan in the
transcript shows a version of the plan, and Work Graph matches the steps of two versions by title
(by shared words when a title changed too). Step lines, back links and ticks written before the
renumbering then show under the steps' new numbers. A renumbering that the transcript does not
show (`sed`, another session) is found by comparing the last known version with the next one, or
with the file on disk.

Steps come from lines that Claude writes in its replies. Nothing is guessed:

- `Step 2: Middleware that returns 429`: the actions after this line belong to step 2.
- `Back to step 1: <reason>`: work goes back to an earlier step. It shows as a red link.
- `Off plan: <reason>`: the actions after this line are outside the plan.
- `Working on task 3/7: 1.2 Refill timer`: the line that OpenSpec's `/opsx:apply` writes. It counts
  as a step line. The task ID at the start is best; without it, Work Graph uses the task whose title
  matches, and then the 3rd task.

A box ticked in the plan file marks the step done. The tick can come from an Edit or from a Bash
command such as `sed -i`.

To make Claude work this way:
- Add `claude/plan-workflow.md` to your `~/.claude/CLAUDE.md` (or a repo's `CLAUDE.md`).
- Copy `claude/commands/plan.md` to `~/.claude/commands/`. `/plan <what>` then writes the plan and
  waits for your OK.
- Add `.plans/` to your global git ignore file.

### The gate hook

The gate makes the step lines hard to skip. Add this to `~/.claude/settings.json`:

```json
{
  "hooks": {
    "PreToolUse": [
      {
        "matcher": "Edit|MultiEdit|Write|NotebookEdit|Bash|Agent",
        "hooks": [{ "type": "command", "command": "$HOME/.local/bin/work-graph gate", "timeout": 5 }]
      }
    ]
  }
}
```

With an open plan, the gate stops a tool call (exit code 2, with the reason for Claude) until
a step line follows the last ticked box. It also stops an edit of a plan file that changes the
step list and leaves the numbers out of order; the message gives the numbers to use. Edits that
only tick or untick boxes always pass. It lets these through:
- subagent calls
- edits of the plan file
- read-only Bash commands
- sessions with no plan, and plans that are done

## Commands

For `keys.json` or `herdr-app do work-graph.<command>`:

| Command | What it does |
|---|---|
| `expand`, `collapse` | Open or close the wide tab |
| `close` | Close the sheet |
| `menu` | Open or close the Filter menu |
| `fold-reads`, `fold-subs`, `fold-tests` | Turn a Fold chip on or off |
| `step-<id>` | Show only step `<id>` (`step-` clears) |
| `who-<letter>` | Show only one agent (`who-` clears) |
| `kind-<id>` | Show only some kinds: `git`, `nongit`, `read`, `cmd`, `test` or `sub` (`kind-` clears) |
| `all` | Clear the agent filter |
| `changes` | Open or close the Changes sheet |
| `plan` | Open or close the Plan sheet |
| `plan-tasks`, `plan-proposal`, `plan-design` | Pick a tab of the Plan sheet (OpenSpec) |
| `firstfile`, `lastfile`, `lastdiff`, `lastcmd`, `lastsub` | Open a file, an edit, a command or a subagent run |
| `src-git`, `src-edit`, `src-edits` | Pick the view of an open file |
| `basemenu`, `base-<ref>` | Open the branch menu, or set the base of the first repo |
| `git`, `allfiles` | Git or This plan in Changes and Code |
| `only-files`, `only-all` | Files only, or all actions, in the wide log |
| `lanes`, `code` | Lanes or Code in the wide tab |

## The helper

`work-graph` is a small Go program, in `helper/`. The mod and the gate run these commands:

| Command | Output |
|---|---|
| `graph <terminal> [--base <root>=<ref>]...` | The graph of the Claude Code session in a Herdr terminal (JSON) |
| `graph-file <transcript> <cwd> [--base <root>=<ref>]...` | The same graph, from a transcript file |
| `diff <transcript> <tool use id>` | The hunks of one Edit or Write, or the output of one command |
| `filediff <cwd> <path> [--base <ref>]` | The git diff of a file against the merge-base with a branch |
| `branches <cwd>` | Local and origin branches, default first |
| `steps <session id>...` | The plan step and progress of each session |
| `gate` | The PreToolUse hook (reads the hook input on stdin) |

The default base branch is the upstream of the branch you are on (on `develop`, `origin/develop`),
so Git shows your uncommitted work and the commits not pushed yet. A branch with no upstream is
compared with itself (uncommitted work only). In the branch picker, a pick lasts for that view, and
"Make default" saves a branch for the repo.

To test the mod with a transcript other than the focused terminal's session, write
`~/.cache/work-graph/test.json` with `{"transcript": "<path>.jsonl", "cwd": "<repo>"}`. Delete
the file when you are done.

```sh
cd helper && go vet ./... && go test ./...
```

## Releases

Push a version tag:

```sh
git tag v0.1.0
git push origin v0.1.0
```

`.github/workflows/release.yml` then runs `go vet` and `go test`, builds the release files with
`scripts/build-release.sh`, and creates the GitHub release with them:
- `work-graph_<version>_<os>_<arch>.tar.gz` (`.zip` for Windows) for macOS, Linux and Windows on
  amd64 and arm64
- `work-graph-mod_<version>.tar.gz`: the mod and the `claude/` files
- `checksums.txt`: SHA-256 of each file

`scripts/build-release.sh 0.1.0` builds the same files into `dist/` on your own machine.

## License

MIT. The bundled font is JetBrains Mono, SIL Open Font License 1.1 (`mods/work-graph/fonts/OFL.txt`).
