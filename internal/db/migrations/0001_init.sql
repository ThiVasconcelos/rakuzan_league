-- Dates are YYYY-MM-DD in the season's timezone; instants are RFC 3339 UTC.

CREATE TABLE seasons (
    id          INTEGER PRIMARY KEY,
    slug        TEXT NOT NULL UNIQUE,
    name        TEXT NOT NULL,
    timezone    TEXT NOT NULL,
    reserve_day TEXT
);

CREATE TABLE season_breaks (
    id        INTEGER PRIMARY KEY,
    season_id INTEGER NOT NULL REFERENCES seasons (id) ON DELETE CASCADE,
    starts_on TEXT NOT NULL,
    ends_on   TEXT NOT NULL
);

CREATE TABLE teams (
    id        INTEGER PRIMARY KEY,
    season_id INTEGER NOT NULL REFERENCES seasons (id) ON DELETE CASCADE,
    tag       TEXT NOT NULL,
    name      TEXT NOT NULL,
    color     TEXT NOT NULL,
    UNIQUE (season_id, tag)
);

CREATE TABLE players (
    id       INTEGER PRIMARY KEY,
    nickname TEXT NOT NULL UNIQUE COLLATE NOCASE
);

CREATE TABLE roster_entries (
    team_id      INTEGER NOT NULL REFERENCES teams (id) ON DELETE CASCADE,
    player_id    INTEGER NOT NULL REFERENCES players (id),
    position     TEXT CHECK (position IN ('top', 'jungle', 'mid', 'bot', 'support', 'substitute')),
    is_president INTEGER NOT NULL DEFAULT 0 CHECK (is_president IN (0, 1)),
    PRIMARY KEY (team_id, player_id)
);

CREATE UNIQUE INDEX roster_entries_one_president ON roster_entries (team_id) WHERE is_president = 1;

-- A stage is one week, Monday to Sunday: rounds, semifinal, final.
CREATE TABLE stages (
    id        INTEGER PRIMARY KEY,
    season_id INTEGER NOT NULL REFERENCES seasons (id) ON DELETE CASCADE,
    kind      TEXT NOT NULL CHECK (kind IN ('round', 'semifinal', 'final')),
    number    INTEGER NOT NULL,
    best_of   INTEGER NOT NULL CHECK (best_of IN (1, 3, 5)),
    starts_on TEXT NOT NULL,
    UNIQUE (season_id, kind, number)
);

-- Playoff teams stay NULL until the bracket is resolved.
CREATE TABLE series (
    id           INTEGER PRIMARY KEY,
    stage_id     INTEGER NOT NULL REFERENCES stages (id) ON DELETE CASCADE,
    team_a_id    INTEGER REFERENCES teams (id),
    team_b_id    INTEGER REFERENCES teams (id),
    scheduled_at TEXT,
    score_a      INTEGER,
    score_b      INTEGER,
    walkover     INTEGER NOT NULL DEFAULT 0 CHECK (walkover IN (0, 1)),
    CHECK ((score_a IS NULL) = (score_b IS NULL)),
    CHECK (team_a_id IS NULL OR team_a_id <> team_b_id)
);

CREATE INDEX series_stage ON series (stage_id);
