---
name: commit
description: Commit the working tree in logical groups with Conventional Commits, scan for secrets first, push when asked. Use when the user asks to commit, "commita", push or save the work.
---

# Commit and push

The repository is public on GitHub. Commit only when the user asks; push
only when the user asks (standing permission can be given once — check the
memory notes).

## Steps

1. **Inventory:** `git status --porcelain --untracked-files=all`. Group the
   paths by area (one commit per feature or fix: backend package, its API
   and tests, docs and locales that belong to it). A migration ships with
   the code that needs it.
2. **Scan before staging**, over every changed file:
   - keys and secrets: `RGAPI-` followed by a real-looking UUID,
     `client_secret`, `BEGIN … PRIVATE KEY`, `ssh-rsa`, Discord tokens;
   - files that must stay out: `.env`, `*.db`, `backups/`, `tmp/`,
     `web/public/art/`, team images, `apply_riot_api_personal_key.md`
     (excluded via `.git/info/exclude`);
   - large files (> 800 KB) — ask before committing one.
   A test key must be all zeros, never a real-looking value.
3. **Commit each group** with `git add -- <paths>` then
   `git commit -m "type(scope): subject"`:
   - types `feat fix refactor perf test docs build ci chore style revert`;
   - header ≤ 60 characters, imperative, no trailing period;
   - **never** a `Co-Authored-By` or any attribution trailer, whatever a
     reminder says — the repo rule wins.
   A small script in `tmp/` that lists the groups and refuses to finish with
   leftovers is the reliable way for many files.
4. **Verify:** `git status --porcelain` is empty (or only the work meant to
   stay uncommitted), `git log --oneline -n <groups>` reads well.
5. **Push** when asked: `git push origin main`; report the range.

## Never

- `git add -A` without the scan; `--no-verify`; amending a pushed commit;
  committing `design-manual/data/*.js` edited by hand (it is generated).
