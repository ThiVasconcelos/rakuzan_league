-- Every card counts the games of each league player by queue and position
-- to find the peers it compares with; this index answers that alone.
-- IF NOT EXISTS: an edit of 0004_cards.sql, since reverted, created it in
-- some development databases.
CREATE INDEX IF NOT EXISTS card_games_position ON card_games (puuid, queue_id, position) WHERE usable = 1;
