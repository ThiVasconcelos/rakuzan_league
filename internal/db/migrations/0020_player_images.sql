-- A player's card image (docs/league_rules.md, Card images; asked by the
-- admins through the user, 2026-12-06): the PNG an admin uploaded, as the
-- server re-encoded it — its pixels, at most 1024×768 —, shown on the
-- player's card in place of the main champion's art. Kept here so backups
-- carry it; the images never go into the repository. version is a hash of
-- png: the image's URL carries it, so a browser keeps the image for good
-- and a new upload is a new URL. Removing the image deletes the row.
CREATE TABLE IF NOT EXISTS player_images (
    player_id INTEGER PRIMARY KEY REFERENCES players (id) ON DELETE CASCADE,
    version   TEXT NOT NULL,
    png       BLOB NOT NULL
);
