-- Krakens in a trade (docs/league_rules.md, Trades; the user, 2026-12-09:
-- "incluir na troca oferta de Krakens, de quem envia a proposta"): the
-- offering president may add Krakens from their own wallet, held when the
-- offer goes out, paid to the other president when an admin approves, and
-- given back on a no, a cancel or a rejection. The ledger learns the kind
-- `trade`; SQLite cannot widen a CHECK, so it is rebuilt as 0024 did (rows
-- keep their ids).
CREATE TABLE ledger_new (
    id         INTEGER PRIMARY KEY,
    player_id  INTEGER REFERENCES players (id),
    season_id  INTEGER NOT NULL REFERENCES seasons (id) ON DELETE CASCADE,
    stage_id   INTEGER REFERENCES stages (id),
    series_id  INTEGER REFERENCES series (id),
    kind       TEXT NOT NULL CHECK (kind IN ('grant', 'stake', 'payout', 'refund', 'fine',
                   'pot_payout', 'loan', 'loan_repayment', 'alms',
                   'slot_spin', 'slot_win', 'slot_loss', 'jackpot', 'ticket',
                   'arena_entry', 'arena_pot', 'trade')),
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

-- The Krakens on offer and whose wallet they came from (the offering
-- president's player); 0 and NULL for a trade without them.
ALTER TABLE trades ADD COLUMN krakens INTEGER NOT NULL DEFAULT 0 CHECK (krakens >= 0);
ALTER TABLE trades ADD COLUMN payer_id INTEGER REFERENCES players (id);
