-- Lucky tickets (docs/tavern.md, Currency and Lucky tickets; the user,
-- 2026-12-05/06): Krakens buy tickets with a lucky number once the admin
-- opens the sale; whoever played the championship gets one for free.

-- SQLite cannot widen a CHECK: the ledger is rebuilt with the 'ticket'
-- kind (the player's cost of a purchase). Rows keep their ids.
CREATE TABLE ledger_new (
    id         INTEGER PRIMARY KEY,
    player_id  INTEGER REFERENCES players (id),
    season_id  INTEGER NOT NULL REFERENCES seasons (id) ON DELETE CASCADE,
    stage_id   INTEGER REFERENCES stages (id),
    series_id  INTEGER REFERENCES series (id),
    kind       TEXT NOT NULL CHECK (kind IN ('grant', 'stake', 'payout', 'refund', 'fine',
                   'pot_payout', 'loan', 'loan_repayment', 'alms',
                   'slot_spin', 'slot_win', 'slot_loss', 'jackpot', 'ticket')),
    amount     INTEGER NOT NULL CHECK (amount <> 0),
    reverses   INTEGER REFERENCES ledger_new (id) ON DELETE CASCADE,
    created_at TEXT NOT NULL,
    CHECK (player_id IS NOT NULL OR kind IN ('fine', 'payout', 'pot_payout', 'jackpot'))
);

INSERT INTO ledger_new (id, player_id, season_id, stage_id, series_id, kind, amount, reverses, created_at)
SELECT id, player_id, season_id, stage_id, series_id, kind, amount, reverses, created_at FROM ledger;

DROP TRIGGER IF EXISTS ledger_append_only;
DROP TABLE ledger;
ALTER TABLE ledger_new RENAME TO ledger;

CREATE INDEX ledger_player ON ledger (player_id, season_id);
CREATE INDEX ledger_series ON ledger (series_id);
CREATE UNIQUE INDEX ledger_one_grant ON ledger (player_id, season_id) WHERE kind = 'grant';
CREATE UNIQUE INDEX ledger_one_alms ON ledger (player_id, stage_id) WHERE kind = 'alms';
CREATE UNIQUE INDEX ledger_reversed_once ON ledger (reverses) WHERE reverses IS NOT NULL;

CREATE TRIGGER ledger_append_only BEFORE UPDATE ON ledger
BEGIN
    SELECT RAISE(ABORT, 'ledger rows are never updated');
END;

-- The sale: open or closed per season, flipped by an admin.
CREATE TABLE IF NOT EXISTS tavern_ticket_sales (
    season_id  INTEGER PRIMARY KEY REFERENCES seasons (id) ON DELETE CASCADE,
    open       INTEGER NOT NULL DEFAULT 0 CHECK (open IN (0, 1)),
    updated_at TEXT NOT NULL
);

-- Every ticket: its lucky number (unique in the season), who holds it,
-- whether it was the free one for playing the championship.
CREATE TABLE IF NOT EXISTS tavern_tickets (
    id         INTEGER PRIMARY KEY,
    season_id  INTEGER NOT NULL REFERENCES seasons (id) ON DELETE CASCADE,
    player_id  INTEGER NOT NULL REFERENCES players (id),
    number     INTEGER NOT NULL,
    guaranteed INTEGER NOT NULL DEFAULT 0 CHECK (guaranteed IN (0, 1)),
    created_at TEXT NOT NULL,
    UNIQUE (season_id, number)
);

CREATE INDEX IF NOT EXISTS tavern_tickets_player ON tavern_tickets (season_id, player_id);
CREATE UNIQUE INDEX IF NOT EXISTS tavern_tickets_one_guaranteed ON tavern_tickets (season_id, player_id) WHERE guaranteed = 1;
