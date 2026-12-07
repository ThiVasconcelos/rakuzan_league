-- House odds (docs/tavern.md, Bets; the user, 2026-12-07): a bet carries
-- the odds it was placed at, in hundredths (190 = 1.90×), and settling
-- pays stake × odds from the house; the losing stakes go to the alley
-- pot. Bets placed before this (pari-mutuel) get even odds with the
-- house's margin, 1.90, so every row settles the same way.

ALTER TABLE bets ADD COLUMN odds INTEGER NOT NULL DEFAULT 0 CHECK (odds >= 0);

UPDATE bets SET odds = 190 WHERE odds = 0;
