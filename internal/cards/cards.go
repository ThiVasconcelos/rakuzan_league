// Package cards builds player cards from stored ranked games: front stats,
// radar axes, top champions and positive highlights. Spec:
// docs/league_rules.md (Player cards); formulas: docs/riot_data.md (Card
// formulas).
package cards

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"time"

	"github.com/ThiVasconcelos/rakuzan_league/internal/league"
	"github.com/ThiVasconcelos/rakuzan_league/internal/riot"
)

// ErrPlayerNotFound means no player has the requested id.
var ErrPlayerNotFound = errors.New("player not found")

const (
	// minGames is the fewest usable games for a queue, and for a metric's
	// known values, to count; below it an axis has not enough data. With
	// this many games at their position, a player's axes use only those.
	minGames = 15

	highlightAxis            = 80 // axis value
	highlightChampionGames   = 10 // games on the champion
	highlightChampionWinRate = 60 // percent
	topChampions             = 3
)

type Status string

const (
	StatusOK            Status = "ok"
	StatusNoRiotAccount Status = "no_riot_account"
	StatusNotEnoughData Status = "not_enough_data"
)

// Card is the JSON body of GET /api/players/{id}/card, mirrored by web/src.
// Rates are percentages with one decimal; null means unknown.
//
//	{
//	  "status": "ok" | "no_riot_account" | "not_enough_data",
//	  "player": {
//	    "id": 13, "nickname": "Pitbull", "riotId": "pitbull#cat" | null,
//	    "position": "top" | "jungle" | "mid" | "bot" | "support" | null,
//	    "team": {"id": 3, "tag": "GEN", "name": "…", "color": "#b8892f", "textColor": "#0c0c0e"} | null
//	  },
//	  "queue": "solo" | "flex" | null,
//	  "games": 559,
//	  "rank": {"tier": "MASTER", "division": "I", "lp": 46, "wins": 433, "losses": 440} | null,
//	  "stats": {"kda": 2.08 | null, "csPerMin": 6.3 | null, "winRate": 49.6 | null},
//	  "mainChampion": {"id": "MonkeyKing", "name": "Wukong"} | null,
//	  "axes": {
//	    "ranked": {"fighting": 0-100 | null, "damage", "survival", "farming",
//	               "vision", "earlyGame", "precision", "evasion"},
//	    "league": null
//	  },
//	  "axesGames": 200,
//	  "axesPeers": 3,
//	  "topChampions": [{"id": "Velkoz", "name": "Vel'Koz", "games": 44, "winRate": 45.5, "kda": 2.22}],
//	  "highlights": [
//	    {"kind": "axis", "axis": "vision", "value": 92} |
//	    {"kind": "champion", "champion": {"id", "name"}, "games": 20, "winRate": 65} |
//	    {"kind": "pentakills", "count": 3}
//	  ]
//	}
//
// position is the roster position when it is a lane, else the most frequent
// one in the card's games. queue is null only without a Riot account; games
// counts its usable games. axesGames is how many games axes.ranked averages
// (the queue's games at the position when there are 15, else all of them)
// and axesPeers how many league players at the position it compares, the
// player included; both are 0 while the axes have not enough data.
// axes.league stays null until championship game data exists (Tournament
// API).
type Card struct {
	Status       Status          `json:"status"`
	Player       Player          `json:"player"`
	Queue        *string         `json:"queue"`
	Games        int             `json:"games"`
	Rank         *Rank           `json:"rank"`
	Stats        Stats           `json:"stats"`
	MainChampion *Champion       `json:"mainChampion"`
	Axes         AxisSeries      `json:"axes"`
	AxesGames    int             `json:"axesGames"`
	AxesPeers    int             `json:"axesPeers"`
	TopChampions []ChampionStats `json:"topChampions"`
	Highlights   []Highlight     `json:"highlights"`
}

type Player struct {
	ID       int64   `json:"id"`
	Nickname string  `json:"nickname"`
	RiotID   *string `json:"riotId"`
	Position *string `json:"position"`
	Team     *Team   `json:"team"`
}

type Team struct {
	ID        int64  `json:"id"`
	Tag       string `json:"tag"`
	Name      string `json:"name"`
	Color     string `json:"color"`
	TextColor string `json:"textColor"`
}

// Rank is the latest league-v4 snapshot of the card's queue.
type Rank struct {
	Tier     string `json:"tier"`
	Division string `json:"division"`
	LP       int    `json:"lp"`
	Wins     int    `json:"wins"`
	Losses   int    `json:"losses"`
}

type Stats struct {
	KDA      *float64 `json:"kda"`
	CSPerMin *float64 `json:"csPerMin"`
	WinRate  *float64 `json:"winRate"`
}

// Champion is a Data Dragon champion: id is the internal ID used in image
// paths (Wukong is MonkeyKing).
type Champion struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type ChampionStats struct {
	Champion
	Games   int     `json:"games"`
	WinRate float64 `json:"winRate"`
	KDA     float64 `json:"kda"`
}

// AxisSeries holds the radar series. Every axis key is present; null means
// not enough data.
type AxisSeries struct {
	Ranked map[Axis]*int `json:"ranked"`
	League map[Axis]*int `json:"league"`
}

// Highlight is a positive fact about the player; never a negative one.
type Highlight struct {
	Kind     string    `json:"kind"` // "axis" | "champion" | "pentakills"
	Axis     Axis      `json:"axis,omitempty"`
	Value    int       `json:"value,omitempty"`
	Champion *Champion `json:"champion,omitempty"`
	Games    int       `json:"games,omitempty"`
	WinRate  float64   `json:"winRate,omitempty"`
	Count    int       `json:"count,omitempty"`
}

// queue is a ranked queue a card can use.
type queue struct {
	name      string // card JSON
	id        int    // match-v5 queueId
	queueType string // league-v4 queueType
}

var (
	soloQueue = queue{"solo", riot.QueueRankedSolo, "RANKED_SOLO_5x5"}
	flexQueue = queue{"flex", riot.QueueRankedFlex, "RANKED_FLEX_SR"}
)

// Build returns the card of a player, compared with the other approved
// players of the current season. It first derives the stored matches not
// derived yet (Sync), for at most cardSyncTime: past it, the card lacks the
// games still pending.
func Build(ctx context.Context, db *sql.DB, playerID int64) (Card, error) {
	seasonID, err := league.CurrentSeasonID(ctx, db)
	if err != nil && !errors.Is(err, league.ErrNoSeason) {
		return Card{}, err
	}
	self, card, err := loadPlayer(ctx, db, seasonID, playerID)
	if err != nil {
		return Card{}, err
	}
	card.Axes = AxisSeries{Ranked: map[Axis]*int{}}
	for _, a := range Axes {
		card.Axes.Ranked[a] = nil
	}
	card.TopChampions, card.Highlights = []ChampionStats{}, []Highlight{}
	if self.puuid == "" {
		card.Status = StatusNoRiotAccount
		return card, nil
	}
	if _, err := syncUntil(ctx, db, time.Now().Add(cardSyncTime)); err != nil {
		return Card{}, err
	}
	subjects, err := loadSubjects(ctx, db, seasonID, self)
	if err != nil {
		return Card{}, err
	}
	card.Queue, card.Games = ptr(self.queue.name), self.queueGames(self.queue)
	card.Status = StatusNotEnoughData
	if self.enough {
		card.Status = StatusOK
	}
	if self.position != "" {
		card.Player.Position = ptr(string(self.position))
	}
	if card.Rank, err = latestRank(ctx, db, self.puuid, self.queue); err != nil {
		return Card{}, err
	}
	champs, err := playedChampions(ctx, db, self.puuid, self.queue)
	if err != nil {
		return Card{}, err
	}
	var all totals
	for _, c := range champs {
		all.add(c.totals)
	}
	card.Stats = all.stats(card.Rank)
	if self.enough {
		axes, peers, err := rankedAxes(ctx, db, self, subjects)
		if err != nil {
			return Card{}, err
		}
		for axis, v := range axes {
			card.Axes.Ranked[axis] = ptr(v)
		}
		card.AxesGames, card.AxesPeers = self.axesGames(), peers
	}
	if len(champs) > 0 {
		card.MainChampion = &champs[0].Champion
	}
	for _, c := range champs[:min(len(champs), topChampions)] {
		card.TopChampions = append(card.TopChampions, c.stats())
	}
	card.Highlights = highlights(card.Axes.Ranked, champs, all.pentaKills)
	return card, nil
}

// loadPlayer returns the player as a subject with their roster position,
// and the card with its player filled in.
func loadPlayer(ctx context.Context, db *sql.DB, seasonID, playerID int64) (*subject, Card, error) {
	var (
		card              = Card{Player: Player{ID: playerID}}
		self              = &subject{playerID: playerID}
		gameName, tagLine string
		team              Team
		position          string
	)
	err := db.QueryRowContext(ctx, `
		SELECT nickname, COALESCE(riot_game_name, ''), COALESCE(riot_tag_line, ''), COALESCE(puuid, '')
		FROM players WHERE id = ?`, playerID,
	).Scan(&card.Player.Nickname, &gameName, &tagLine, &self.puuid)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, Card{}, ErrPlayerNotFound
	}
	if err != nil {
		return nil, Card{}, fmt.Errorf("load player %d: %w", playerID, err)
	}
	if gameName != "" && tagLine != "" {
		card.Player.RiotID = ptr(gameName + "#" + tagLine)
	}
	err = db.QueryRowContext(ctx, `
		SELECT t.id, t.tag, t.name, t.color, COALESCE(r.position, '')
		FROM roster_entries r JOIN teams t ON t.id = r.team_id
		WHERE r.player_id = ? AND r.status = 'approved' AND t.season_id = ?
		ORDER BY t.id LIMIT 1`, playerID, seasonID,
	).Scan(&team.ID, &team.Tag, &team.Name, &team.Color, &position)
	switch {
	case errors.Is(err, sql.ErrNoRows):
	case err != nil:
		return nil, Card{}, fmt.Errorf("load team of player %d: %w", playerID, err)
	default:
		if team.TextColor, err = league.TagTextColor(team.Color); err != nil {
			return nil, Card{}, err
		}
		card.Player.Team = &team
		self.rosterPosition = league.Position(position)
	}
	if laneIndex(self.rosterPosition) >= 0 {
		card.Player.Position = ptr(position)
	}
	return self, card, nil
}

// subject is a linked player whose card values are compared.
type subject struct {
	playerID       int64
	puuid          string
	rosterPosition league.Position // empty when unset

	// games counts usable games by queue id and position ("" for none).
	games map[int]map[league.Position]int

	// Set by resolve.
	queue      queue           // the card queue
	enough     bool            // the card queue has minGames games
	position   league.Position // the lane compared at; empty without one
	atPosition bool            // the axes use only the card queue's games at position

	// The axes' inputs, loaded for peers only: per metrics entry, the sum of
	// the known values over the games behind the axes, and their count.
	sums  []float64
	known []int
}

// resolve sets the card queue: solo/duo with at least minGames usable
// games, else flex with at least minGames; with neither, enough stays false
// and the queue is the one with more games, solo/duo on a tie. The position
// is the roster position when it is a lane, else the most frequent lane in
// the card queue (the earlier lane on a tie).
func (s *subject) resolve() {
	solo, flex := s.queueGames(soloQueue), s.queueGames(flexQueue)
	switch {
	case solo >= minGames:
		s.queue, s.enough = soloQueue, true
	case flex >= minGames:
		s.queue, s.enough = flexQueue, true
	case flex > solo:
		s.queue = flexQueue
	default:
		s.queue = soloQueue
	}
	if laneIndex(s.rosterPosition) >= 0 {
		s.position = s.rosterPosition
	} else {
		best := 0
		for _, l := range lanes {
			if n := s.games[s.queue.id][l.position]; n > best {
				s.position, best = l.position, n
			}
		}
	}
	s.atPosition = s.position != "" && s.games[s.queue.id][s.position] >= minGames
}

func (s *subject) queueGames(q queue) int {
	n := 0
	for _, games := range s.games[q.id] {
		n += games
	}
	return n
}

// inAxes reports whether the subject's games in a queue at a position are
// behind their axes: the card queue's games at the card position when there
// are minGames of them, else all the card queue's games.
func (s *subject) inAxes(queueID int, position league.Position) bool {
	return queueID == s.queue.id && (!s.atPosition || position == s.position)
}

func (s *subject) axesGames() int {
	if s.atPosition {
		return s.games[s.queue.id][s.position]
	}
	return s.queueGames(s.queue)
}

// loadSubjects returns self first, then every other linked player with an
// approved roster entry in the season, each resolved from their game
// counts.
func loadSubjects(ctx context.Context, db *sql.DB, seasonID int64, self *subject) ([]*subject, error) {
	subjects, err := rosterSubjects(ctx, db, seasonID, self)
	if err != nil {
		return nil, err
	}
	byPUUID := map[string]*subject{}
	for _, s := range subjects {
		s.games = map[int]map[league.Position]int{soloQueue.id: {}, flexQueue.id: {}}
		byPUUID[s.puuid] = s
	}
	rows, err := db.QueryContext(ctx,
		"SELECT puuid, queue_id, COALESCE(position, ''), COUNT(*)"+cardGames+" GROUP BY puuid, queue_id, position",
		puuidList(subjects))
	if err != nil {
		return nil, fmt.Errorf("count card games: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var (
			puuid    string
			queueID  int
			position league.Position
			games    int
		)
		if err := rows.Scan(&puuid, &queueID, &position, &games); err != nil {
			return nil, err
		}
		byPUUID[puuid].games[queueID][position] = games
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for _, s := range subjects {
		s.resolve()
	}
	return subjects, nil
}

// rosterSubjects returns self, then the other linked players with an
// approved roster entry in the season, on their first team.
func rosterSubjects(ctx context.Context, db *sql.DB, seasonID int64, self *subject) ([]*subject, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT p.id, p.puuid, COALESCE(r.position, '')
		FROM roster_entries r
		JOIN teams t ON t.id = r.team_id
		JOIN players p ON p.id = r.player_id
		WHERE t.season_id = ? AND r.status = 'approved' AND p.puuid IS NOT NULL AND p.id <> ?
		ORDER BY p.id, t.id`, seasonID, self.playerID)
	if err != nil {
		return nil, fmt.Errorf("load card subjects: %w", err)
	}
	defer rows.Close()
	subjects := []*subject{self}
	for rows.Next() {
		var (
			s        subject
			position string
		)
		if err := rows.Scan(&s.playerID, &s.puuid, &position); err != nil {
			return nil, err
		}
		s.rosterPosition = league.Position(position)
		if subjects[len(subjects)-1].playerID != s.playerID {
			subjects = append(subjects, &s)
		}
	}
	return subjects, rows.Err()
}

// cardGames filters card_games to the usable solo and flex games of the
// accounts in the JSON array bound to it.
var cardGames = fmt.Sprintf(`
	FROM card_games
	WHERE usable = 1 AND queue_id IN (%d, %d) AND puuid IN (SELECT value FROM json_each(?))`,
	soloQueue.id, flexQueue.id)

// puuidList is the JSON array of the subjects' PUUIDs that cardGames binds.
func puuidList(subjects []*subject) string {
	puuids := make([]string, len(subjects))
	for i, s := range subjects {
		puuids[i] = s.puuid
	}
	list, _ := json.Marshal(puuids) // a []string always marshals
	return string(list)
}

func latestRank(ctx context.Context, db *sql.DB, puuid string, q queue) (*Rank, error) {
	var r Rank
	err := db.QueryRowContext(ctx, `
		SELECT tier, division, league_points, wins, losses FROM rank_snapshots
		WHERE puuid = ? AND queue_type = ?
		ORDER BY taken_at DESC LIMIT 1`, puuid, q.queueType,
	).Scan(&r.Tier, &r.Division, &r.LP, &r.Wins, &r.Losses)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("load rank: %w", err)
	}
	return &r, nil
}

// totals sums the front-of-card counts over a set of usable games.
type totals struct {
	games, wins, kills, deaths, assists, cs, pentaKills int
	timePlayed                                          int // seconds
}

func (t *totals) add(o totals) {
	t.games += o.games
	t.wins += o.wins
	t.kills += o.kills
	t.deaths += o.deaths
	t.assists += o.assists
	t.cs += o.cs
	t.pentaKills += o.pentaKills
	t.timePlayed += o.timePlayed
}

// stats are the card's front stats; the win rate comes from the rank
// snapshot, which covers the whole season, when there is one.
func (t totals) stats(rank *Rank) Stats {
	var s Stats
	if t.games > 0 {
		s.KDA = ptr(kda(t.kills, t.deaths, t.assists))
		s.WinRate = ptr(percent(t.wins, t.games))
	}
	if t.timePlayed > 0 {
		s.CSPerMin = ptr(round(float64(t.cs)*60/float64(t.timePlayed), 1))
	}
	if rank != nil && rank.Wins+rank.Losses > 0 {
		s.WinRate = ptr(percent(rank.Wins, rank.Wins+rank.Losses))
	}
	return s
}

// championTotals are a player's totals on one champion.
type championTotals struct {
	Champion
	totals
}

func (c championTotals) stats() ChampionStats {
	return ChampionStats{
		Champion: c.Champion, Games: c.games,
		WinRate: percent(c.wins, c.games), KDA: kda(c.kills, c.deaths, c.assists),
	}
}

// winsMore orders champions by win rate, best first.
func winsMore(a, b championTotals) int { return cmp.Compare(b.wins*a.games, a.wins*b.games) }

// playedChampions returns the totals per champion of puuid's usable games
// in q, most played first, then by win rate.
func playedChampions(ctx context.Context, db *sql.DB, puuid string, q queue) ([]championTotals, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT champion_id, MAX(champion_name), COUNT(*), SUM(win), SUM(kills), SUM(deaths), SUM(assists),
			SUM(cs), SUM(penta_kills), SUM(time_played)
		FROM card_games
		WHERE puuid = ? AND queue_id = ? AND usable = 1
		GROUP BY champion_id`, puuid, q.id)
	if err != nil {
		return nil, fmt.Errorf("load champion totals: %w", err)
	}
	defer rows.Close()
	var out []championTotals
	for rows.Next() {
		var (
			id   int
			name string
			c    championTotals
		)
		if err := rows.Scan(&id, &name, &c.games, &c.wins, &c.kills, &c.deaths, &c.assists,
			&c.cs, &c.pentaKills, &c.timePlayed); err != nil {
			return nil, err
		}
		c.Champion = champion(id, name)
		out = append(out, c)
	}
	slices.SortFunc(out, func(a, b championTotals) int {
		return cmp.Or(cmp.Compare(b.games, a.games), winsMore(a, b), cmp.Compare(a.ID, b.ID))
	})
	return out, rows.Err()
}

// highlights lists positive facts only: axes at highlightAxis or above,
// best first; up to topChampions champions with enough games and a high
// win rate, best first; pentakills.
func highlights(axes map[Axis]*int, champs []championTotals, pentaKills int) []Highlight {
	out := []Highlight{}
	for _, a := range Axes {
		if v := axes[a]; v != nil && *v >= highlightAxis {
			out = append(out, Highlight{Kind: "axis", Axis: a, Value: *v})
		}
	}
	slices.SortStableFunc(out, func(a, b Highlight) int { return cmp.Compare(b.Value, a.Value) })
	var good []championTotals
	for _, c := range champs {
		if c.games >= highlightChampionGames && 100*c.wins >= highlightChampionWinRate*c.games {
			good = append(good, c)
		}
	}
	slices.SortStableFunc(good, winsMore)
	for _, c := range good[:min(len(good), topChampions)] {
		s := c.stats()
		out = append(out, Highlight{Kind: "champion", Champion: &s.Champion, Games: s.Games, WinRate: s.WinRate})
	}
	if pentaKills > 0 {
		out = append(out, Highlight{Kind: "pentakills", Count: pentaKills})
	}
	return out
}

// kda is (kills + assists) / deaths, with deaths counted as at least 1.
func kda(kills, deaths, assists int) float64 {
	return round(float64(kills+assists)/float64(max(deaths, 1)), 2)
}

func percent(n, of int) float64 { return round(100*float64(n)/float64(of), 1) }

func round(x float64, places int) float64 {
	scale := math.Pow(10, float64(places))
	return math.Round(x*scale) / scale
}

func ptr[T any](v T) *T { return &v }
