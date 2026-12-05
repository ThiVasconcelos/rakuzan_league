-- Admins granted in the app, on top of the root allowlist in
-- ADMIN_DISCORD_IDS, which the app never changes. Spec: docs/auth.md
-- (Roles). A revoke deletes the row; the audit log keeps who granted and
-- who revoked.
CREATE TABLE IF NOT EXISTS admin_grants (
    user_id    INTEGER PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
    granted_by INTEGER NOT NULL REFERENCES users (id),
    granted_at TEXT NOT NULL
);
