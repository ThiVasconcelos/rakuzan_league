---
paths:
  - "deploy/**"
  - "docs/deploy.md"
---

# Deploy files

- `deploy.sh` ships a commit, never the working tree, runs `go test ./...`,
  cross-compiles for `linux/arm64`, builds the site into the release, and
  refuses a shipped migration that changed. Keep those guarantees.
- The VM environment (`/etc/rakuzan/env`, 0600) is edited only on the VM and
  only by hand; scripts never carry a secret, and nothing in `deploy/` reads
  `.env`.
- `Caddyfile`: a new external origin (image, font, script, API) needs a CSP
  change here, nowhere else. Keep `h1/h2`, the SPA fallback and the security
  headers.
- `rakuzan.service` writes only to `/opt/rakuzan/data`; a feature that needs
  another path changes the unit on purpose and documents it.
- Any change to the deploy flow is written in docs/deploy.md in the same
  commit.
