#!/usr/bin/env bash
# One-time VM setup; safe to rerun. From the repo root:
#   ssh oci-1ocpu6gb 'sudo bash -s' < deploy/provision.sh
# Commands that could read stdin get </dev/null: stdin is this script.
set -euo pipefail

# Firewall: accept 80 and 443 before the image's final INPUT REJECT, live and
# in rules.v4. The file is edited, not regenerated: iptables-save would also
# persist Docker's runtime rules.
[ -e /etc/iptables/rules.v4.pre-rakuzan ] || cp -p /etc/iptables/rules.v4 /etc/iptables/rules.v4.pre-rakuzan
for port in 80 443; do
  rule=(-p tcp -m state --state NEW -m tcp --dport "$port" -j ACCEPT)
  if ! iptables -C INPUT "${rule[@]}" >/dev/null 2>&1; then
    reject=$(iptables -L INPUT -n --line-numbers | awk '$2 == "REJECT" { print $1; exit }')
    iptables -I INPUT "${reject:-1}" "${rule[@]}"
  fi
  line="-A INPUT ${rule[*]}"
  grep -qxF -- "$line" /etc/iptables/rules.v4 ||
    sed -i "/^-A INPUT -j REJECT/i $line" /etc/iptables/rules.v4
done
# Gnar Fu's match lane (docs/arena.md → Architecture): UDP 3478 for WebRTC,
# the port /etc/rakuzan/env sets as ARENA_UDP_PORT.
rule=(-p udp -m udp --dport 3478 -j ACCEPT)
if ! iptables -C INPUT "${rule[@]}" >/dev/null 2>&1; then
  reject=$(iptables -L INPUT -n --line-numbers | awk '$2 == "REJECT" { print $1; exit }')
  iptables -I INPUT "${reject:-1}" "${rule[@]}"
fi
line="-A INPUT ${rule[*]}"
grep -qxF -- "$line" /etc/iptables/rules.v4 ||
  sed -i "/^-A INPUT -j REJECT/i $line" /etc/iptables/rules.v4

# Caddy from its official apt repository.
if ! command -v caddy >/dev/null; then
  curl -fsSL https://dl.cloudsmith.io/public/caddy/stable/gpg.key |
    gpg --dearmor --yes -o /usr/share/keyrings/caddy-stable-archive-keyring.gpg
  curl -fsSL https://dl.cloudsmith.io/public/caddy/stable/debian.deb.txt \
    -o /etc/apt/sources.list.d/caddy-stable.list
  chmod o+r /usr/share/keyrings/caddy-stable-archive-keyring.gpg /etc/apt/sources.list.d/caddy-stable.list
  apt-get update -q </dev/null
  # needrestart in list mode: never restart other services on this shared VM.
  NEEDRESTART_MODE=l DEBIAN_FRONTEND=noninteractive apt-get install -y -q caddy </dev/null
fi

# Service user and directories. Releases are root-owned and read-only to the
# service; only data/ is writable (see rakuzan.service).
id rakuzan >/dev/null 2>&1 ||
  useradd --system --user-group --home-dir /opt/rakuzan --no-create-home --shell /usr/sbin/nologin rakuzan
install -d -m 0755 /opt/rakuzan /opt/rakuzan/releases
install -d -m 0750 -o rakuzan -g rakuzan /opt/rakuzan/data
install -d -m 0750 -o root -g rakuzan /etc/rakuzan

# Server environment, written once: later edits (RIOT_API) live only on the VM.
if [ ! -e /etc/rakuzan/env ]; then
  (umask 077 && cat >/etc/rakuzan/env) <<'EOF'
# Rakuzan League server environment: see .env.example and docs/deploy.md.
HTTP_ADDR=127.0.0.1:8080
DATABASE_PATH=/opt/rakuzan/data/league.db
PUBLIC_URL=https://rakuzanleague.site
# No RIOT_API until the personal key is approved: a development key must not
# back a public site. Then set it and INGEST_INTERVAL (docs/deploy.md).
INGEST_INTERVAL=0
EOF
  chown root:rakuzan /etc/rakuzan/env
fi
