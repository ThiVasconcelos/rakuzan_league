-- Withdrawn teams (docs/league_rules.md, Managing teams): a team removed
-- once it has a result keeps its row and its played results, its remaining
-- series become walkovers, and it stays in the standings marked withdrawn.
-- withdrawn_at is the instant (RFC 3339 UTC); NULL: the team plays.
ALTER TABLE teams ADD COLUMN withdrawn_at TEXT;
