-- Gnar Fu's ranking (docs/arena.md, milestone 2): each match keeps every
-- player's kills, so the lobby can rank wins, losses, kills and Krakens
-- won and lost per player. A JSON object {player id: kills}; the matches
-- from before carry none.

ALTER TABLE arena_matches ADD COLUMN kills TEXT NOT NULL DEFAULT '{}';
