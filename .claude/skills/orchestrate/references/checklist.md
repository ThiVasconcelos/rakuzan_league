# Workflow checklist (lessons from this repo)

## Before launching

- [ ] The script starts with `export const meta = {…}` (pure literal) and
      phases match the `phase()` titles.
- [ ] `WHY` quotes the user's request; `CONTEXT` names the dev servers not
      to stop, the scratch ports (API 8100–8199, Vite 5184–5199), the
      secrets rule, the checks.
- [ ] Every track has `owns:`; shared files are listed as SHARED (small
      Edits only, re-read and retry on conflict).
- [ ] Migration numbers are pre-assigned per track (highest existing + 1,
      +2, …).
- [ ] Specs the tracks must follow are already in the docs — agents read
      docs, not chat.
- [ ] A mid-run spec change is written to the docs; agents that already
      finished are reconciled by the integrate step, not messaged.
- [ ] Syntax check: wrap the body in `(async () => { … })` and `node
      --check`; the runtime allows `return` at top level, `node --check` on
      the raw file does not. Mind apostrophes inside shell heredocs — write
      generators to a `.cjs` file instead of `node -e`.
- [ ] Session limit not active (a failed run says "You've hit your session
      limit · resets HH:MM").

## While running

- [ ] Progress: read the journal; `started` without `result`/`failed` is
      running. Count tool calls in the agent transcript to gauge progress.
- [ ] Never message or stop a workflow's agent. To change course: stop the
      workflow task, edit the script, resume with `resumeFromRunId`
      (finished calls replay from cache; a changed prompt re-runs that call
      and everything after it in the same `parallel()`).
- [ ] Two runs may run concurrently only on disjoint files.

## After

- [ ] Save reports a later run needs into `tmp/phase3/*.json`.
- [ ] Partial work of a stopped track: back it up to `tmp/<name>-wip/`,
      restore the tree with `git checkout --` so type-check passes for the
      others.
- [ ] Quick checks before shipping an unreviewed build: Go tests, `tsc`,
      `oxlint`, build, a look at the page; then `/commit` + `/deploy`; the
      review/verify/fix continuation ships as a second deploy.
- [ ] Report to the user: what shipped, every "options → choice", open
      items, what they must do.
