package cards

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/ThiVasconcelos/rakuzan_league/internal/league"
)

// Front is the front of a player's card, as the players list shows it
// (docs/players.md); the same values as the matching Card fields.
type Front struct {
	Status       Status    `json:"status"`
	Position     *string   `json:"position"`
	Queue        *string   `json:"queue"`
	Rank         *Rank     `json:"rank"`
	Stats        Stats     `json:"stats"`
	MainChampion *Champion `json:"mainChampion"`
	Overall      Overall   `json:"overall"`
}

// Fronts returns the card front of each player of the current season, by
// player id: a few small queries per player instead of a whole card each,
// and the season's championship games scored once. Like Build, it first
// derives the stored matches not derived yet, for at most cardSyncTime.
func Fronts(ctx context.Context, db *sql.DB, players []league.SeasonPlayer) (map[int64]Front, error) {
	out := make(map[int64]Front, len(players))
	var linked []*subject
	for _, p := range players {
		if p.PUUID != "" {
			linked = append(linked, seasonSubject(p))
			continue
		}
		f := Front{Status: StatusNoRiotAccount}
		if laneIndex(p.Position) >= 0 {
			f.Position = ptr(string(p.Position))
		}
		out[p.ID] = f
	}
	if len(linked) > 0 {
		if _, err := syncUntil(ctx, db, time.Now().Add(cardSyncTime)); err != nil {
			return nil, err
		}
		if err := resolveSubjects(ctx, db, linked); err != nil {
			return nil, err
		}
	}
	for _, s := range linked {
		f, _, err := front(ctx, db, s)
		if err != nil {
			return nil, err
		}
		out[s.playerID] = f
	}
	seasonID, err := league.CurrentSeasonID(ctx, db)
	if err != nil && !errors.Is(err, league.ErrNoSeason) {
		return nil, err
	}
	champ, err := loadChampionship(ctx, db, Bench(), seasonID)
	if err != nil {
		return nil, err
	}
	for id, f := range out {
		f.Overall = champ.overall(id)
		out[id] = f
	}
	return out, nil
}

// seasonSubject is a linked player of the season's lists, not resolved yet.
func seasonSubject(p league.SeasonPlayer) *subject {
	return &subject{playerID: p.ID, puuid: p.PUUID, rosterPosition: p.Position}
}

// front returns a resolved subject's card front and the champions they
// played in the card queue, most played first.
func front(ctx context.Context, db *sql.DB, s *subject) (Front, []championTotals, error) {
	f := Front{Status: StatusNotEnoughData, Queue: ptr(s.queue.name)}
	if s.enough {
		f.Status = StatusOK
	}
	if s.position != "" {
		f.Position = ptr(string(s.position))
	}
	var err error
	if f.Rank, err = latestRank(ctx, db, s.puuid, s.queue); err != nil {
		return Front{}, nil, err
	}
	champs, err := playedChampions(ctx, db, s.puuid, s.queue)
	if err != nil {
		return Front{}, nil, err
	}
	var all totals
	for _, c := range champs {
		all.add(c.totals)
	}
	f.Stats = all.stats(f.Rank)
	if len(champs) > 0 {
		f.MainChampion = &champs[0].Champion
	}
	return f, champs, nil
}

// Extras is what the player page shows beyond the card (docs/players.md):
// the latest rank in both ranked queues, every champion of the card queue
// (most played first), when the oldest game the card counts started, and
// the fewest games a queue or an axis needs (minGames), which the page's
// notes state.
//
//	{
//	  "ranks": {"solo": Rank | null, "flex": Rank | null},
//	  "champions": [{"id": "Darius", "name": "Darius", "games": 48, "winRate": 56.3, "kda": 3.2}],
//	  "firstGame": "2026-02-22T12:34:30Z" | null,
//	  "minGames": 15
//	}
type Extras struct {
	Ranks     Ranks           `json:"ranks"`
	Champions []ChampionStats `json:"champions"`
	FirstGame *time.Time      `json:"firstGame"`
	MinGames  int             `json:"minGames"`
}

type Ranks struct {
	Solo *Rank `json:"solo"`
	Flex *Rank `json:"flex"`
}

// BuildExtras returns the extras of the account puuid for the card queue
// named cardQueue (Card.Queue); both empty without an account.
func BuildExtras(ctx context.Context, db *sql.DB, puuid string, cardQueue *string) (Extras, error) {
	extras := Extras{Champions: []ChampionStats{}, MinGames: minGames}
	if puuid == "" || cardQueue == nil {
		return extras, nil
	}
	var err error
	if extras.Ranks.Solo, err = latestRank(ctx, db, puuid, soloQueue); err != nil {
		return Extras{}, err
	}
	if extras.Ranks.Flex, err = latestRank(ctx, db, puuid, flexQueue); err != nil {
		return Extras{}, err
	}
	q := soloQueue
	if *cardQueue == flexQueue.name {
		q = flexQueue
	}
	champs, err := playedChampions(ctx, db, puuid, q)
	if err != nil {
		return Extras{}, err
	}
	for _, c := range champs {
		extras.Champions = append(extras.Champions, c.stats())
	}
	var first sql.NullString
	if err := db.QueryRowContext(ctx, `
		SELECT MIN(m.game_start)
		FROM card_games c JOIN riot_matches m ON m.match_id = c.match_id
		WHERE c.puuid = ? AND c.queue_id = ? AND c.usable = 1`, puuid, q.id,
	).Scan(&first); err != nil {
		return Extras{}, fmt.Errorf("load first card game: %w", err)
	}
	if first.Valid {
		at, err := time.Parse(time.RFC3339, first.String)
		if err != nil {
			return Extras{}, fmt.Errorf("first card game: %w", err)
		}
		extras.FirstGame = &at
	}
	return extras, nil
}
