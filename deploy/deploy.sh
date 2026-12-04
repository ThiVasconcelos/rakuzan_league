#!/usr/bin/env bash
# Ships a release to the VM and makes it live. Run from Git Bash on the dev
# machine, after deploy/provision.sh has set up the VM once:
#   deploy/deploy.sh           build, upload and activate a new release
#   deploy/deploy.sh RELEASE   reactivate a release already on the VM (rollback)
set -euo pipefail
cd "$(dirname "$0")/.."

host=oci-1ocpu6gb
seed=seed/season-2026-27.json # applied only when the VM has no database yet

if [ $# -eq 0 ]; then
  release=$(date -u +%Y%m%dT%H%M%SZ)
  # Only a commit ships: anything else in the tree may be half done. Checked
  # again after the build, in case the tree moved under it.
  commit=$(git rev-parse -q --verify HEAD) || { echo "deploy ships a commit, and there is none yet" >&2; exit 1; }
  clean() { [ "$(git rev-parse HEAD)" = "$commit" ] && [ -z "$(git status --porcelain)" ]; }
  clean || { echo "deploy ships a commit: commit or stash every change first" >&2; exit 1; }
  tmp=$(mktemp -d)
  trap 'rm -rf "$tmp"' EXIT

  # A migration that shipped is frozen: the server applies each file once, by
  # name, so an edit would never reach the database. Line endings aside.
  mkdir "$tmp/shipped"
  ssh "$host" 'cd /opt/rakuzan/releases && find . \( -path "./*" ! -path "./*/*" \) -o -path "./*/migrations/*.sql" |
    tar -cf - --no-recursion -T -' | tar -xf - -C "$tmp/shipped"
  shopt -s nullglob
  for r in "$tmp"/shipped/*; do
    [ -d "$r/migrations" ] || {
      echo "release ${r##*/} on the VM predates this check: start the database over (docs/deploy.md)" >&2
      exit 1
    }
    for f in "$r"/migrations/*.sql; do
      diff --strip-trailing-cr "$f" "internal/db/migrations/${f##*/}" >&2 || {
        echo "internal/db/migrations/${f##*/} is not what release ${r##*/} shipped: put the change in a new migration" >&2
        exit 1
      }
    done
  done

  go test ./...
  out=$tmp/release
  GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' -o "$out/bin/server" ./cmd/server
  # Straight into the release, not web/dist: another build there cannot mix in.
  npm --prefix web run build -- --outDir "$out/web" --emptyOutDir
  cp -r seed "$out/seed"
  cp -r internal/db/migrations "$out/migrations" # what the server embeds, for the check above
  echo "$commit" >"$out/commit"
  mkdir "$out/deploy"
  cp deploy/Caddyfile deploy/rakuzan.service "$out/deploy/"
  clean || { echo "the tree changed during the build: deploy again once it is committed" >&2; exit 1; }
  tar -czf - -C "$out" . | ssh "$host" \
    "sudo install -d -m 0755 /opt/rakuzan/releases/$release && sudo tar -xzf - --no-same-owner -C /opt/rakuzan/releases/$release"
elif [[ $1 =~ ^[0-9]{8}T[0-9]{6}Z$ ]]; then
  release=$1 # goes into a root shell on the VM: checked first
else
  echo "usage: deploy/deploy.sh [RELEASE]   RELEASE: a name in /opt/rakuzan/releases" >&2
  exit 2
fi

# On the VM, as root. Commands that could read stdin get </dev/null: stdin is this script.
ssh "$host" sudo bash -s -- "$release" "$seed" <<'REMOTE'
set -euo pipefail
release=$1 seed=$2
cd /opt/rakuzan
dir=releases/$release
test -d "$dir"
chmod -R u=rwX,go=rX "$dir"
chmod 0755 "$dir/bin/server"

# Config ships with the release; a broken Caddyfile stops the deploy here.
runuser -u caddy -- caddy validate --adapter caddyfile --config "$dir/deploy/Caddyfile" 2>&1 | tail -n 1
install -m 0644 "$dir/deploy/Caddyfile" /etc/caddy/Caddyfile
install -m 0644 "$dir/deploy/rakuzan.service" /etc/systemd/system/rakuzan.service
systemctl daemon-reload

# Atomic switch: current points to the release; bin and web point into current.
prev=$(readlink -e current || true) # empty when it points nowhere (database started over)
ln -sfn "$dir" current.new && mv -T current.new current
for link in bin web; do [ -L "$link" ] || ln -s "current/$link" "$link"; done

# First deploy only: seed the season into a new database, never -replace.
db=$(sed -n 's/^DATABASE_PATH=//p' /etc/rakuzan/env)
[ -n "$db" ]
if [ ! -e "$db" ]; then
  echo "seeding $seed into a new database"
  systemd-run --quiet --wait --pipe --collect -p User=rakuzan -p Group=rakuzan -p UMask=0027 \
    -p EnvironmentFile=/etc/rakuzan/env -p WorkingDirectory=/opt/rakuzan \
    /opt/rakuzan/bin/server seed "/opt/rakuzan/current/$seed" </dev/null ||
    { rm -f "$db" "$db-wal" "$db-shm"; exit 1; }
fi

systemctl enable --quiet rakuzan
systemctl restart rakuzan
systemctl reload-or-restart caddy
for i in $(seq 20); do
  curl -fs http://127.0.0.1:8080/api/health && break
  [ "$i" -lt 20 ] || {
    journalctl -u rakuzan -n 30 --no-pager
    echo "health check failed${prev:+; roll back with: deploy/deploy.sh ${prev##*/}}" >&2
    exit 1
  }
  sleep 1
done

# Keep the five newest releases, and always the live one.
live=$(basename "$(readlink current)")
ls -1 releases | head -n -5 | awk -v live="$live" '$0 != live' |
  while read -r old; do rm -rf "releases/$old"; done
echo "release $release is live"
REMOTE
