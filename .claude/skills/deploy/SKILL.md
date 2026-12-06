---
name: deploy
description: Ship the committed HEAD to the production VM (rakuzanleague.site) — backup first, clean worktree when the tree is dirty, deploy.sh, smoke test, logs. Use when the user asks to deploy, ship, "subir" or put something live.
---

# Deploy to production

Reference: docs/deploy.md. `deploy/deploy.sh` ships a commit, never the
working tree; it runs the Go tests, cross-compiles, builds the site and
refuses a shipped migration that changed.

## Steps

1. **State:** `git status --porcelain` and `git log -1`. Everything that
   should ship is committed (`/commit`); unrelated uncommitted work may stay.
2. **Backup first** when a migration ships or data changes on the VM:
   `deploy/backup.sh` → `backups/league-<time>.db` (gitignored).
3. **Clean tree:** `deploy/deploy.sh` from the repo root. **Dirty tree:**
   deploy from a detached worktree so other work keeps going:

       git worktree add --detach tmp/deploy-wt HEAD
       cmd //c "mklink /J tmp\deploy-wt\web\node_modules web\node_modules"
       (cd tmp/deploy-wt && deploy/deploy.sh > ../deploy.log 2>&1); tail -3 tmp/deploy.log
       cmd //c "rmdir tmp\deploy-wt\web\node_modules"      # the junction, BEFORE the worktree
       git worktree remove --force tmp/deploy-wt; git worktree prune

   Removing the worktree with the junction inside deletes `web/node_modules`.
4. **Verify:** the log ends with `{"status":"ok"}` and `release <time> is
   live`. Then smoke-test the pages and APIs the change touched:
   `curl -s -o /dev/null -w '%{http_code}' https://rakuzanleague.site/<path>`,
   and the VM log: `ssh oci-1ocpu6gb "sudo journalctl -u rakuzan --since
   '-3 min' --no-pager | grep -iE 'error|panic'"`. A card change: check
   `/api/players` counts and one `/api/players/{id}/card`.
5. **Local dev API** runs an old binary after a deploy: rebuild
   (`go build -o bin/server.exe ./cmd/server`) and restart it with
   `PUBLIC_URL=http://localhost:5173` (the `.env` has the production URL).
6. Report the release id and what was checked. Roll back with
   `deploy/deploy.sh <release>` (docs/deploy.md → Roll back).

## Never

- Deploy uncommitted or untracked changes, or a half-finished track.
- Put the development Riot key on the VM; the VM env is edited by hand
  (`/prod-ops`), never printed.
- Reset the production database to get past a migration refusal without the
  user's explicit go-ahead.
