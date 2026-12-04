-- Riot accounts, the player approval flow and ranked data collection.
-- Spec: docs/league_rules.md (Player registration, Player cards), docs/riot_data.md.

ALTER TABLE players ADD COLUMN riot_game_name TEXT;
ALTER TABLE players ADD COLUMN riot_tag_line TEXT;
ALTER TABLE players ADD COLUMN puuid TEXT;
CREATE UNIQUE INDEX players_puuid ON players (puuid) WHERE puuid IS NOT NULL;

-- Players a president proposes stay pending until an admin approves them.
-- Riot data is collected only for approved players.
ALTER TABLE roster_entries ADD COLUMN status TEXT NOT NULL DEFAULT 'approved'
    CHECK (status IN ('pending', 'approved'));

-- match-v5 details as gzip-compressed JSON, shared by every player in the game.
CREATE TABLE riot_matches (
    match_id      TEXT PRIMARY KEY,
    queue_id      INTEGER NOT NULL,
    game_start    TEXT NOT NULL,
    game_duration INTEGER NOT NULL,
    remake        INTEGER NOT NULL CHECK (remake IN (0, 1)),
    data          BLOB NOT NULL,
    fetched_at    TEXT NOT NULL
);

-- Match IDs discovered per account; the detail may not be fetched yet.
CREATE TABLE player_matches (
    puuid    TEXT NOT NULL,
    match_id TEXT NOT NULL,
    queue_id INTEGER NOT NULL,
    PRIMARY KEY (puuid, match_id)
);

CREATE INDEX player_matches_match ON player_matches (match_id);

-- Set once an account's queue history was paged back to the API horizon;
-- later runs only page until they reach a known match.
CREATE TABLE match_backfills (
    puuid        TEXT NOT NULL,
    queue_id     INTEGER NOT NULL,
    completed_at TEXT NOT NULL,
    PRIMARY KEY (puuid, queue_id)
);

-- league-v4 keeps no history, so we snapshot it ourselves.
CREATE TABLE rank_snapshots (
    puuid         TEXT NOT NULL,
    queue_type    TEXT NOT NULL,
    tier          TEXT NOT NULL,
    division      TEXT NOT NULL,
    league_points INTEGER NOT NULL,
    wins          INTEGER NOT NULL,
    losses        INTEGER NOT NULL,
    taken_at      TEXT NOT NULL,
    PRIMARY KEY (puuid, queue_type, taken_at)
);
