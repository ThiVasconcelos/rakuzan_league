-- Championship games and who played them, for the player card's
-- championship view and the Nota Rakuzan (docs/riot_data.md, "Card
-- scoring v2"). A game never changes the series result
-- (docs/league_rules.md, Results). match_id NULL: a scoreboard an admin
-- typed; set: an attached Riot match (a tournament-code game; our key
-- cannot see plain custom games). Who entered it: the audit log.
CREATE TABLE IF NOT EXISTS series_games (
    id             INTEGER PRIMARY KEY,
    series_id      INTEGER NOT NULL REFERENCES series (id) ON DELETE CASCADE,
    number         INTEGER NOT NULL CHECK (number BETWEEN 1 AND 5),
    match_id       TEXT UNIQUE,
    blue_team_id   INTEGER NOT NULL REFERENCES teams (id),
    winner_team_id INTEGER NOT NULL REFERENCES teams (id),
    duration       INTEGER NOT NULL CHECK (duration BETWEEN 600 AND 5400), -- seconds
    played_at      TEXT NOT NULL,                                            -- RFC 3339 UTC
    UNIQUE (series_id, number)
);

-- One line per player and game; both sources fill the scoreboard columns.
-- kill_participation and damage_share are fractions (0-1) of the team's
-- totals, NULL when the team total is 0. puuid: the account that played
-- an attached Riot game (joins card_games); NULL in a typed scoreboard.
CREATE TABLE IF NOT EXISTS series_game_players (
    game_id            INTEGER NOT NULL REFERENCES series_games (id) ON DELETE CASCADE,
    player_id          INTEGER NOT NULL REFERENCES players (id),
    team_id            INTEGER NOT NULL REFERENCES teams (id),
    position           TEXT NOT NULL CHECK (position IN ('top', 'jungle', 'mid', 'bot', 'support')),
    champion_id        INTEGER NOT NULL,
    puuid              TEXT,
    kills              INTEGER NOT NULL CHECK (kills >= 0),
    deaths             INTEGER NOT NULL CHECK (deaths >= 0),
    assists            INTEGER NOT NULL CHECK (assists >= 0),
    cs                 INTEGER NOT NULL CHECK (cs >= 0),
    gold               INTEGER NOT NULL CHECK (gold >= 0),
    damage             INTEGER NOT NULL CHECK (damage >= 0), -- to champions
    vision_score       INTEGER NOT NULL CHECK (vision_score >= 0),
    kill_participation REAL,
    damage_share       REAL,
    PRIMARY KEY (game_id, player_id),
    UNIQUE (game_id, team_id, position)
);

CREATE INDEX IF NOT EXISTS series_game_players_player ON series_game_players (player_id);
