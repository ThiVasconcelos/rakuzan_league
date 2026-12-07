-- An admin's provisional grade runs 0–99, not only the computed Nota's
-- 55–99 (docs/league_rules.md, Card images and grades; the user,
-- 2026-12-07: "permita as notas temporárias que o admin bota ser de
-- 0-99"). SQLite cannot alter a CHECK: the table is rebuilt, rows kept.
CREATE TABLE player_grades_new (
    player_id INTEGER PRIMARY KEY REFERENCES players (id) ON DELETE CASCADE,
    grade     INTEGER NOT NULL CHECK (grade BETWEEN 0 AND 99),
    set_by    INTEGER REFERENCES users (id) ON DELETE SET NULL,
    set_at    TEXT NOT NULL
);
INSERT INTO player_grades_new (player_id, grade, set_by, set_at)
    SELECT player_id, grade, set_by, set_at FROM player_grades;
DROP TABLE player_grades;
ALTER TABLE player_grades_new RENAME TO player_grades;
