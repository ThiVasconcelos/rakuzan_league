# Deploy

Production is one OCI VM (`ssh oci-1ocpu6gb`: Ubuntu 22.04, ARM64, public
IP 146.235.45.70) serving https://rakuzanleague.site. Deploys are manual
from the dev machine; there is no CI. The VM also holds other projects'
Docker containers (all stopped): leave Docker and its containers alone.

Files in [`deploy/`](../deploy):

| File | Role |
| --- | --- |
| `provision.sh` | One-time VM setup; safe to rerun |
| `deploy.sh` | Builds, uploads and activates a release; also rolls back |
| `Caddyfile` | Installed to `/etc/caddy/Caddyfile` on every deploy |
| `rakuzan.service` | Installed to `/etc/systemd/system/` on every deploy |

## On the VM

| Path | What |
| --- | --- |
| `/opt/rakuzan/releases/<UTC time>/` | One per deploy: `bin/server`, `web/` (the built site), `seed/`, `migrations/`, `deploy/`, and `commit` (the hash it was built from). The five newest are kept |
| `/opt/rakuzan/current` | Symlink to the live release; `bin` and `web` point into it |
| `/opt/rakuzan/data/league.db` | SQLite database, owned by the `rakuzan` system user |
| `/etc/rakuzan/env` | Server environment (`0600`), written once by `provision.sh`; later edits live only on the VM |
| `/etc/iptables/rules.v4` | Firewall, loaded at boot: INPUT accepts 80 and 443 after 22 (and other projects' rules), then rejects the rest. The original is kept as `rules.v4.pre-rakuzan` |

- `rakuzan.service` runs `/opt/rakuzan/bin/server serve` as `rakuzan` on
  `127.0.0.1:8080`, restarts it on failure, and lets it write only to
  `/opt/rakuzan/data`.
- Caddy (official apt repository) gets and renews the TLS certificates,
  redirects HTTP to HTTPS and `www` to the apex, proxies `/api/*` to the
  server and serves the site from `/opt/rakuzan/web`; other paths fall
  back to `index.html` for the client router. Hashed `/assets/*` are
  cached for a year, everything else is revalidated. It sets the security
  headers, including a CSP that allows images from Data Dragon and the
  Discord CDN (avatars) and `blob:` textures for the tavern's 3D model. A
  new external origin (fonts, images, scripts, API calls) needs a CSP
  change in `deploy/Caddyfile`.
- The environment holds the **personal Riot key** (approved 2026-12-05)
  in `RIOT_API` and `INGEST_INTERVAL=2h`: the VM collects ranks, matches
  and timelines itself. The dev machine collects nothing then
  (`INGEST_INTERVAL=0` locally): two processes on one key would each
  spend up to 90% of the same app limits. `DISCORD_CLIENT_ID`,
  `DISCORD_CLIENT_SECRET` and `ADMIN_DISCORD_IDS` were added by hand
  (`provision.sh` writes the file only once): sign-in is on.
- unattended-upgrades covers Ubuntu's archives only. Upgrade Caddy now and
  then: `sudo apt-get install --only-upgrade caddy`.

## Set up the VM

Once, from the repo root:

```
ssh oci-1ocpu6gb 'sudo bash -s' < deploy/provision.sh
```

It opens TCP 80 and 443 in iptables (live and in `rules.v4`, edited in
place: `netfilter-persistent save` would also persist Docker's runtime
rules), installs Caddy, creates the `rakuzan` user, the directories and
`/etc/rakuzan/env`.

## Deploy

From Git Bash at the repo root:

```
deploy/deploy.sh
```

It ships a commit, never the working tree: it refuses uncommitted or
untracked changes, and again if the tree changed while it built. It also
refuses when a migration a release on the VM shipped is gone or differs
(line endings aside), and when a release on the VM predates that check.
Then it runs `go test ./...`, cross-compiles the server (`linux/arm64`, no
cgo), builds the site straight into the release (not `web/dist`), uploads
both with `seed/`, the migrations (for that check) and the config files,
then on the VM: validates the Caddyfile, installs it and the unit,
switches `current` atomically, seeds `seed/season-2026-27.json` when there
is no database yet (first deploy only, never `-replace`), restarts the
server, reloads Caddy and checks `/api/health`. A failed step stops the
deploy.

Migrations run when the server starts and are recorded by file name only:
an edited migration would never run in production. So a migration that
shipped is never edited; a change is a new file.

## Roll back

```
ssh oci-1ocpu6gb ls /opt/rakuzan/releases
deploy/deploy.sh 20261204T120000Z   # reactivates that release and its config
```

The database is not rolled back: migrations a newer release applied stay.

## Start the database over

Only while it holds nothing but the seed (before the league uses the site).
It is also the way past a refused deploy when a shipped migration changed
or a release predates the check:

```
ssh oci-1ocpu6gb "sudo systemctl stop rakuzan && sudo sh -c 'rm -rf /opt/rakuzan/data/league.db* /opt/rakuzan/releases/*'"
deploy/deploy.sh                     # seeds a new database
```

The old releases go too: their migrations are not the ones the new
database runs, so none is safe to roll back to. The site is down until the
deploy succeeds.

## Logs and status

```
ssh oci-1ocpu6gb journalctl -u rakuzan -f      # server
ssh oci-1ocpu6gb journalctl -u caddy -f        # certificates, proxy errors
ssh oci-1ocpu6gb systemctl status rakuzan caddy
ssh oci-1ocpu6gb curl -s 127.0.0.1:8080/api/health
curl -sI https://rakuzanleague.site            # from anywhere: TLS, headers
```

## Outside the repo

- **DNS** (Namecheap): A records `@` and `www` → `146.235.45.70`. Without
  them Caddy's certificate requests fail and there is no HTTPS; Caddy
  retries with backoff, and `sudo systemctl restart caddy` retries at once.
- **OCI Security List** (or NSG) of the VM's subnet: ingress TCP 80 and
  443 from `0.0.0.0/0`. Port 80 carries the ACME HTTP challenge and the
  HTTPS redirect. **UDP 3478 from `0.0.0.0/0`** for Gnar Fu's match lane
  (WebRTC, [arena.md](arena.md#architecture)); `provision.sh` opens it in
  iptables, the security list is set in the console. `/etc/rakuzan/env`
  then carries `ARENA_UDP_PORT=3478` and `ARENA_PUBLIC_IP=146.235.45.70`
  (the VM is behind the cloud's NAT: the lane announces this address).
- **Riot key** (done 2026-12-05, the personal key — a development key
  must never back the public site): `sudoedit /etc/rakuzan/env`, set
  `RIOT_API=…` and `INGEST_INTERVAL=2h`, then
  `sudo systemctl restart rakuzan`; the first run backfills for hours
  ([riot_data.md](riot_data.md#collection)). The key goes nowhere else:
  not the repo, not the deploy scripts.
- **Tournament codes** (when Riot grants a Production key with the
  Tournament API; until then `RIOT_TOURNAMENT` stays unset, i.e. `off`):
  `sudoedit /etc/rakuzan/env`, set `RIOT_API` to the Production key and
  `RIOT_TOURNAMENT=real`, then `sudo systemctl restart rakuzan`; the log
  shows `msg="tournament codes" mode=real`. PUUIDs are per key, so a new
  code answers `accounts_rejected` until a collection run has re-linked
  every player — one or two runs
  ([riot_data.md](riot_data.md#tournament-codes)). The first code
  registers the provider with the callback
  `https://rakuzanleague.site/api/riot/tournament/callback`, which Caddy
  already proxies (`/api/*`).
- **Discord sign-in**: in the Discord application, add the OAuth2 redirect
  `https://rakuzanleague.site/api/auth/discord/callback`. Then
  `sudoedit /etc/rakuzan/env`, add `DISCORD_CLIENT_ID`,
  `DISCORD_CLIENT_SECRET` and `ADMIN_DISCORD_IDS` (see `.env.example`)
  and `sudo systemctl restart rakuzan`.
- **After a reboot**: `rules.v4` still holds another project's Docker rule
  that forwards port 80 to a stopped container. Docker clears it when it
  starts; if port 80 stops reaching Caddy, check
  `sudo iptables -t nat -S DOCKER`. Starting that project's containers
  takes port 80 from Caddy.

## Known debt

Accepted for now (the user, 2026-12-07: "deixa como débito técnico caso o
projeto amadureça"):

- **A deploy cuts Gnar Fu matches short.** `deploy.sh` restarts the
  service at once: a running match dies, and its settlement runs on the
  server's context, so the prize is not paid (`context canceled` in the
  log). The fix when it matters: settle on a context of its own, and on
  SIGTERM stop taking queues and wait up to ~90 s for the rooms to end
  before exiting (`TimeoutStopSec` in `rakuzan.service` to match).
- **Backups stay manual** (below): no timer on the VM, no copy off it.
- **No uptime alert**: nothing tells anyone the site is down.

## Backups

Manual, from the dev machine, whenever wanted (decided 2026-12-05, kept
2026-12-07):

```
deploy/backup.sh    # → backups/league-<UTC time>.db, ignored by git
```

One-off commands run the same way, as the service user with the service's
environment (`sudo systemd-run --wait --pipe -p User=rakuzan -p
Group=rakuzan -p EnvironmentFile=/etc/rakuzan/env -p WorkingDirectory=/opt/rakuzan
/opt/rakuzan/bin/server <command>`): `tavern-reset AMOUNT` sets every
tavern balance (docs/tavern.md, Engine). Back up first.

On the VM it runs `server backup FILE` as the service user — `VACUUM INTO`,
one consistent snapshot, safe while the site runs — streams the file back
and deletes the VM copy. It needs a release with the `backup` command
(deployed after 2026-12-05).

Restore a snapshot (the site is down for a few seconds; everything after
the snapshot is lost):

```
scp backups/league-<time>.db oci-1ocpu6gb:/tmp/league.db
ssh oci-1ocpu6gb "sudo systemctl stop rakuzan &&
  sudo rm -f /opt/rakuzan/data/league.db-wal /opt/rakuzan/data/league.db-shm &&
  sudo install -o rakuzan -g rakuzan -m 0640 /tmp/league.db /opt/rakuzan/data/league.db &&
  sudo rm /tmp/league.db && sudo systemctl start rakuzan"
```

Remove the old `-wal` and `-shm` before the new file goes in: a stale WAL
would be replayed onto it. If losing the edits since the last snapshot
ever matters, Litestream streams the WAL continuously to S3-compatible
storage (OCI Object Storage offers it) and restores to any point in time.
