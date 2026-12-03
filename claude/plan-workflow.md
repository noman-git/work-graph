## Plan-driven work (Work Graph)

- Work that needs more than 2 steps starts with a plan, and waits for my OK.
  In a repo with openspec, the plan is the change's `tasks.md` (`/opsx:propose`).
  Without openspec, write the plan with `/plan` into `.plans/<name>.md` in the
  main checkout. In a worktree, use the plan's full path in the main checkout.
- A step is one checkbox line with a number: `- [ ] 3 Per-tenant limits`.
  Number steps 1, 2, 3 with no gaps and no sub-steps (OpenSpec: tasks 1.1, 1.2
  under `## 1.` groups). Put a new step where it belongs and renumber the steps
  after it. The gate stops a plan edit with numbers out of order.
- Before you start a step, write one line on its own: `Step 3: Per-tenant limits`.
  A hook (`work-graph gate`) stops edits and commands until this line is there.
- In `/opsx:apply`, the line `Working on task 3/7: <task>` counts as the step
  line. Start `<task>` with the task ID: `Working on task 3/7: 1.3 Refill timer`.
- When the step is done, check its box in the plan file. Then write the next
  step line before you do more work.
- A subagent works inside the step that started it. Start subagents after the
  step line, and give each one a short task description.
- If a later step shows a problem in an earlier step, write
  `Back to step 1: <reason>`, uncheck step 1, fix it, check it again, then write
  `Step 4: <title>` to continue.
- For work outside the plan, write `Off plan: <reason>` first.
