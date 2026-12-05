-- MVP polls: docs/league_rules.md (MVP); engine: internal/mvp. Results open
-- the polls by themselves (mvp.Sync): no admin action.

-- One poll per subject: a series, a round or the season. A poll voided
-- because its subject changed while it was open, or lost its result, is
-- kept but never shown or counted; the subject may then get a new poll.
CREATE TABLE mvp_polls (
    id        INTEGER PRIMARY KEY,
    season_id INTEGER NOT NULL REFERENCES seasons (id) ON DELETE CASCADE,
    scope     TEXT NOT NULL CHECK (scope IN ('series', 'round', 'season')),
    series_id INTEGER REFERENCES series (id) ON DELETE CASCADE, -- series scope only
    stage_id  INTEGER REFERENCES stages (id) ON DELETE CASCADE, -- round scope only
    -- JSON array of the IDs of the teams whose players are candidates,
    -- ascending. Another set while the poll is open voids it.
    teams     TEXT NOT NULL,
    opened_at TEXT NOT NULL,
    closes_at TEXT NOT NULL,
    voided_at TEXT,
    CHECK ((scope = 'series') = (series_id IS NOT NULL)),
    CHECK ((scope = 'round') = (stage_id IS NOT NULL))
);

CREATE INDEX mvp_polls_season ON mvp_polls (season_id);
CREATE UNIQUE INDEX mvp_polls_live_series ON mvp_polls (series_id) WHERE voided_at IS NULL;
CREATE UNIQUE INDEX mvp_polls_live_round ON mvp_polls (stage_id) WHERE voided_at IS NULL;
CREATE UNIQUE INDEX mvp_polls_live_season ON mvp_polls (season_id) WHERE scope = 'season' AND voided_at IS NULL;

-- The ballot, fixed when the poll opens: the approved roster entries of the
-- poll's teams, each with the team the player played for.
CREATE TABLE mvp_candidates (
    poll_id   INTEGER NOT NULL REFERENCES mvp_polls (id) ON DELETE CASCADE,
    player_id INTEGER NOT NULL REFERENCES players (id),
    team_id   INTEGER NOT NULL REFERENCES teams (id),
    PRIMARY KEY (poll_id, player_id)
);

-- One vote per user per poll, replaced when the user changes it.
CREATE TABLE mvp_votes (
    poll_id   INTEGER NOT NULL,
    user_id   INTEGER NOT NULL REFERENCES users (id),
    player_id INTEGER NOT NULL,
    voted_at  TEXT NOT NULL,
    PRIMARY KEY (poll_id, user_id),
    FOREIGN KEY (poll_id, player_id) REFERENCES mvp_candidates (poll_id, player_id) ON DELETE CASCADE
);
