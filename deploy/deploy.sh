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
  out=$(mktemp -d)
  trap 'rm -rf "$out"' EXIT
  GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' -o "$out/bin/server" ./cmd/server
  # Straight into the release, not web/dist: another build there cannot mix in.
  npm --prefix web run build -- --outDir "$out/web" --emptyOutDir
  cp -r seed "$out/seed"
  mkdir "$out/deploy"
  cp deploy/Caddyfile deploy/rakuzan.service "$out/deploy/"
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
prev=$(readlink current || true)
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
    echo "health check failed${prev:+; roll back with: deploy/deploy.sh ${prev#releases/}}" >&2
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
