-- Stand-ins (docs/league_rules.md, Playing a series → Substitutes; the user,
-- 2026-12-13: "um jogador de fora ou de outro time pode completar desde que
-- não passe o peak elo; quem controla é o admin"): a game line may be a
-- registered player off the team's roster who filled in for that game
-- ("complete"). The roster does not change; the line counts for the team it
-- played for and on the player's own card.
ALTER TABLE series_game_players ADD COLUMN stand_in INTEGER NOT NULL DEFAULT 0 CHECK (stand_in IN (0, 1));
