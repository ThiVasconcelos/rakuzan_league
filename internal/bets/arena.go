package bets

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/ThiVasconcelos/rakuzan_league/internal/league"
)

// Gnar Fu's money (docs/arena.md, Rooms and queues; the user, 2026-12-06):
// the queue is free and the winner gets Prize from the house; a player may
// enter with Kleptomancy instead — KleptoStake taken when the match
// starts, KleptoPrize if they win, nothing back if they lose, the stake
// back on a draw. The arena (internal/arena) calls Charge when a match
// starts and Settle when it ends, each one transaction.

var ErrArenaPlayers = errors.New("bets: an arena match needs two players or more")

// Entrant is a player in a match and how they entered: with Kleptomancy
// (a stake for a bigger prize), with Rengar's passive (a stake for a
// bounty per kill), both, or free.
type Entrant struct {
	Player int64
	Klepto bool
	Rengar bool
	Loot   int64 // Krakens picked up on the map during the match (Águas de Sentina's treasure), paid at the end
}

// stake is what the entrant pays as the match starts.
func (r ArenaRules) stake(en Entrant) int64 {
	var s int64
	if en.Klepto {
		s += r.KleptoStake
	}
	if en.Rengar {
		s += r.RengarStake
	}
	return s
}

// Charge takes the Kleptomancy stakes as the match starts: all or none
// (ErrBroke, or ErrNotParticipant for a stranger — the arena checked when
// they queued, so this is the race's backstop).
func (e *Engine) Charge(ctx context.Context, entrants []Entrant, now time.Time) error {
	if len(entrants) < 2 {
		return ErrArenaPlayers
	}
	return e.run(ctx, now, func(o *op) error {
		for _, en := range entrants {
			if _, ok := o.participant(en.Player); !ok {
				return ErrNotParticipant
			}
			stake := o.rules.Arena.stake(en)
			if stake == 0 {
				continue
			}
			balance, err := o.balance(en.Player)
			if err != nil {
				return err
			}
			if balance < stake {
				return ErrBroke
			}
		}
		for _, en := range entrants {
			if stake := o.rules.Arena.stake(en); stake > 0 {
				if _, err := o.add(entry{player: en.Player, kind: KindArenaEntry, amount: -stake}); err != nil {
					return err
				}
			}
		}
		return nil
	})
}

// Settle ends a match: the winner gets Prize, or KleptoPrize with
// Kleptomancy; a draw (winner 0) gives the Kleptomancy stakes back.
// Rengar's passive pays RengarKill per kill (kills by player) to whoever
// entered with it, won or lost; its stake is never refunded. It returns
// what the winner got (the bounty included) and records the match.
func (e *Engine) Settle(ctx context.Context, entrants []Entrant, winner int64, kills map[int64]int, startedAt, now time.Time) (int64, error) {
	if len(entrants) < 2 {
		return 0, ErrArenaPlayers
	}
	var won int64
	err := e.run(ctx, now, func(o *op) error {
		ar := o.rules.Arena
		for _, en := range entrants {
			var got int64
			switch {
			case winner == 0 && en.Klepto:
				got = ar.KleptoStake // the stake back
			case en.Player == winner:
				got = ar.Prize
				if en.Klepto {
					got = ar.KleptoPrize
				}
			}
			if en.Rengar {
				got += ar.RengarKill * int64(kills[en.Player])
			}
			got += en.Loot // won or lost, what they picked up is theirs
			if en.Player == winner {
				won = got
			}
			if got > 0 {
				if _, err := o.add(entry{player: en.Player, kind: KindArenaPot, amount: got}); err != nil {
					return err
				}
			}
		}
		ids := make([]int64, len(entrants))
		for i, en := range entrants {
			ids[i] = en.Player
		}
		raw, err := json.Marshal(ids)
		if err != nil {
			return err
		}
		byPlayer := map[string]int{} // JSON keys are strings
		for id, n := range kills {
			if n > 0 {
				byPlayer[fmt.Sprint(id)] = n
			}
		}
		killsRaw, err := json.Marshal(byPlayer)
		if err != nil {
			return err
		}
		var winnerID any
		if winner != 0 {
			winnerID = winner
		}
		if _, err := o.tx.ExecContext(o.ctx, `
			INSERT INTO arena_matches (season_id, players, winner_id, pot, kills, started_at, ended_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
			o.season.ID, string(raw), winnerID, won, string(killsRaw), stamp(startedAt), o.at); err != nil {
			return fmt.Errorf("record arena match: %w", err)
		}
		return nil
	})
	return won, err
}

// ArenaRank is a player's line in the lobby's ranking (docs/arena.md,
// milestone 2; the user, 2026-12-07: "kills, wins, ganhos e perdas").
type ArenaRank struct {
	Player   int64  `json:"playerId"`
	Nickname string `json:"nickname"`
	Matches  int    `json:"matches"`
	Wins     int    `json:"wins"`
	Losses   int    `json:"losses"` // matches not won, draws left out
	Kills    int    `json:"kills"`
	Won      int64  `json:"won"`  // Krakens the arena paid them
	Lost     int64  `json:"lost"` // Krakens they staked at the door
}

// ArenaRanking ranks the season's arena players: wins, then kills, then
// what they netted, then the nickname. Only those who played.
// arenaName is a player's name on the arena's ranking: the nickname, or
// the Discord name of the account that claimed the player when there is
// no nickname (the user, 2026-12-09: "se não tiver vulgo, usa o nome do
// Discord"). Over players p LEFT JOIN users u ON u.id = p.user_id.
const arenaName = `COALESCE(NULLIF(TRIM(p.nickname), ''), u.name, '')`

func (e *Engine) ArenaRanking(ctx context.Context) ([]ArenaRank, error) {
	season, err := league.CurrentSeasonID(ctx, e.db)
	if err != nil {
		return nil, err
	}
	rows, err := e.db.QueryContext(ctx, `SELECT players, COALESCE(winner_id, 0), kills FROM arena_matches WHERE season_id = ?`, season)
	if err != nil {
		return nil, fmt.Errorf("load arena matches: %w", err)
	}
	defer rows.Close()
	ranks := map[int64]*ArenaRank{}
	at := func(id int64) *ArenaRank {
		r, ok := ranks[id]
		if !ok {
			r = &ArenaRank{Player: id}
			ranks[id] = r
		}
		return r
	}
	for rows.Next() {
		var playersRaw, killsRaw string
		var winner int64
		if err := rows.Scan(&playersRaw, &winner, &killsRaw); err != nil {
			return nil, err
		}
		var players []int64
		if err := json.Unmarshal([]byte(playersRaw), &players); err != nil {
			continue
		}
		kills := map[string]int{}
		_ = json.Unmarshal([]byte(killsRaw), &kills)
		for _, id := range players {
			r := at(id)
			r.Matches++
			switch {
			case id == winner:
				r.Wins++
			case winner != 0:
				r.Losses++
			}
			r.Kills += kills[fmt.Sprint(id)]
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(ranks) == 0 {
		return []ArenaRank{}, nil
	}
	money, err := e.db.QueryContext(ctx, `
		SELECT l.player_id, `+arenaName+`,
			COALESCE(SUM(CASE WHEN l.kind = ? THEN l.amount END), 0),
			COALESCE(SUM(CASE WHEN l.kind = ? THEN -l.amount END), 0)
		FROM ledger l JOIN players p ON p.id = l.player_id LEFT JOIN users u ON u.id = p.user_id
		WHERE l.season_id = ? AND l.kind IN (?, ?)
		GROUP BY l.player_id`, KindArenaPot, KindArenaEntry, season, KindArenaPot, KindArenaEntry)
	if err != nil {
		return nil, fmt.Errorf("load arena money: %w", err)
	}
	defer money.Close()
	named := map[int64]bool{}
	for money.Next() {
		var id, won, lost int64
		var nickname string
		if err := money.Scan(&id, &nickname, &won, &lost); err != nil {
			return nil, err
		}
		if r, ok := ranks[id]; ok {
			r.Nickname, r.Won, r.Lost = nickname, won, lost
			named[id] = true
		}
	}
	if err := money.Err(); err != nil {
		return nil, err
	}
	// Free players with no ledger row of the arena's still need a name; an
	// id no player has any more (a guest merged before the merge moved the
	// matches) leaves the board rather than show a nameless row.
	for id, r := range ranks {
		if named[id] {
			continue
		}
		err := e.db.QueryRowContext(ctx, `SELECT `+arenaName+` FROM players p LEFT JOIN users u ON u.id = p.user_id WHERE p.id = ?`, id).Scan(&r.Nickname)
		if errors.Is(err, sql.ErrNoRows) {
			delete(ranks, id)
			continue
		}
		if err != nil {
			return nil, err
		}
	}
	out := make([]ArenaRank, 0, len(ranks))
	for _, r := range ranks {
		out = append(out, *r)
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.Wins != b.Wins {
			return a.Wins > b.Wins
		}
		if a.Kills != b.Kills {
			return a.Kills > b.Kills
		}
		if a.Won-a.Lost != b.Won-b.Lost {
			return a.Won-a.Lost > b.Won-b.Lost
		}
		return a.Nickname < b.Nickname
	})
	return out, nil
}

// Balance is a player's Krakens this season, for the arena's screen.
func (e *Engine) Balance(ctx context.Context, player int64) (int64, error) {
	season, err := league.CurrentSeasonID(ctx, e.db)
	if err != nil {
		return 0, err
	}
	var n int64
	err = e.db.QueryRowContext(ctx, "SELECT "+balanceSQL, player, season).Scan(&n)
	return n, err
}
