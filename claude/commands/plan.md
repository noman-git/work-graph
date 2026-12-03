---
description: Write a numbered plan for Work Graph into .plans/<name>.md and wait for OK
argument-hint: <what to build>
---
Write a plan for: $ARGUMENTS

Put it in `.plans/<short-name>.md` in the main checkout of this repo
(`git worktree list` shows it first). Use this form:

```
# <Title>

<Goal in 2 lines.>

- [ ] 1 <Step title>
- [ ] 2 <Step title>
- [ ] 3 <Step title>

## Notes
- parallel: <step number>: <parts that subagents can do at the same time>

## Out of scope
- <item>
```

Rules:
- 3 to 9 steps. Each step is one result I can check.
- Number steps 1, 2, 3 with no gaps and no sub-steps. To add a step later, put it
  where it belongs and renumber the steps after it.
- Make sure `.plans/` is ignored by git (global ignore file or `.git/info/exclude`).

Then stop and wait for my OK. Do not start step 1.
