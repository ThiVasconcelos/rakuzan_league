-- Ways into the league and onto a player: docs/league_rules.md (Player
-- registration, Linking a Discord account to a player). Every entry needs
-- an admin, except a claim proven by the profile icon check.

-- A signed-in user asking to be linked to a rostered player ("this is me").
CREATE TABLE player_claims (
    id              INTEGER PRIMARY KEY,
    user_id         INTEGER NOT NULL REFERENCES users (id),
    player_id       INTEGER NOT NULL REFERENCES players (id),
    status          TEXT NOT NULL DEFAULT 'pending'
                    CHECK (status IN ('pending', 'approved', 'rejected', 'cancelled')),
    method          TEXT CHECK (method IN ('admin', 'icon')), -- how it was approved
    icon_id         INTEGER,                                  -- the icon check's challenge
    icon_expires_at TEXT,
    created_at      TEXT NOT NULL,
    decided_at      TEXT,
    decided_by      INTEGER REFERENCES users (id)             -- NULL for the icon check
);

CREATE UNIQUE INDEX player_claims_one_pending_per_user ON player_claims (user_id) WHERE status = 'pending';
CREATE INDEX player_claims_player ON player_claims (player_id);

-- Free agents of a season. Approved ones are on the public board and are
-- collected from Riot; 'signed' once a team signs them.
CREATE TABLE free_agents (
    season_id  INTEGER NOT NULL REFERENCES seasons (id) ON DELETE CASCADE,
    player_id  INTEGER NOT NULL REFERENCES players (id),
    user_id    INTEGER REFERENCES users (id), -- who registered, when self-registered
    status     TEXT NOT NULL DEFAULT 'pending'
               CHECK (status IN ('pending', 'approved', 'rejected', 'signed')),
    created_at TEXT NOT NULL,
    decided_at TEXT,
    PRIMARY KEY (season_id, player_id)
);

-- A president signing a free agent: pending while the competition runs.
CREATE TABLE signings (
    id         INTEGER PRIMARY KEY,
    season_id  INTEGER NOT NULL REFERENCES seasons (id) ON DELETE CASCADE,
    player_id  INTEGER NOT NULL REFERENCES players (id),
    team_id    INTEGER NOT NULL REFERENCES teams (id) ON DELETE CASCADE,
    user_id    INTEGER NOT NULL REFERENCES users (id), -- the president
    status     TEXT NOT NULL DEFAULT 'pending'
               CHECK (status IN ('pending', 'approved', 'rejected', 'cancelled')),
    created_at TEXT NOT NULL,
    decided_at TEXT,
    decided_by INTEGER REFERENCES users (id)
);

CREATE UNIQUE INDEX signings_one_pending_per_player ON signings (season_id, player_id) WHERE status = 'pending';

-- A captain applying with a new team and its players.
CREATE TABLE team_applications (
    id         INTEGER PRIMARY KEY,
    season_id  INTEGER NOT NULL REFERENCES seasons (id) ON DELETE CASCADE,
    user_id    INTEGER NOT NULL REFERENCES users (id), -- the captain
    tag        TEXT NOT NULL,
    name       TEXT NOT NULL,
    color      TEXT NOT NULL,
    players    TEXT NOT NULL, -- JSON array of {"nickname", "riotId", "position"}
    status     TEXT NOT NULL DEFAULT 'pending'
               CHECK (status IN ('pending', 'approved', 'rejected', 'cancelled')),
    created_at TEXT NOT NULL,
    decided_at TEXT,
    decided_by INTEGER REFERENCES users (id)
);
