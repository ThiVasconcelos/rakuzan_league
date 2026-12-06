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
// (docs/players.md): the same values as the matching Card fields, and the
// role the Funções tab groups the player by.
type Front struct {
	Status       Status    `json:"status"`
	Position     *string   `json:"position"`
	Queue        *string   `json:"queue"`
	Rank         *Rank     `json:"rank"`
	Stats        Stats     `json:"stats"`
	MainChampion *Champion `json:"mainChampion"`
	ImageURL     *string   `json:"imageUrl,omitempty"` // the card image an admin uploaded (league.PlayerImageURL)
	Overall      Overall   `json:"overall"`
	Role         Role      `json:"role"`
	// Radar feeds the mini card's small radar (design-manual → Mini card):
	// the series the big card focuses first; null without a value anywhere.
	Radar *FrontRadar `json:"radar"`
}

// FrontRadar is a series' scores in radar order (Axes), null where the
// axis shows nothing: the shape alone, for the mini card.
type FrontRadar struct {
	View   View   `json:"view"`
	Scores []*int `json:"scores"`
}

// frontRadar picks the series the big card focuses first — ranked when it
// has a value, else the championship — or nil when neither has one.
func frontRadar(ranked, league *AxisSeries) *FrontRadar {
	for _, s := range []struct {
		view   View
		series *AxisSeries
	}{{ViewRanked, ranked}, {ViewLeague, league}} {
		if s.series == nil {
			continue
		}
		r := &FrontRadar{View: s.view, Scores: make([]*int, len(Axes))}
		any := false
		for i, a := range Axes {
			if v := s.series.Values[a]; v != nil {
				r.Scores[i], any = ptr(v.Score), true
			}
		}
		if any {
			return r
		}
	}
	return nil
}

// Fronts returns the card front of each player of the current season, by
// player id: a few small queries per player instead of a whole card each,
// and the season's championship games scored once. Like Build, it first
// derives the stored matches not derived yet, for at most cardSyncTime.
func Fronts(ctx context.Context, db *sql.DB, players []league.SeasonPlayer) (map[int64]Front, error) {
	out := make(map[int64]Front, len(players))
	var (
		linked []*subject
		roster = map[int64]league.Position{}
		ranked = map[int64][]championTotals{} // the card queue's games, per champion and position
		lane   = map[int64]league.Position{}  // the card position
	)
	for _, p := range players {
		roster[p.ID] = p.Position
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
	axes := map[int64]*AxisSeries{} // the ranked series, for the mini radar
	for _, s := range linked {
		f, played, err := front(ctx, db, s)
		if err != nil {
			return nil, err
		}
		rows, err := rankedRows(ctx, db, s.puuid, s.queue)
		if err != nil {
			return nil, err
		}
		axes[s.playerID] = RankedAxes(Bench(), rows, s.position)
		out[s.playerID], ranked[s.playerID], lane[s.playerID] = f, played, s.position
	}
	seasonID, err := league.CurrentSeasonID(ctx, db)
	if err != nil && !errors.Is(err, league.ErrNoSeason) {
		return nil, err
	}
	champ, err := loadChampionship(ctx, db, Bench(), seasonID)
	if err != nil {
		return nil, err
	}
	images, err := league.PlayerImageVersions(ctx, db)
	if err != nil {
		return nil, err
	}
	for id, f := range out {
		f.Overall = champ.overall(id, "")
		f.Role = roleOf(champ.played(id), champ.positions[id], roster[id], ranked[id], lane[id])
		f.Radar = frontRadar(axes[id], champ.series(id, ""))
		f.ImageURL = league.PlayerImageURL(id, images[id])
		out[id] = f
	}
	return out, nil
}

// seasonSubject is a linked player of the season's lists, not resolved yet.
func seasonSubject(p league.SeasonPlayer) *subject {
	return &subject{playerID: p.ID, puuid: p.PUUID, rosterPosition: p.Position}
}

// front returns a resolved subject's card front and their totals in the
// card queue per champion and position (playedChampions).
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
	played, err := playedChampions(ctx, db, s.puuid, s.queue)
	if err != nil {
		return Front{}, nil, err
	}
	var all totals
	for _, c := range played {
		all.add(c.totals)
	}
	f.Stats = all.stats(f.Rank)
	if champs := byChampion(played, ""); len(champs) > 0 {
		f.MainChampion = &champs[0].Champion
	}
	return f, played, nil
}

// Extras is what the player page shows beyond the card (docs/players.md):
// the latest rank in both ranked queues, when the oldest game the card
// counts started, and the fewest games a queue, an axis or a ranked role
// needs (minGames), which the page's notes state. The champion list is the
// champion table (GET /api/players/{id}/champions).
//
//	{
//	  "ranks": {"solo": Rank | null, "flex": Rank | null},
//	  "firstGame": "2026-02-22T12:34:30Z" | null,
//	  "minGames": 15,
//	  "pending": 0
//	}
//
// pending counts the card queue's matches discovered but not fetched yet
// (a newly approved account's history, still being collected): the page
// says the card is still filling in rather than that the API reaches no
// further (the user, 2026-12-06).
type Extras struct {
	Ranks     Ranks      `json:"ranks"`
	FirstGame *time.Time `json:"firstGame"`
	MinGames  int        `json:"minGames"`
	Pending   int        `json:"pending"`
}

type Ranks struct {
	Solo *Rank `json:"solo"`
	Flex *Rank `json:"flex"`
}

// BuildExtras returns the extras of the account puuid for the card queue
// named cardQueue (Card.Queue); both empty without an account.
func BuildExtras(ctx context.Context, db *sql.DB, puuid string, cardQueue *string) (Extras, error) {
	extras := Extras{MinGames: minGames}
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
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM player_matches pm LEFT JOIN riot_matches m ON m.match_id = pm.match_id
		WHERE pm.puuid = ? AND pm.queue_id = ? AND m.match_id IS NULL`, puuid, q.id).Scan(&extras.Pending); err != nil {
		return Extras{}, fmt.Errorf("count pending matches: %w", err)
	}
	return extras, nil
}
