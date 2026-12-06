---
name: prod-ops
description: Operate the production VM — backup and restore the SQLite database, edit the server environment without printing secrets, read logs, move or re-key Riot data between databases. Use for anything on the VM that is not a code deploy.
---

# Production operations

Host alias `oci-1ocpu6gb` (docs/deploy.md). The service runs as `rakuzan`
and may write only to `/opt/rakuzan/data`; the environment is
`/etc/rakuzan/env` (0600, root).

## Backup and restore

    deploy/backup.sh                       # → backups/league-<UTC>.db (gitignored)

Restore (site down a few seconds; later edits are lost): docs/deploy.md →
Backups. Delete `-wal`/`-shm` before the new file goes in.

## Environment on the VM

Edit by piping, never by printing. Example, setting one variable from the
local `.env` line without showing it:

    grep '^RIOT_API=' .env | tr -d '\r' | ssh oci-1ocpu6gb \
      'sudo sh -c "f=/etc/rakuzan/env; sed -i /^RIOT_API=/d \$f; cat >> \$f; chmod 600 \$f"'
    ssh oci-1ocpu6gb "sudo systemctl restart rakuzan"

Check with counts only: `sudo grep -c '^RIOT_API=' /etc/rakuzan/env`.
A log line may contain a key: pipe VM logs through
`sed -E 's/RGAPI-[0-9a-f-]+/<masked>/g'`.

## Logs and status

    ssh oci-1ocpu6gb "sudo journalctl -u rakuzan --since '-10 min' --no-pager"
    ssh oci-1ocpu6gb "systemctl is-active rakuzan caddy"

Collection passes log as `ingest pass done pass=<name> count=N`.

## Moving data between databases

- Player ids differ between databases: match players by Riot ID
  (case-insensitive), never by id.
- PUUIDs are encrypted per Riot application: data collected under one key
  does not match players linked under another. Re-key with
  `scripts/rekey.py <db> <map.json>` (`[{nickname, old, new}]`): it rewrites
  the stored match JSON and every puuid column and drops derived card rows.
  Test it on a copy first, stop the service, run as `rakuzan`, start.
- Always `deploy/backup.sh` before touching the production file; copy files
  to `/tmp` on the VM, `chmod 644`, remove them afterwards.

## Never

- Print, log, paste or commit a key, a secret or a session token.
- Run a collection locally with the key the VM uses (shared rate limit)
  unless the VM's `INGEST_INTERVAL` is 0.
- Touch the other projects' Docker containers on the VM.
