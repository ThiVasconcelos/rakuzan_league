package api

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"strconv"
	"time"

	"github.com/ThiVasconcelos/rakuzan_league/internal/accounts"
	"github.com/ThiVasconcelos/rakuzan_league/internal/cards"
	"github.com/ThiVasconcelos/rakuzan_league/internal/ingest"
	"github.com/ThiVasconcelos/rakuzan_league/internal/league"
	"github.com/ThiVasconcelos/rakuzan_league/internal/mvp"
	"github.com/ThiVasconcelos/rakuzan_league/internal/stats"
)

// Championship games (docs/league_rules.md, Championship games): a series'
// games, typed from the post-game screen or attached from a Riot match in
// the admin panel, for the player cards' championship view and the public
// game page (docs/players.md, Stats views). A game never changes the
// series result.

const codeInvalidGameNumber = "invalid_game_number"

// gameErrors maps the game writes' refusals to a status and a stable code;
// the panels' own refusals follow (writePanel).
var gameErrors = []struct {
	err    error
	status int
	code   string
}{
	{league.ErrInvalidGameNumber, http.StatusBadRequest, codeInvalidGameNumber},
	{league.ErrInvalidScoreboard, http.StatusBadRequest, "invalid_scoreboard"},
	{ingest.ErrInvalidMatchID, http.StatusBadRequest, "invalid_match_id"},
	{league.ErrGameNotFound, http.StatusNotFound, "game_not_found"},
	{league.ErrPlayerNotOnRoster, http.StatusNotFound, "not_on_roster"},
	{ingest.ErrMatchNotFound, http.StatusNotFound, "match_not_found"},
	{league.ErrSeriesNotPlayed, http.StatusConflict, "series_not_played"},
	{league.ErrGameOutOfRange, http.StatusConflict, "game_out_of_range"},
	{league.ErrWinnerMismatch, http.StatusConflict, "winner_mismatch"},
	{league.ErrMatchAttached, http.StatusConflict, "match_attached"},
	{ingest.ErrMatchNotCustom, http.StatusConflict, "match_not_custom"},
	{ingest.ErrMatchIncomplete, http.StatusConflict, "match_incomplete"},
	{league.ErrRosterMismatch, http.StatusConflict, "roster_mismatch"},
	{league.ErrInvalidGameFile, http.StatusBadRequest, "invalid_game_file"},
}

// A game file (a match the client exported) is this big at most.
const maxGameFileBytes = 4 << 20

// leagueGameRoutes registers the routes for championship games: the public
// read and the admin writes.
func (s *server) leagueGameRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/series/{id}/games", s.seriesGames)
	mux.HandleFunc("GET /api/admin/series/{id}/games", s.requireAdmin(s.seriesGames))
	mux.HandleFunc("PUT /api/admin/series/{id}/games/{n}/scoreboard", s.requireAdmin(s.adminScoreboard))
	mux.HandleFunc("PUT /api/admin/series/{id}/games/{n}/match", s.requireAdmin(s.adminAttachMatch))
	mux.HandleFunc("POST /api/admin/series/{id}/games/{n}/file", s.requireAdmin(s.adminGameFile))
	mux.HandleFunc("DELETE /api/admin/series/{id}/games/{n}", s.requireAdmin(s.adminDeleteGame))
	mux.HandleFunc("GET /api/admin/champions", s.requireAdmin(s.adminChampions))
}

// writeGame answers a game request like writePanel, with the game writes'
// own refusals first.
func (s *server) writeGame(w http.ResponseWriter, status int, body any, err error) {
	for _, e := range gameErrors {
		if errors.Is(err, e.err) {
			writeError(w, e.status, e.code)
			return
		}
	}
	s.writePanel(w, status, body, err)
}

// seriesGameView is SeriesGame in docs/league_rules.md: the two shares in
// percent with one decimal, null when the team total is 0.
type seriesGameView struct {
	Number       int            `json:"number"`
	Source       string         `json:"source"` // "manual" | "riot"
	MatchID      *string        `json:"matchId"`
	BlueTeamID   int64          `json:"blueTeamId"`
	WinnerTeamID int64          `json:"winnerTeamId"`
	Duration     int            `json:"duration"` // seconds
	PlayedAt     string         `json:"playedAt"`
	Players      []gameLineView `json:"players"` // blue side first, by lane
	// The win and loss standouts (stats.BuildStandouts); null while the
	// series' MVP poll is open (the list says so) or without league means.
	Standouts *stats.GameStandouts `json:"standouts"`
}

// seriesGamesView is the body of GET /api/series/{id}/games: the games and,
// when the standouts are withheld, why ("poll_open").
type seriesGamesView struct {
	Games           []seriesGameView `json:"games"`
	StandoutsHidden *string          `json:"standoutsHidden"`
}

type gameLineView struct {
	PlayerID          int64           `json:"playerId"`
	Nickname          string          `json:"nickname"`
	TeamID            int64           `json:"teamId"`
	Position          league.Position `json:"position"`
	Champion          cards.Champion  `json:"champion"`
	Kills             int             `json:"kills"`
	Deaths            int             `json:"deaths"`
	Assists           int             `json:"assists"`
	CS                int             `json:"cs"`
	Gold              int             `json:"gold"`
	Damage            int             `json:"damage"`
	VisionScore       int             `json:"visionScore"`
	KillParticipation *float64        `json:"killParticipation"`
	DamageShare       *float64        `json:"damageShare"`
	StandIn           bool            `json:"standIn"` // filled in for the team this game, off its roster (2026-12-13)
}

func newSeriesGameView(g league.SeriesGame) seriesGameView {
	v := seriesGameView{Number: g.Number, Source: "manual", BlueTeamID: g.BlueTeamID, WinnerTeamID: g.WinnerTeamID,
		Duration: g.Duration, PlayedAt: g.PlayedAt, Players: make([]gameLineView, 0, len(g.Lines))}
	if g.MatchID != "" {
		v.Source, v.MatchID = "riot", &g.MatchID
	}
	for _, l := range g.Lines {
		v.Players = append(v.Players, gameLineView{PlayerID: l.PlayerID, Nickname: l.Nickname, TeamID: l.TeamID,
			Position: l.Position, Champion: cards.ChampionOf(l.ChampionID, strconv.Itoa(l.ChampionID)),
			Kills: l.Kills, Deaths: l.Deaths, Assists: l.Assists, CS: l.CS, Gold: l.Gold, Damage: l.Damage,
			VisionScore: l.VisionScore, KillParticipation: percentOf(l.KillParticipation), DamageShare: percentOf(l.DamageShare),
			StandIn: l.StandIn})
	}
	return v
}

// percentOf turns a fraction into a percentage with one decimal.
func percentOf(f *float64) *float64 {
	if f == nil {
		return nil
	}
	v := math.Round(*f*1000) / 10
	return &v
}

// gamePath reads the series id and the game number of a game route.
func gamePath(w http.ResponseWriter, r *http.Request) (seriesID int64, number int, ok bool) {
	if seriesID, ok = pathID(w, r, "id", codeInvalidSeriesID); !ok {
		return 0, 0, false
	}
	number, err := strconv.Atoi(r.PathValue("n"))
	if err != nil {
		writeError(w, http.StatusBadRequest, codeInvalidGameNumber)
		return 0, 0, false
	}
	return seriesID, number, true
}

// seriesGames returns {"games": [SeriesGame], "standoutsHidden"}, by number
// — what the game page shows and the admin panel edits. The standouts
// (docs/players.md, Stats views — item 5) show once the series' MVP poll
// has closed, so the vote is not led.
func (s *server) seriesGames(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id", codeInvalidSeriesID)
	if !ok {
		return
	}
	games, err := league.Games(r.Context(), s.db, id)
	view := seriesGamesView{Games: make([]seriesGameView, 0, len(games))}
	var standouts map[int]stats.GameStandouts
	if err == nil {
		standouts, err = stats.BuildStandouts(r.Context(), s.db, id)
	}
	if err == nil && len(games) > 0 {
		view.StandoutsHidden, err = s.standoutsHidden(r, id)
	}
	for _, g := range games {
		v := newSeriesGameView(g)
		if st, ok := standouts[g.Number]; ok && view.StandoutsHidden == nil && (st.Win != nil || st.Loss != nil) {
			v.Standouts = &st
		}
		view.Games = append(view.Games, v)
	}
	s.writeGame(w, http.StatusOK, view, err)
}

// standoutsHidden says why a series' standouts are withheld: "poll_open"
// while its MVP poll is open; nil otherwise (closed, or no poll).
func (s *server) standoutsHidden(r *http.Request, seriesID int64) (*string, error) {
	polls, err := mvp.Polls(r.Context(), s.db, 0, s.now())
	if err != nil {
		return nil, err
	}
	for _, p := range polls {
		if p.Scope == mvp.ScopeSeries && p.SeriesID == seriesID && !p.Closed {
			reason := "poll_open"
			return &reason, nil
		}
	}
	return nil, nil
}

// scoreboardBody is a typed game: playedAt null takes the series' agreed
// time, else now.
type scoreboardBody struct {
	BlueTeamID   int64      `json:"blueTeamId"`
	WinnerTeamID int64      `json:"winnerTeamId"`
	Duration     int        `json:"duration"` // seconds
	PlayedAt     *time.Time `json:"playedAt"`
	Players      []struct {
		PlayerID    int64           `json:"playerId"`
		TeamID      int64           `json:"teamId"`
		Position    league.Position `json:"position"`
		ChampionID  int             `json:"championId"`
		Kills       int             `json:"kills"`
		Deaths      int             `json:"deaths"`
		Assists     int             `json:"assists"`
		CS          int             `json:"cs"`
		Gold        int             `json:"gold"`
		Damage      int             `json:"damage"`
		VisionScore int             `json:"visionScore"`
		StandIn     bool            `json:"standIn"` // a registered player off the team's roster filling in
	} `json:"players"`
}

// adminScoreboard records a typed game, replacing the game of its number.
func (s *server) adminScoreboard(w http.ResponseWriter, r *http.Request) {
	id, number, ok := gamePath(w, r)
	if !ok {
		return
	}
	var body scoreboardBody
	if !readJSON(w, r, &body) {
		return
	}
	sb := league.Scoreboard{BlueTeamID: body.BlueTeamID, WinnerTeamID: body.WinnerTeamID, Duration: body.Duration}
	if body.PlayedAt != nil {
		sb.PlayedAt = *body.PlayedAt
	}
	for _, p := range body.Players {
		if _, known := cards.ChampionByKey(p.ChampionID); !known {
			writeError(w, http.StatusBadRequest, "invalid_scoreboard")
			return
		}
		sb.Lines = append(sb.Lines, league.GameLine{PlayerID: p.PlayerID, TeamID: p.TeamID, Position: p.Position,
			ChampionID: p.ChampionID, Kills: p.Kills, Deaths: p.Deaths, Assists: p.Assists, CS: p.CS, Gold: p.Gold,
			Damage: p.Damage, VisionScore: p.VisionScore, StandIn: p.StandIn})
	}
	g, err := league.SaveScoreboard(r.Context(), s.db, id, number, sb, s.now())
	if err == nil {
		s.audit(r, "series.game.scoreboard", fmt.Sprintf("series:%d", id), map[string]any{"game": number, "scoreboard": body})
	}
	s.writeGame(w, http.StatusOK, newSeriesGameView(g), err)
}

// gameFileView is the answer to a game file: the game as it would be (or
// was) stored, and the problems that kept it from being stored.
type gameFileView struct {
	Game     seriesGameView   `json:"game"`
	Problems []league.Problem `json:"problems"`
	Saved    bool             `json:"saved"`
}

// adminGameFile reads a game file (docs/league_rules.md, Game files) for
// game n: with ?preview=1 it maps the file and answers the game and its
// problems; without, it stores the game when there is no problem, else
// answers 409 game_file_mismatch with them. The file is never kept.
func (s *server) adminGameFile(w http.ResponseWriter, r *http.Request) {
	id, number, ok := gamePath(w, r)
	if !ok {
		return
	}
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxGameFileBytes))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_game_file")
		return
	}
	f, err := league.ParseGameFile(data)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_game_file")
		return
	}
	preview := r.URL.Query().Get("preview") == "1"
	standIns := r.URL.Query().Get("standIns") == "1" // the admin confirmed the stand-ins (2026-12-13)
	g, problems, err := league.ImportGameFile(r.Context(), s.db, id, number, f, s.now(), preview, standIns)
	if err != nil {
		s.writeGame(w, http.StatusOK, nil, err)
		return
	}
	view := gameFileView{Game: newSeriesGameView(g), Problems: problems, Saved: !preview && len(problems) == 0}
	switch {
	case view.Saved:
		s.audit(r, "series.game.file", fmt.Sprintf("series:%d", id), map[string]any{"game": number, "gameId": f.GameID, "scoreboard": view.Game})
	case !preview:
		writeJSON(w, http.StatusConflict, map[string]any{"error": "game_file_mismatch", "problems": problems})
		return
	}
	writeJSON(w, http.StatusOK, view)
}

// adminAttachMatch records a game from a Riot match ID, {"matchId":
// "BR1_3310192592"}, for up to refreshTime: a tournament-code game, since
// our key cannot see plain custom games.
func (s *server) adminAttachMatch(w http.ResponseWriter, r *http.Request) {
	id, number, ok := gamePath(w, r)
	if !ok {
		return
	}
	var body struct {
		MatchID string `json:"matchId"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	if s.ingest == nil {
		s.writePanel(w, 0, nil, accounts.ErrRiotUnavailable)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), refreshTime)
	defer cancel()
	g, err := s.ingest.Attach(ctx, id, number, body.MatchID)
	if errors.Is(err, context.DeadlineExceeded) {
		err = accounts.ErrRiotUnavailable
	}
	if err == nil {
		s.audit(r, "series.game.match", fmt.Sprintf("series:%d", id), map[string]any{"game": number, "matchId": g.MatchID})
	}
	s.writeGame(w, http.StatusOK, newSeriesGameView(g), err)
}

// adminDeleteGame removes a game.
func (s *server) adminDeleteGame(w http.ResponseWriter, r *http.Request) {
	id, number, ok := gamePath(w, r)
	if !ok {
		return
	}
	err := league.DeleteGame(r.Context(), s.db, id, number)
	if err == nil {
		s.audit(r, "series.game.delete", fmt.Sprintf("series:%d", id), map[string]int{"game": number})
	}
	s.writeGame(w, http.StatusNoContent, nil, err)
}

// adminChampions returns {"champions": [{key, id, name}]}, by name, for the
// scoreboard's champion picker.
func (s *server) adminChampions(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string][]cards.ChampionKey{"champions": cards.ChampionList()})
}
