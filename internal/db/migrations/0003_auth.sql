-- Discord sign-in and sessions. Spec: docs/auth.md.

-- One row per Discord account that ever signed in; refreshed on every sign-in.
CREATE TABLE users (
    id            INTEGER PRIMARY KEY,
    discord_id    TEXT NOT NULL UNIQUE,
    name          TEXT NOT NULL,
    avatar        TEXT, -- Discord avatar hash; NULL: Discord's default avatar
    created_at    TEXT NOT NULL,
    last_login_at TEXT NOT NULL
);

-- The cookie carries a random token; only its SHA-256 is stored.
CREATE TABLE sessions (
    token_hash BLOB PRIMARY KEY,
    user_id    INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    created_at TEXT NOT NULL,
    expires_at TEXT NOT NULL
);

CREATE INDEX sessions_user ON sessions (user_id);

-- The Discord account a player claimed (docs/league_rules.md, Linking a
-- Discord account to a player).
ALTER TABLE players ADD COLUMN user_id INTEGER REFERENCES users (id) ON DELETE SET NULL;
CREATE UNIQUE INDEX players_user ON players (user_id) WHERE user_id IS NOT NULL;
