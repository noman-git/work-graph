# Work Graph

A panel that shows what the Claude Code session in the focused terminal does against its plan:
- the plan's steps, and every action of the session, its subagents and other sessions on the same plan, grouped by step
- the full diff of each edit
- the files the plan's agents wrote, and the git changes of each repo since a base branch

It opens as a side panel and expands to a wide tab with lanes. A Claude Code hook (the gate) makes Claude write a step line before it works. The mod reads transcripts, plan files and git, and it never writes to them.

The mod folder alone shows nothing: it needs its `work-graph` helper program. Install both with `curl -fsSL https://raw.githubusercontent.com/noman-git/work-graph/main/scripts/install.sh | sh` (Windows: `scripts/install.ps1`), or build the helper from `helper/` as **Built from** describes.

![Work Graph as a side panel beside a Claude Code terminal, with callouts on its parts](preview.png)

## What you see

All colors come from `theme()`, except these:
- the step palette: `#7b8190` for "No step", then `#45c4e6 #5b8def #8b7cf6 #bd78f0 #e06fd2 #7fa6cc #a9a3f7 #3f9fc4` in turn
- session colors `#8fc8ff #c9b8ff #9ad8f5 #e0b8f5 #b0c4ff` and subagent colors `#f2a6e6 #b9adff #7fdcf0 …`
- status colors: green `#3fae6a` (+, PASS), red `#e5484d` (−, FAIL, back), amber `#e5b440` (running); on a light theme (background brighter than mid grey) `#1a7f43`, `#c4282e` and `#9a6700`, and diff line fills at 18% in place of 11%

Steps and agents never use green, red or amber; yellow `#f5d36b` (`#8a5a00` on a light theme) is only for "This file is not tracked by git": one line after the view switch of a file sheet, for an untracked or git-ignored file, never a banner. Error text is `#f0787c` (`#b0262c` light). On a light theme, a step, session or subagent color used as text is darkened until it has 4.5:1 contrast with the background (`ink()` in `model.js`); fills and lines keep the color.

**Text levels.** Three, from the theme: `foreground` for names, values, commands and control labels; `muted` for everything you click or need to read that is secondary (verbs, paths, counts, off toggles, unpicked options, labels, empty states); `dim` only for disabled options, to-do step numbers, fold arrows, diff line numbers and lane tick IDs. Text on a step or status fill is `#0f1013`.

**Type.** One `TYPE` table in `model.js`: title 13/600, prose 12.5 (Plan sheet), body 12, control 12/500, label 11, micro 10.5, and mono 12.5 (file sheet name), 11.5 (commands, paths), 10.5 (IDs, badges); diffs 12. Nothing is smaller than 10.5 except glyphs inside markers, which size from the marker. Text is the UI font. IDs, commands and paths use Geist Mono; diffs use JetBrains Mono NL from the mod's `fonts/`.

**Controls.** Every control is one of three kinds, each with one look:
- **Button** (opens or does something): 24 px, 1 px `input` border and no fill, an icon from the mod's `icons/`, then › (opens a sheet) or ▾ (opens a menu), or a count in a round badge. While its sheet or menu is open it is filled (`selected`) with a lighter border; hover adds a light fill.
- **Switch** (picks one view): one sunken track (`canvas`, 1 px border) with the picked option raised (`selected`). An option that cannot be picked is struck through, with a tooltip.
- **Toggle** (on or off): a 24 px pill with a checkbox; on is `selected` with a tick, off is an outline with an empty box and `muted` (not dim) text, so it does not read as disabled.

Icon-only actions (⤢, ✕) are plain glyphs with a hover background. Changes is a button with only the diff icon and its count. Content you click stays quiet and shows a hover hint: log rows get a stronger tint and a "›", step headers a stronger tint and the filter icon, lane names and Code step names "only this step" (or "show all") with the filter icon; lane chips and file cards get a white border.

**Panel** (narrower than 760 px), top to bottom:
- **Title bar, 34 px:**
  - the button "Plan (name.md) ›" with the document icon (no mod title: the tab bar or the tab names it); the file name is cut with "…" when narrow. It opens the Plan sheet.
  - Changes: the diff icon and the number of files the plan's agents wrote, "Files this plan changed: n" on hover
  - a green dot while a session is live
  - ⤢
- **Step bar:** one segment per plan step, 18 px high, with the step number:
  - filled in the step color when done
  - a pulsing outline when current
  - 33% color when paused
  - grey when not started

  When a number does not fit (about 20 steps or more), the segments become 10 px bars, with a line "Step 4 of 20 · title" and "12 done" under them. Past about 60 steps they wrap.
- **Filter row:**
  - tokens with ×: step, agent, kinds
  - the button "Filter ▾" with the filter icon
  - "Fold" with three toggles: Reads, Subagents, Tests (on by default)

  "Filter ▾" opens inline. It has two columns:
  - **Agent:** All, main, other sessions, subagents
  - **Action:** checkboxes with counts for Git file edits, Non-git file edits, Reads, Commands, Tests, Subagents
- **Route log:** a virtual list.
  - On the left, a track drawn with `PathBuilder`:
    - one column per step for the main session (circles in the step color)
    - a solid line with squares for each other session
    - one slot per subagent with small squares
    - curves where work moves between steps, a red curve for "Back to step n"
  - **Step headers:** 28 px, with a badge, the title in the step color, an 11% step tint and the session letter on the right.
    A header starts when a session changes its step, and also each time the log switches to another session. When two sessions work at the same time, each block holds the rows of one session and one step; a session that comes back after the other one gets its current step header again (not "again", not "Back to step").
  - **Rows:** 24 px, with a 6% step tint and these parts:
    - the ID in the agent's color (#12, W3, L2)
    - a verb (read, edit, write, ran, agent)
    - the name, cut with "…"
    - a 96 px right column: +a −d, PASS, FAIL, running or gate
  - **Fold rows:**
    - "read n files"
    - "ran n checks ▸" with "k ok FAIL"
    - the subagent call "agent L Write limiter tests ▸ 5 · 24s"
    - "↩ L and R returned" where subagents end
- **Sheet:** 64% of the height, under the log, with a grab bar. One of:
  - **Action:** the ID, the command or the name, PASS or FAIL, then "M ran · step 6 · done" and "Only step 6". For a command, its output. For a subagent call, its actions as rows.
  - **File:**
    - "‹ Changes" or the edit's ID
    - the git letter and the file name, with the folder in grey
    - +a −d
    - a switch with three views: "Git", "This edit" (from an edit), "All agent edits"
    - with Git, "since" and the branch button "main ▾". The menu has a Local | Origin switch and the branch list, with "default" and ✓.

    The diff has line numbers, red and green lines and hunk heads, and scrolls sideways. Notes appear for these cases:
    - an untracked file (amber)
    - a file git cannot show: Git is struck through in the switch, and "This file is not tracked by git" in yellow after it
    - "No change in this file since develop"

    In "All agent edits", each edit has a title row with the step badge, the ID, the verb and the step title in the step color, on an 11% tint.
  - **Plan:** the plan name (for an OpenSpec change) or the plan title, "n of m done · now step k", and the file path in mono. For an OpenSpec change, tabs Tasks, Proposal and Design (only the files that exist). The body is the file as Markdown (`TextView.markdown`, 12.5 px, selectable). Step lines get `highlight_range`: the main session's current step at 25% of its step color, done steps at 9%. The files are read again on each feed tick, so ticks show at once.
  - **Changes:** a "This plan n | Git n" switch (This plan first: edits and writes by every session on the plan and their subagents; a row opens the file on All agent edits), and on Git "since" with the branch button "main ▾" (a "current" tag when the base is the current branch's). Each row has the git letter, the name and folder, the agents' letters (or "no agent"), +/− and ›.

**Wide tab** ("Work Graph", 760 px or wider):
- **Title bar:** adds a "Lanes | Code" switch, and "⤡ Back to panel" as a button in place of ⤢. When no layout has a visible or hidden Work Graph panel (Herdr's default layout), the button says "Close" and only closes the tab.
- **Lanes view:**
  - **Lanes**, up to 40% of the height. There are 290 px lane names on the left, each with a badge, the title, and the count and +/−. To the right, one lane per step:
    - chips left to right in time order, with the main session's chips in the step color
    - squares for other sessions, small squares above and below the lane for subagents, dots for reads
    - grey lines between the main session's chips, a red curve for a back-link
    - #5, #10 marks along the top
    - a dashed amber "now" line
  - Under the lanes, the **log** (470 px) with the "All | Files" switch, the filter row and the Fold toggles, and the **inspector** on the right in place of the sheet.
- **Code view:** step names on the left, and file cards in columns by folder that wrap and scroll up and down. A card has the file name, its git letter, the step badges, the last IDs, and +/− with "uncommitted" or "committed". The inspector opens as a right column, 45% of the width (at least 420 px), next to the cards, so no card is hidden.

## How it behaves

- **Follows the focused terminal.** It keeps the graph and the view state (step, filter, sheet, scroll) of each terminal it has shown, so a switch shows the kept view in the next frame and then refreshes it. Herdr does not always draw the view again on a focus change, so a 250 ms check in memory wakes the loop. It runs `work-graph graph <terminal>` on a switch, when a file changes in a folder from `watchFolder` (each agent's transcript folder and the plan's folder; at most once each 2 s), and every 30 s for git status. A hidden window does no work. Each host call has a time limit (15 s for the helper), because a call that a mod reload leaves with no reply never settles; `VirtualListScrollHandle.new()` cannot run in `render()`, so the switch happens in the loop. Other sessions that touched the same plan (in the same checkout or its worktrees) join as W, V, U, T, S. Subagents get a letter from their task description.
- **Agent status.** It does not use Herdr's agent status. A running action has an amber "running" pill and a pulsing ring. A failed command is red FAIL, a call the gate stopped is "gate", a refused call is "refused". The last action of a live session has a pulsing ring. The title bar dot pulses while any session is live.
- **Clicks:**
  - A step segment or a lane name filters by that step. A step header in the log does the same.
  - A row or a lane chip opens its sheet. An edit opens on its file's git diff.
  - A fold row opens in place.
- **Filters:**
  - With an agent or kind filter, steps with no matching action are grey and cannot be clicked, in the step bar, the lane names and the Code step list.
  - Lanes always show every action. A filter dims the other chips to 22%.
- **Base branch:** the helper takes the upstream of the current branch (`@{u}`), else the current branch itself (uncommitted work only), else HEAD, and says `baseAuto`. A pick in the picker lasts for the view (`viewBases`); "Make default" saves it for the repo root in `shared("work-graph.bases")`, which every view and worktree reads; "Clear default" removes it; the "Current branch" row goes back to that base. The Changes count, the list and the diffs follow it. "since <branch> ▾" opens a branch picker: a gpui-base `Popover` anchored to the button, 360 px wide, with "Compare <repo> with", Local / Origin, a "Find a branch…" search field (it filters as you type; Enter picks the first match), a "Current branch" row (the upstream of the branch you are on; that branch and the local branch you are on are left out of the list), a list 8 rows high that scrolls, a ✓ on the base in use, "default for <repo>" on the saved default and "Make default" on the branch in use, and a footer with "Clear default" when a default is saved. It closes on Escape, a click outside, or a pick. `work-graph.basemenu` opens and closes it.
- **Expand and collapse:**
  - ⤢ opens a tab named "Work Graph" (or selects one already open).
  - If the panel is a block in the layout, ⤢ also hides the ancestor of that block that sits in a row, because it takes width from the tabs.
  - "⤡ Back to panel", or closing the tab with its × (the `close()` hook), shows the panel again.
  - Collapse closes only a "Work Graph" tab whose panes are all this mod, never the focused tab as such.
- **Live updates:** while you read, the log keeps its scroll position; it follows the end only when you are at the end. The command `work-graph.follow` jumps to the end and turns following on again.

## Built from

- **One mod, `mods/work-graph/`, no layout.**
  - `mod.json`: `{"place": "none", "title": "Work Graph", "palette": [tab.new with props {expanded: true}]}`
  - As a panel: a layout block `{"content": {"mod": "work-graph"}}`.
- **`main.js`:**
  - The view: `gpui-kit` `View`, `div`, `PathBuilder`; `gpui-base` `h_flex`, `v_flex`, `v_virtual_list`, `VirtualListScrollHandle`, `Scrollbar`.
  - Two `cx.spawn` loops: the feed, and `nextCommand()`.
  - The size comes from `on_size_change`, divided by `settings().zoom`.
- **`model.js`:** no Herdr imports, so node can test it. It holds the colors, the log rows with folds and filters (`routeRows`), the kinds (`kindOf`, `isTest`) and the diff rows.
- **`full.js`:** the lanes and the Code view.
- **`fonts/`:** JetBrainsMonoNL-Regular.ttf and its OFL license.
- **Herdr functions:**
  - `focused`, `spaces`, `panes`, `layout`, `props`, `settings`, `theme`, `home`, `shared`, `setShared`, `nextCommand`, `exec`, `readTextFile`, `run`, `checking`, `window`
  - commands `tab.new`, `tab.select`, `tab.close`, `layout.hide`, `layout.show`, `layout.select`
- **Program:** the `work-graph` helper (Go, `helper/`), from PATH or `~/.local/bin`, `~/go/bin`, `/opt/homebrew/bin` or `/usr/local/bin` (`work-graph.exe` on Windows). `scripts/install.sh` (macOS, Linux) and `scripts/install.ps1` (Windows) download it from the GitHub release for the system, check its SHA-256, and copy the mod; `--from-source` builds it with Go 1.24 or later. `work-graph version` prints its version. `work-graph setup` (`helper/setup.go`) puts `claude/plan-workflow.md` in `~/.claude/CLAUDE.md` between `<!-- work-graph -->` markers, adds the gate hook to `~/.claude/settings.json` (the JSON is read into an ordered tree so other keys keep their order; `settings.json.bak` keeps the old file, and `--undo` restores it when the JSON is unchanged since setup) and copies `/plan` if missing. The install scripts ask before they run it (`--setup`, `--no-setup`, `WORK_GRAPH_SETUP`).
  - It reads `hc get <terminal> --json` for the foreground process, `~/.claude/sessions/<pid>.json` for the session, `~/.claude/projects/*/<id>.jsonl` for the transcript (and its `subagents/`), and the plan file.
  - It runs `git` for the changes (`diff --name-status`, `--numstat`, `status --porcelain -z`, `merge-base`, `for-each-ref`, `check-ignore`).
  - Action diffs come from `toolUseResult.structuredPatch` in the transcript.
- **Shared keys:** `work-graph.bases` (the saved default base branch for each repo root), `work-graph.hidPanel` (the panel ⤢ hid).
- **localStorage**, which is separate for each set of props: the Fold chips, Lanes or Code, and Git or All.

## Watch out

- **Theme colors such as `hover` already have an alpha part.** Never append alpha to them: GPUI rejects the color, and a row in a virtual list then draws nothing, with no error. Use `tint()`, which only adds alpha to a six-digit color.
- **No floating menus, except a `Popover`.** A plain absolute box has no occlusion, so a click on it also reaches the row under it; the Filter menu opens inline for that reason. The branch picker is a `Popover`, which draws in its own layer. The search field takes focus 30 ms after the picker opens (`cx.timer.after`; the shell has no `setTimeout`): focusing it before it is drawn closed the picker at once.
- **`on_size_change` reports window px.** Divide by `settings().zoom`, or the lanes and the step bar are too wide at any zoom other than 1.
- **Each row type needs a fixed height in the row table** (`ROW` in model.js, `DROW` for diffs). A virtual list with a missing height draws nothing.
- **Install by copying the mod folder.** Herdr does not reload a mod whose folder is a symlink, so copies started earlier keep old code.
- **Steps come only from step lines and plan boxes. Nothing is guessed.** A session with no step line has all its actions in "No step".
- **Releases come from a tag.** A `v*` tag runs `.github/workflows/release.yml`, which builds the helper for macOS, Linux and Windows (amd64 and arm64) with `scripts/build-release.sh` and creates the GitHub release. The install scripts read that release, so a change reaches users only after a new tag.

- **No `on_hover` inside a virtual list.** Herdr refuses a handler registered from a virtual list's item renderer (the rows are rebuilt every frame), and the row then draws nothing. The log's hover hints are style-only: the hint has no color of its own and takes the row's `.hover()` text color. Lane names and Code steps are plain elements, so they use `on_hover`.
- **A new wide tab has no terminal of its own.** ⤢ passes the panel's terminal and its tab in the props, and the feed falls back to a terminal of that tab, or of the focused tab, until a terminal gets focus.

## Done when

- With Claude Code running in the focused terminal on a `.plans/*.md` plan, the panel shows the plan name, the step bar and the log. A new action shows within 2 s.
- A click on an Edit row opens its file on "Git". "This edit" shows the hunks of that one call, and "All agent edits" shows one titled block for each edit.
- In the branch picker, picking another branch changes the Git count, the list and the diff; the Changes button count (the plan's files) does not change.
- An untracked file shows the amber note. A file in `.gitignore` or outside any repo shows Git off, the tag and the yellow "This file is not tracked by git" line, in the panel and in the wide tab alike.
- A filter on one agent greys out the steps where that agent did nothing.
- ⤢ hides the side panel and opens the wide tab with lanes. "⤡ Back to panel" closes only that tab and shows the panel again.
- With the gate hook on, an Edit with no step line after the last ticked box is stopped with "Work Graph: step n was checked and no step line follows".
