# Moves league players' Riot data from the PUUIDs of one API key to those
# of another (Riot encrypts PUUIDs per application). Rows are re-keyed, the
# stored match JSON is rewritten, derived card rows are dropped so the
# server derives them again at start.
#
#   python rekey.py <league.db> <map.json>
#   map.json: [{"nickname": "...", "old": "<puuid>", "new": "<puuid>"}, ...]
#
# Run on a copy first; stop the server before running on a live database.
import gzip, json, sqlite3, sys

db, mapping = sys.argv[1], sys.argv[2]
pairs = [p for p in json.load(open(mapping)) if p['old'] and p['new'] and p['old'] != p['new']]
c = sqlite3.connect(db)
tables = [r[0] for r in c.execute("SELECT name FROM sqlite_master WHERE type='table'")]
with_puuid = [t for t in tables if any(col[1] == 'puuid' for col in c.execute(f'PRAGMA table_info({t})'))]
derived = [t for t in ('card_games', 'card_game_details', 'card_timelines') if t in tables]
moved = [t for t in with_puuid if t not in derived and t != 'players']
with c:
    rewritten = 0
    for p in pairs:
        old, new = p['old'], p['new']
        ids = [r[0] for r in c.execute('SELECT DISTINCT match_id FROM player_matches WHERE puuid IN (?, ?)', (old, new))]
        for mid in ids:
            row = c.execute('SELECT data FROM riot_matches WHERE match_id = ?', (mid,)).fetchone()
            if not row:
                continue
            raw = gzip.decompress(row[0])
            if old.encode() in raw:
                c.execute('UPDATE riot_matches SET data = ? WHERE match_id = ?',
                          (gzip.compress(raw.replace(old.encode(), new.encode())), mid))
                rewritten += 1
        for t in moved:
            c.execute(f'UPDATE OR IGNORE {t} SET puuid = ? WHERE puuid = ?', (new, old))
            c.execute(f'DELETE FROM {t} WHERE puuid = ?', (old,))
        for t in derived:
            c.execute(f'DELETE FROM {t} WHERE puuid IN (?, ?)', (old, new))
        n = c.execute('SELECT count(*) FROM player_matches WHERE puuid = ?', (new,)).fetchone()[0]
        print(f"{p['nickname']:9} matches {n}")
    print('tables moved:', ', '.join(moved))
    print('match JSON rewritten:', rewritten)
