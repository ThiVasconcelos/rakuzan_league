-- A team's image (docs/league_rules.md, Team images): the PNG an admin
-- uploaded, as the server re-encoded it — only its pixels, at most 512×512.
-- Kept here so backups carry it; the images never go into the repository.
-- version is a hash of png: the image's URL carries it, so a browser keeps
-- the image for good and a new upload is a new URL. Removing the image
-- deletes the row; the team's tags show its letters again.
-- version comes before png: the season's team list reads version alone,
-- and a column after a large BLOB costs a walk through its overflow pages.
CREATE TABLE IF NOT EXISTS team_logos (
    team_id INTEGER PRIMARY KEY REFERENCES teams (id) ON DELETE CASCADE,
    version TEXT NOT NULL,
    png     BLOB NOT NULL
);
