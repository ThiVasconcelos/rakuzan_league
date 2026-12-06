-- Slot machine coins and Rengar's free spins (docs/tavern.md, Slot machine;
-- the user, 2026-12-06): every spin records how many coins it played and
-- whether it was one of Rengar's bonus spins.
ALTER TABLE slot_spins ADD COLUMN coins INTEGER NOT NULL DEFAULT 1 CHECK (coins BETWEEN 1 AND 3);
ALTER TABLE slot_spins ADD COLUMN bonus INTEGER NOT NULL DEFAULT 0 CHECK (bonus IN (0, 1));

-- Weekly jackpots (the user, 2026-12-06: "jackpot da semana"): every
-- payout, with the week (its Monday 00:00, season time zone, as stored)
-- whose pot it took. A week's pot is claimed while it runs (and restarts)
-- or once it closed (then it leaves the queue).
CREATE TABLE IF NOT EXISTS slot_jackpots (
    id         INTEGER PRIMARY KEY,
    season_id  INTEGER NOT NULL REFERENCES seasons (id) ON DELETE CASCADE,
    player_id  INTEGER NOT NULL REFERENCES players (id),
    week       TEXT NOT NULL,
    amount     INTEGER NOT NULL,
    paid_at    TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS slot_jackpots_week ON slot_jackpots (season_id, week, paid_at);
