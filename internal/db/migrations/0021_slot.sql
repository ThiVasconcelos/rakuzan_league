-- The slot machine (docs/tavern.md, Slot machine; the user, 2026-12-06):
-- new ledger kinds for its movements, and a record of every spin.

-- SQLite cannot widen a CHECK: the ledger is rebuilt with the new kinds —
-- the slot's spin (the player's cost), win and loss, and the jackpot pool
-- rows, which have no player and never count as the alley pot. Rows keep
-- their ids, so notifications and reversals still point right.
CREATE TABLE ledger_new (
    id         INTEGER PRIMARY KEY,
    player_id  INTEGER REFERENCES players (id),
    season_id  INTEGER NOT NULL REFERENCES seasons (id) ON DELETE CASCADE,
    stage_id   INTEGER REFERENCES stages (id), -- alms once took the stage; since 0021 they take none
    series_id  INTEGER REFERENCES series (id),
    kind       TEXT NOT NULL CHECK (kind IN ('grant', 'stake', 'payout', 'refund', 'fine',
                   'pot_payout', 'loan', 'loan_repayment', 'alms',
                   'slot_spin', 'slot_win', 'slot_loss', 'jackpot')),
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

-- Every spin: the reels as shown (three symbol names), the outcome drawn,
-- what it changed on the balance (the spin's cost included; 0 on a free
-- spin that paid nothing) and whether it was the day's free one. The
-- streak since the last win (the pity timer) and the stats hub read it.
CREATE TABLE IF NOT EXISTS slot_spins (
    id         INTEGER PRIMARY KEY,
    player_id  INTEGER NOT NULL REFERENCES players (id),
    season_id  INTEGER NOT NULL REFERENCES seasons (id) ON DELETE CASCADE,
    reels      TEXT NOT NULL,    -- JSON: ["velkoz", "gragas", "ball"]
    outcome    TEXT NOT NULL,    -- jackpot, big, mid, refund, lose, tax, sivir, none
    delta      INTEGER NOT NULL, -- the balance's change, cost included
    free       INTEGER NOT NULL CHECK (free IN (0, 1)),
    created_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS slot_spins_player ON slot_spins (player_id, season_id, id);
