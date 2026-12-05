-- The admin and president panels: docs/league_rules.md (Roles, Player
-- registration, Results). Code: internal/league/admin.go (series, audit),
-- internal/accounts/rosters.go (rosters, Riot IDs, signings).

-- A president's confirmation of their own series' agreed time or result.
-- When both presidents confirm the same value it is official at once and
-- both rows go; different values wait for an admin, whose decision clears
-- them too.
CREATE TABLE series_confirmations (
    series_id    INTEGER NOT NULL REFERENCES series (id) ON DELETE CASCADE,
    team_id      INTEGER NOT NULL REFERENCES teams (id) ON DELETE CASCADE,
    kind         TEXT NOT NULL CHECK (kind IN ('schedule', 'result')),
    scheduled_at TEXT,    -- kind schedule: RFC 3339 UTC
    score_a      INTEGER, -- kind result: as series.score_a / score_b
    score_b      INTEGER,
    user_id      INTEGER NOT NULL REFERENCES users (id), -- the president
    created_at   TEXT NOT NULL,
    PRIMARY KEY (series_id, team_id, kind),
    CHECK ((kind = 'schedule') = (scheduled_at IS NOT NULL)),
    CHECK ((kind = 'result') = (score_a IS NOT NULL AND score_b IS NOT NULL))
);

-- A president registering or correcting the Riot ID of a player on their
-- roster: pending until an admin approves it.
CREATE TABLE riot_id_requests (
    id             INTEGER PRIMARY KEY,
    player_id      INTEGER NOT NULL REFERENCES players (id),
    team_id        INTEGER NOT NULL REFERENCES teams (id) ON DELETE CASCADE,
    user_id        INTEGER NOT NULL REFERENCES users (id), -- the president
    riot_game_name TEXT NOT NULL,
    riot_tag_line  TEXT NOT NULL,
    puuid          TEXT, -- resolved when the Riot API is on
    status         TEXT NOT NULL DEFAULT 'pending'
                   CHECK (status IN ('pending', 'approved', 'rejected', 'cancelled')),
    created_at     TEXT NOT NULL,
    decided_at     TEXT,
    decided_by     INTEGER REFERENCES users (id)
);

CREATE UNIQUE INDEX riot_id_requests_one_pending ON riot_id_requests (player_id) WHERE status = 'pending';

-- Who proposed a pending roster entry, and when: a president. NULL for
-- entries an admin added or the seed created.
ALTER TABLE roster_entries ADD COLUMN proposed_by INTEGER REFERENCES users (id);
ALTER TABLE roster_entries ADD COLUMN proposed_at TEXT;

-- Every write from the admin and president panels: who, what, when.
CREATE TABLE audit_log (
    id         INTEGER PRIMARY KEY,
    season_id  INTEGER NOT NULL REFERENCES seasons (id) ON DELETE CASCADE,
    user_id    INTEGER NOT NULL REFERENCES users (id),
    action     TEXT NOT NULL, -- what was done, e.g. series.result, roster.add
    subject    TEXT NOT NULL, -- what it was done to, e.g. series:12, player:7
    detail     TEXT NOT NULL, -- JSON: the values written
    created_at TEXT NOT NULL
);

CREATE INDEX audit_log_season ON audit_log (season_id, id);
