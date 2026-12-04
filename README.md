# Work Graph

See what your Claude Code session is doing, step by step, against its plan.

Work Graph is a [Herdr](https://herdr.dev) mod. It follows the Claude Code session in the terminal you are in and shows its plan, everything it did under each step, and every change it made.

<p align="center">
  <img src="docs/tour.gif" alt="A tour of Work Graph: the plan steps, the log of actions and a diff" width="760">
</p>

## What you get

- **The plan, live.** Which step the agent works on, which steps are done, and when it goes back to an earlier step.
- **Every action under its step.** Reads, edits, commands, tests and subagents, for each session that works on the plan.
- **The changes.** The diff of each edit, the files the plan changed, and your git changes since a base branch.
- **A plan gate.** A Claude Code hook that stops edits and commands until Claude says which step it works on.

It reads only local files: Claude Code's transcripts, the plan file and git. It makes no network calls and never writes to your repo.

## Install

You need Herdr, Claude Code and git.

```sh
curl -fsSL https://raw.githubusercontent.com/noman-git/work-graph/main/scripts/install.sh | sh
```

On Windows (PowerShell, not tested yet):

```powershell
irm https://raw.githubusercontent.com/noman-git/work-graph/main/scripts/install.ps1 | iex
```

The script installs the helper and the mod, then asks to set up Claude Code. Setup adds 3 things to `~/.claude`, and keeps everything that is already there:
- the plan rules, at the end of `CLAUDE.md`
- the gate hook, in `settings.json`
- the `/plan` command

`work-graph setup --dry-run` shows the changes first, and `work-graph setup --undo` removes them. Run the install command again to update.

## Use it

Open the command palette and pick **Work Graph**. To keep it open beside your terminals, add it to your layout as a side panel:

```json
{ "id": "work-graph", "type": "block", "size": { "px": 420 }, "content": { "mod": "work-graph" } }
```

The ⤢ button opens a wide view with the steps as lanes over time.

## How plans work

Ask Claude for a plan with `/plan <what you want>`. It writes `.plans/<name>.md` in the repo and waits for your OK:

```markdown
# Rate limit

- [ ] 1 Token bucket package
- [ ] 2 Middleware that returns 429
- [ ] 3 Retry-After header
```

Before each step, Claude writes a line such as `Step 2: Middleware that returns 429`, and it ticks the box when the step is done. Work Graph puts each action under the step it belongs to. Nothing is guessed.

OpenSpec changes work too: Work Graph reads their `tasks.md`.

Add `.plans/` to your global git ignore file.

## More

[docs/reference.md](docs/reference.md) has the details: every view, the install options, the plan rules in full, the gate, the keyboard commands, the helper and how to make a release.

## License

MIT. The bundled font is JetBrains Mono, SIL Open Font License 1.1 (`mods/work-graph/fonts/OFL.txt`).
