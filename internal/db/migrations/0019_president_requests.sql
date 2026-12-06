-- The president panel's requests that an admin decides (docs/league_rules.md,
-- Panels; the user, 2026-12-06): a release — a president asking to drop a
-- player from their own roster — and a trade between two presidents, which
-- the other president answers first and the admin approves last.

CREATE TABLE IF NOT EXISTS roster_releases (
    id         INTEGER PRIMARY KEY,
    season_id  INTEGER NOT NULL REFERENCES seasons (id) ON DELETE CASCADE,
    team_id    INTEGER NOT NULL REFERENCES teams (id) ON DELETE CASCADE,
    player_id  INTEGER NOT NULL REFERENCES players (id),
    user_id    INTEGER NOT NULL REFERENCES users (id), -- the president
    status     TEXT NOT NULL DEFAULT 'pending'
               CHECK (status IN ('pending', 'approved', 'rejected', 'cancelled')),
    created_at TEXT NOT NULL,
    decided_at TEXT,
    decided_by INTEGER REFERENCES users (id)
);

CREATE UNIQUE INDEX IF NOT EXISTS roster_releases_one_pending ON roster_releases (team_id, player_id) WHERE status = 'pending';

-- offered: the from team's player; wanted: the to team's. pending: waiting
-- for the to team's president; accepted: waiting for the admin; declined by
-- that president; cancelled by the offering one; approved or rejected by the
-- admin.
CREATE TABLE IF NOT EXISTS trades (
    id                INTEGER PRIMARY KEY,
    season_id         INTEGER NOT NULL REFERENCES seasons (id) ON DELETE CASCADE,
    from_team_id      INTEGER NOT NULL REFERENCES teams (id) ON DELETE CASCADE,
    to_team_id        INTEGER NOT NULL REFERENCES teams (id) ON DELETE CASCADE,
    offered_player_id INTEGER NOT NULL REFERENCES players (id),
    wanted_player_id  INTEGER NOT NULL REFERENCES players (id),
    user_id           INTEGER NOT NULL REFERENCES users (id), -- the offering president
    status            TEXT NOT NULL DEFAULT 'pending'
                      CHECK (status IN ('pending', 'accepted', 'declined', 'cancelled', 'approved', 'rejected')),
    created_at        TEXT NOT NULL,
    answered_at       TEXT,
    answered_by       INTEGER REFERENCES users (id),
    decided_at        TEXT,
    decided_by        INTEGER REFERENCES users (id)
);

CREATE INDEX IF NOT EXISTS trades_season_status ON trades (season_id, status);
