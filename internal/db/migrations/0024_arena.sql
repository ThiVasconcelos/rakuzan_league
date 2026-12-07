-- Gnar Fu, the arena (docs/arena.md): the ledger learns the entry fee and
-- the pot paid out. SQLite cannot widen a CHECK: the ledger is rebuilt
-- (as 0021 and 0023 did); rows keep their ids.
CREATE TABLE ledger_new (
    id         INTEGER PRIMARY KEY,
    player_id  INTEGER REFERENCES players (id),
    season_id  INTEGER NOT NULL REFERENCES seasons (id) ON DELETE CASCADE,
    stage_id   INTEGER REFERENCES stages (id),
    series_id  INTEGER REFERENCES series (id),
    kind       TEXT NOT NULL CHECK (kind IN ('grant', 'stake', 'payout', 'refund', 'fine',
                   'pot_payout', 'loan', 'loan_repayment', 'alms',
                   'slot_spin', 'slot_win', 'slot_loss', 'jackpot', 'ticket',
                   'arena_entry', 'arena_pot')),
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

-- Every match played: who was in, who won (NULL: a draw), the pot.
CREATE TABLE IF NOT EXISTS arena_matches (
    id         INTEGER PRIMARY KEY,
    season_id  INTEGER NOT NULL REFERENCES seasons (id) ON DELETE CASCADE,
    players    TEXT NOT NULL,            -- JSON: [player ids]
    winner_id  INTEGER REFERENCES players (id),
    pot        INTEGER NOT NULL,
    started_at TEXT NOT NULL,
    ended_at   TEXT NOT NULL
);
