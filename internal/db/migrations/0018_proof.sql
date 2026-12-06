-- Proof without a link (docs/league_rules.md, Linking a Discord account to
-- a player; the user, 2026-12-06): the icon check links at once only a
-- claim on a rostered player whose Riot account the league registered. Any
-- other claim — a free agent on the board, a rostered player whose Riot ID
-- the claimant supplied — and a free agent registration are *proven* by
-- it, and an admin still approves.

ALTER TABLE player_claims ADD COLUMN proven_at TEXT; -- the icon check passed, the admin still decides

-- The account a self-registered free agent claims, for their icon check:
-- on the registration, never on the player until an admin approves.
ALTER TABLE free_agents ADD COLUMN puuid TEXT;
ALTER TABLE free_agents ADD COLUMN icon_id INTEGER;
ALTER TABLE free_agents ADD COLUMN icon_expires_at TEXT;
ALTER TABLE free_agents ADD COLUMN proven_at TEXT;
