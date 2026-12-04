-- The tavern: the betting satire. Spec: docs/tavern.md; engine: internal/bets.
--
-- League rows the tavern references (teams, series, stages) cannot be deleted
-- while it does; deleting the season removes everything at once.

-- Every Kraken movement. Rows are only ever inserted: a correction is a new
-- row that reverses an old one. A balance is the sum of a player's rows in a
-- season; rows without a player belong to the alley pot, which spans seasons.
CREATE TABLE ledger (
    id         INTEGER PRIMARY KEY,
    player_id  INTEGER REFERENCES players (id),
    season_id  INTEGER NOT NULL REFERENCES seasons (id) ON DELETE CASCADE,
    stage_id   INTEGER REFERENCES stages (id), -- alms only
    series_id  INTEGER REFERENCES series (id),
    kind       TEXT NOT NULL CHECK (kind IN ('grant', 'stake', 'payout', 'refund', 'fine',
                   'pot_payout', 'loan', 'loan_repayment', 'alms')),
    amount     INTEGER NOT NULL CHECK (amount <> 0),
    reverses   INTEGER REFERENCES ledger (id) ON DELETE CASCADE,
    created_at TEXT NOT NULL,
    CHECK (player_id IS NOT NULL OR kind IN ('fine', 'payout', 'pot_payout'))
);

CREATE INDEX ledger_player ON ledger (player_id, season_id);
CREATE INDEX ledger_series ON ledger (series_id);
CREATE UNIQUE INDEX ledger_one_grant ON ledger (player_id, season_id) WHERE kind = 'grant';
CREATE UNIQUE INDEX ledger_one_alms ON ledger (player_id, stage_id) WHERE kind = 'alms';
CREATE UNIQUE INDEX ledger_reversed_once ON ledger (reverses) WHERE reverses IS NOT NULL;

CREATE TRIGGER ledger_append_only BEFORE UPDATE ON ledger
BEGIN
    SELECT RAISE(ABORT, 'ledger rows are never updated');
END;

-- Every bet placed on a series, one row per change while the window is open;
-- a player's latest row is their bet. Settlement counts each bet as it stood
-- before the window closed, so a change placed after an agreed time that was
-- recorded late does not count.
CREATE TABLE bets (
    id        INTEGER PRIMARY KEY,
    player_id INTEGER NOT NULL REFERENCES players (id),
    series_id INTEGER NOT NULL REFERENCES series (id) ON DELETE CASCADE,
    team_id   INTEGER NOT NULL REFERENCES teams (id),
    stake     INTEGER NOT NULL CHECK (stake > 0),
    placed_at TEXT NOT NULL
);

CREATE INDEX bets_player ON bets (player_id, series_id);
CREATE INDEX bets_series ON bets (series_id, player_id);

-- A series' book: opened when a Sync first sees it taking bets, closed once
-- its window shut and Sivir collected the fines (only if it opened), settled
-- for a winner, both sides and the window close bets counted until. When any
-- of them changes, the settlement is reversed and made again.
CREATE TABLE bet_series (
    series_id  INTEGER PRIMARY KEY REFERENCES series (id) ON DELETE CASCADE,
    opened_at  TEXT,
    closed_at  TEXT,
    winner_id  INTEGER REFERENCES teams (id),
    team_a_id  INTEGER REFERENCES teams (id),
    team_b_id  INTEGER REFERENCES teams (id),
    bets_until TEXT,
    settled_at TEXT,
    CHECK (settled_at IS NULL OR closed_at IS NOT NULL),
    CHECK ((settled_at IS NULL) = (winner_id IS NULL)
       AND (settled_at IS NULL) = (team_a_id IS NULL)
       AND (settled_at IS NULL) = (team_b_id IS NULL)
       AND (settled_at IS NULL) = (bets_until IS NULL))
);

-- Vel'Koz's loans; owed is repaid from the borrower's next payouts.
CREATE TABLE loans (
    id         INTEGER PRIMARY KEY,
    player_id  INTEGER NOT NULL REFERENCES players (id),
    season_id  INTEGER NOT NULL REFERENCES seasons (id) ON DELETE CASCADE,
    owed       INTEGER NOT NULL CHECK (owed >= 0),
    created_at TEXT NOT NULL
);

-- Ledger rows to show the player the next time they open the bet screen,
-- e.g. Sivir's fines.
CREATE TABLE notifications (
    ledger_id INTEGER PRIMARY KEY REFERENCES ledger (id) ON DELETE CASCADE,
    seen_at   TEXT
);
