---
name: orchestrate
description: Run a multi-agent Workflow in this repo the way that works here — script in tmp/, the "why you are here" preamble, file ownership per track, review → verify → fix → integrate, resume after a session limit, saved reports, and the things never to do. Use when the user asks for a workflow, ultracode or a big parallel build.
---

# Workflows in this repo

Scripts live in `tmp/<phase>.js` (gitignored) and run with
`Workflow({scriptPath})`; resume with `resumeFromRunId` after a session
limit or a script edit. Checklist with the exact pitfalls:
`references/checklist.md`.

## Shape that works

1. **Preamble** (`WHY`): quote the user's own words asking for the work and
   say it is an implementation task — agents given only a status question
   build nothing. Add the standing instruction when the user gave one
   ("siga sua recomendação … e me avisa").
2. **Context** (`CONTEXT`): repo facts, what is already built, the specs to
   read, the dev servers never to stop (8080/5173), scratch ports, secrets
   rule, the checks to run, "several agents work in this tree: touch only
   what you own; SHARED files by small Edits only".
3. **Tracks** with explicit `owns:` lists that do not overlap; a track that
   needs a migration gets its number in advance.
4. `pipeline(tracks, build, reviewAndFix)` — review (read-only) → verify
   each serious finding (skeptic) → fix — then one `integrate` agent with
   every check, the visual look at 390/1440 and small cross-track items.
5. Structured outputs (`schema`) with `summary, files, checksPass, notes`;
   notes carry "options → choice" so the user gets the decisions.
6. **Effort cap (the user, 2026-12-06: "nunca passe do high"):** every
   `agent()` call passes `effort: 'high'` (builds, reviews, fixes,
   integrate) or `'medium'` (verify and mechanical stages) — never
   `'xhigh'` or `'max'`, and never left to inherit the session's value.

## After a run

- Read the journal (`subagents/workflows/<run>/journal.jsonl`) — results
  there are the truth, not the final JSON alone.
- Save build reports to `tmp/phase3/<track>-report.json` when a later run
  must read them (a session limit may cut the run; the next script reads the
  files instead of re-running).
- Commit in groups (`/commit`), deploy (`/deploy`), then tell the user the
  decisions and open items.

## Never

- `SendMessage` or `TaskStop` an agent a workflow spawned: it forks the
  agent to the main session, the workflow waits forever, and the agent may
  think a twin edits its files. Change the script and resume instead.
- Let two concurrent runs own the same files.
- Launch while the session limit is hit (every agent fails); wait for the
  reset the message names.
