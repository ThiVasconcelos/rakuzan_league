#!/usr/bin/env bash
# Pulls a consistent snapshot of the production database into backups/ on
# the dev machine (ignored by git). Run from Git Bash whenever wanted:
#   deploy/backup.sh
# Safe while the site runs; restoring one: docs/deploy.md → Backups.
set -euo pipefail
cd "$(dirname "$0")/.."

host=oci-1ocpu6gb
name=league-$(date -u +%Y%m%dT%H%M%SZ).db
remote=/opt/rakuzan/data/$name # the only directory the rakuzan user may write
mkdir -p backups
trap 'rm -f "backups/$name.part"' EXIT

# The snapshot is written by the server binary as the service user (same
# environment as the service), streamed back, then removed from the VM.
ssh "$host" "set -e
  sudo systemd-run --quiet --wait --pipe --collect -p User=rakuzan -p Group=rakuzan -p UMask=0077 \
    -p EnvironmentFile=/etc/rakuzan/env -p WorkingDirectory=/opt/rakuzan \
    /opt/rakuzan/bin/server backup $remote </dev/null >&2
  trap 'sudo rm -f $remote' EXIT
  sudo cat $remote" >"backups/$name.part"

[ "$(head -c 15 "backups/$name.part")" = "SQLite format 3" ] || {
  echo "backup: what came back is not a SQLite database" >&2
  exit 1
}
mv "backups/$name.part" "backups/$name"
echo "backups/$name ($(du -h "backups/$name" | cut -f1))"
