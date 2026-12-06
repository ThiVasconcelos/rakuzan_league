-- Tournament codes and the admin's test games: docs/riot_data.md,
-- "Tournament codes". Code: internal/tournament. mode 'stub' rows come
-- from Riot's tournament-stub-v5 (fake codes, no lobby), 'real' ones from
-- tournament-v5, so stub ids never serve real use.

-- A provider per mode and callback URL (PUBLIC_URL + the callback path):
-- a new PUBLIC_URL registers a new provider.
CREATE TABLE IF NOT EXISTS tournament_providers (
    mode         TEXT NOT NULL CHECK (mode IN ('stub', 'real')),
    callback_url TEXT NOT NULL,
    provider_id  INTEGER NOT NULL,
    created_at   TEXT NOT NULL,
    PRIMARY KEY (mode, callback_url)
);

-- A tournament per provider and name: the season's ("Rakuzan League
-- 2026/27") and the test games' one.
CREATE TABLE IF NOT EXISTS tournaments (
    mode          TEXT NOT NULL CHECK (mode IN ('stub', 'real')),
    provider_id   INTEGER NOT NULL,
    name          TEXT NOT NULL,
    tournament_id INTEGER NOT NULL,
    created_at    TEXT NOT NULL,
    PRIMARY KEY (mode, provider_id, name)
);

-- A game outside the season that an admin names to try the Riot pipeline.
-- Nothing reads these tables but the admin's test game routes: never the
-- standings, the cards, the Nota Rakuzan, the MVP or the tavern. The match
-- columns are set once a match is read into test_game_lines.
CREATE TABLE IF NOT EXISTS test_games (
    id          INTEGER PRIMARY KEY,
    name        TEXT NOT NULL,
    created_by  INTEGER NOT NULL REFERENCES users (id),
    created_at  TEXT NOT NULL,
    match_id    TEXT,
    queue_id    INTEGER,
    duration    INTEGER, -- seconds
    blue_won    INTEGER CHECK (blue_won IN (0, 1)),
    played_at   TEXT,    -- RFC 3339 UTC
    attached_at TEXT
);

-- The two sides an admin names, up to five each: a league player, or the
-- Riot ID of someone outside the league. puuid is a Riot ID's account,
-- resolved when a code is made or a match is read.
CREATE TABLE IF NOT EXISTS test_game_sides (
    test_game_id INTEGER NOT NULL REFERENCES test_games (id) ON DELETE CASCADE,
    side         INTEGER NOT NULL CHECK (side IN (1, 2)),
    slot         INTEGER NOT NULL CHECK (slot BETWEEN 1 AND 5),
    player_id    INTEGER REFERENCES players (id),
    riot_id      TEXT, -- Name#TAG
    puuid        TEXT,
    PRIMARY KEY (test_game_id, side, slot),
    CHECK ((player_id IS NULL) <> (riot_id IS NULL))
);

-- The lines of the test game's match for league players and the people
-- its sides name; anyone else counts only in the side totals. Columns of
-- series_game_players: the shares are fractions (0-1) of the side's
-- totals, NULL when the total is 0; position '' when the match gave none.
CREATE TABLE IF NOT EXISTS test_game_lines (
    test_game_id       INTEGER NOT NULL REFERENCES test_games (id) ON DELETE CASCADE,
    puuid              TEXT NOT NULL,
    blue               INTEGER NOT NULL CHECK (blue IN (0, 1)),
    position           TEXT NOT NULL,
    champion_id        INTEGER NOT NULL,
    kills              INTEGER NOT NULL,
    deaths             INTEGER NOT NULL,
    assists            INTEGER NOT NULL,
    cs                 INTEGER NOT NULL,
    gold               INTEGER NOT NULL,
    damage             INTEGER NOT NULL, -- to champions
    vision_score       INTEGER NOT NULL,
    kill_participation REAL,
    damage_share       REAL,
    PRIMARY KEY (test_game_id, puuid)
);

-- One code per series game, or per test game; regenerating keeps the old
-- one. callback_at: Riot's latest callback naming the code (never trusted:
-- it opens a 20-minute watch). checked_at: when Riot was last asked about
-- the code's games.
CREATE TABLE IF NOT EXISTS tournament_codes (
    code           TEXT PRIMARY KEY,
    mode           TEXT NOT NULL CHECK (mode IN ('stub', 'real')),
    tournament_id  INTEGER NOT NULL,
    series_id      INTEGER REFERENCES series (id) ON DELETE CASCADE,
    game_number    INTEGER CHECK (game_number BETWEEN 1 AND 5),
    test_game_id   INTEGER REFERENCES test_games (id) ON DELETE CASCADE,
    created_by     INTEGER NOT NULL REFERENCES users (id),
    created_at     TEXT NOT NULL,
    callback_at    TEXT,
    checked_at     TEXT,
    CHECK ((series_id IS NULL) = (game_number IS NULL)),
    CHECK ((series_id IS NULL) <> (test_game_id IS NULL))
);

-- Every game Riot played with a code, its match-v5 detail checked to carry
-- the code: a lobby can host more than one game (a remake's replay, "play
-- again" for the next game). complete 0: a remake, an unfinished game, one
-- outside 10-90 minutes or off Summoner's Rift, never attached.
-- winner_team_id: the series team that won it, a suggestion, never the
-- series result. attached_at: the game became a series game or its test
-- game's match; that happens once, so an admin's later change stands.
CREATE TABLE IF NOT EXISTS tournament_code_games (
    code           TEXT NOT NULL REFERENCES tournament_codes (code) ON DELETE CASCADE,
    match_id       TEXT NOT NULL,
    played_at      TEXT NOT NULL, -- game start, RFC 3339 UTC
    complete       INTEGER NOT NULL CHECK (complete IN (0, 1)),
    winner_team_id INTEGER REFERENCES teams (id),
    attached_at    TEXT,
    PRIMARY KEY (code, match_id)
);

CREATE INDEX IF NOT EXISTS tournament_codes_series ON tournament_codes (series_id, game_number);
CREATE INDEX IF NOT EXISTS tournament_codes_test_game ON tournament_codes (test_game_id);
