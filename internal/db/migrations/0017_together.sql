-- "Played together" (docs/players.md, Stats views — item 6): a player
-- chooses to show the league players they queued ranked games with. It
-- shows only between two players who both chose it, since it reveals who
-- someone plays with. Off by default.
ALTER TABLE players ADD COLUMN shares_teammates INTEGER NOT NULL DEFAULT 0 CHECK (shares_teammates IN (0, 1));
