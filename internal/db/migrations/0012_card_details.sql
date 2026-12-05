-- The player card's details panel ("Mais detalhes"): per-game detail stats
-- and what a match-v5 timeline adds, both derived by internal/stats so a
-- request never parses raw JSON. Spec: docs/riot_data.md (Card scoring
-- v2: Details, Timelines). JSON rather than a column per stat, so a new
-- stat needs no migration; the radar inputs stay card_games columns.

-- One row per usable card_games row (account and stored match). stats is a
-- JSON object, stat key -> number; a key the game does not tell (a missing
-- challenges key) is absent, never 0.
CREATE TABLE IF NOT EXISTS card_game_details (
    puuid    TEXT NOT NULL,
    match_id TEXT NOT NULL,
    version  INTEGER NOT NULL, -- stats.detailsVersion that derived it; older rows are derived again
    stats    TEXT NOT NULL,
    PRIMARY KEY (puuid, match_id)
);

-- One row per league account in a match whose timeline was fetched; the raw
-- timeline (about 1 MB) is never kept. data is a JSON object (gold at 5 to
-- 30 minutes, lane differences at 10 and 15, early takedowns, kill / death /
-- assist map points); NULL when Riot has no timeline for the match. A row
-- of an older version is fetched again while the match is still in scope.
CREATE TABLE IF NOT EXISTS card_timelines (
    puuid    TEXT NOT NULL,
    match_id TEXT NOT NULL,
    version  INTEGER NOT NULL, -- stats.timelineVersion that extracted it
    data     TEXT,
    PRIMARY KEY (puuid, match_id)
);
