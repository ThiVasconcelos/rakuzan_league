-- Tavern access modes and guests (docs/tavern.md, Access; the user,
-- 2026-12-07): the root admins set who sits at the table — only linked
-- players (closed), signed-in users with an admin's approval too
-- (approval), or anyone signed in with Discord (open). A guest is a user
-- with no league player: they get a player row of their own, flagged, so
-- the ledger, the bets, the spins, the tickets and the arena keep one
-- key; the row is never on a roster or the free agent board. When the
-- user later links a real player, the guest's tavern rows move to it
-- (accounts.linkUser) and the guest row goes.

ALTER TABLE players ADD COLUMN guest INTEGER NOT NULL DEFAULT 0 CHECK (guest IN (0, 1));

CREATE TABLE IF NOT EXISTS tavern_access (
    season_id  INTEGER PRIMARY KEY REFERENCES seasons (id) ON DELETE CASCADE,
    mode       TEXT NOT NULL CHECK (mode IN ('closed', 'approval', 'open')),
    updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS tavern_guests (
    season_id  INTEGER NOT NULL REFERENCES seasons (id) ON DELETE CASCADE,
    user_id    INTEGER NOT NULL REFERENCES users (id),
    player_id  INTEGER NOT NULL REFERENCES players (id),
    status     TEXT NOT NULL CHECK (status IN ('pending', 'approved', 'rejected')),
    created_at TEXT NOT NULL,
    decided_at TEXT,
    PRIMARY KEY (season_id, user_id)
);

CREATE UNIQUE INDEX IF NOT EXISTS tavern_guests_player ON tavern_guests (player_id);
