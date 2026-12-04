-- Player card inputs: one row per account and stored match, derived from
-- riot_matches by internal/cards so a card never parses the raw JSON.
-- Formulas: docs/riot_data.md, "Card formulas".

CREATE TABLE card_games (
    puuid         TEXT NOT NULL,
    match_id      TEXT NOT NULL,
    -- cards.formulaVersion that derived the row; older rows are derived again.
    version       INTEGER NOT NULL,
    queue_id      INTEGER NOT NULL,
    -- 0: a remake, an unfinished game or an account missing from the game.
    -- Every column below is NULL then.
    usable        INTEGER NOT NULL CHECK (usable IN (0, 1)),
    position      TEXT CHECK (position IN ('top', 'jungle', 'mid', 'bot', 'support')),
    champion_id   INTEGER,
    champion_name TEXT,
    win           INTEGER CHECK (win IN (0, 1)),
    time_played   INTEGER,
    kills         INTEGER,
    deaths        INTEGER,
    assists       INTEGER,
    cs            INTEGER,
    penta_kills   INTEGER,
    -- Per-game radar metrics; NULL when a challenges key was missing.
    takedowns_per_min         REAL,
    kill_participation        REAL,
    damage_per_min            REAL,
    damage_share              REAL,
    deaths_per_min            REAL,
    dead_share                REAL,
    cs_per_min                REAL,
    gold_per_min              REAL,
    vision_per_min            REAL,
    control_wards_per_min     REAL,
    wards_killed_per_min      REAL,
    cs_at_10                  REAL,
    max_cs_lead               REAL,
    laning_lead               REAL,
    skillshots_hit_per_min    REAL,
    early_skillshots_hit      REAL,
    skillshots_dodged_per_min REAL,
    quick_dodges_per_min      REAL,
    PRIMARY KEY (puuid, match_id)
);

-- Every card counts the games of each league player by queue and position
-- to find the peers it compares with; this index answers that alone.
CREATE INDEX card_games_position ON card_games (puuid, queue_id, position) WHERE usable = 1;
