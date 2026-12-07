-- A provisional Nota Rakuzan set by an admin (docs/league_rules.md, Card
-- images and grades; the user, 2026-12-06): shown on the player's card
-- only while they have no championship game this season. 55–99, the
-- Nota's own range. Removing it deletes the row.
CREATE TABLE IF NOT EXISTS player_grades (
    player_id INTEGER PRIMARY KEY REFERENCES players (id) ON DELETE CASCADE,
    grade     INTEGER NOT NULL CHECK (grade BETWEEN 55 AND 99),
    set_by    INTEGER REFERENCES users (id) ON DELETE SET NULL,
    set_at    TEXT NOT NULL
);
