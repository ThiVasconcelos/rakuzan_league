package api

import (
	"cmp"
	"errors"
	"net/http"
	"slices"
	"strconv"

	"github.com/ThiVasconcelos/rakuzan_league/internal/cards"
	"github.com/ThiVasconcelos/rakuzan_league/internal/league"
	"github.com/ThiVasconcelos/rakuzan_league/internal/stats"
)

// playerRoutes registers the routes for the players list and player pages (docs/players.md).
func (s *server) playerRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/players", s.players)
	mux.HandleFunc("GET /api/players/{id}", s.playerProfile)
}

// JSON shapes of GET /api/players and GET /api/players/{id}. Mirrored by
// web/src/players/api.ts.

// playersView is the players list: every team of the season in standings
// order, a team with no approved player yet included, then the players.
type playersView struct {
	Teams   []cards.Team `json:"teams"`
	Players []playerView `json:"players"`
}

// playerView is one player of the list: who they are, then their card front
// (cards.Front: status, position, queue, rank, stats, mainChampion). team is
// null for a free agent; substitute: on the team as a substitute; linked: a
// Discord user has claimed the player.
type playerView struct {
	ID         int64       `json:"id"`
	Slug       string      `json:"slug"`
	Nickname   string      `json:"nickname"`
	RiotID     *string     `json:"riotId"`
	Team       *cards.Team `json:"team"`
	President  bool        `json:"president"`
	FreeAgent  bool        `json:"freeAgent"`
	Substitute bool        `json:"substitute"`
	Linked     bool        `json:"linked"`
	cards.Front
}

// profileView is the player page: the card at the page's role (stats.Card:
// cards.Card, headlines, form), then what the page shows beyond it
// (cards.Extras: ranks, champions, firstGame, minGames).
type profileView struct {
	Slug       string     `json:"slug"`
	President  bool       `json:"president"`
	FreeAgent  bool       `json:"freeAgent"`
	Substitute bool       `json:"substitute"`
	Card       stats.Card `json:"card"`
	cards.Extras
}

// players returns playersView: the teams in standings order, then every
// player of the current season, each team's players in roster order in the
// teams' order, then the free agents by nickname.
func (s *server) players(w http.ResponseWriter, r *http.Request) {
	season, err := league.LoadCurrentSeason(r.Context(), s.db)
	if errors.Is(err, league.ErrNoSeason) {
		writeError(w, http.StatusNotFound, codeSeasonNotFound)
		return
	}
	if err != nil {
		s.fail(w, "load season", err)
		return
	}
	players, err := league.LoadSeasonPlayers(r.Context(), s.db, season.ID)
	if err != nil {
		s.fail(w, "load season players", err)
		return
	}
	standings := league.Standings(season.Teams, season.Stages)
	rank := map[int64]int{}
	for _, st := range standings {
		rank[st.TeamID] = st.Rank
	}
	teams := make([]cards.Team, 0, len(season.Teams))
	for _, t := range league.InStandings(season.Teams, standings) {
		text, err := league.TagTextColor(t.Color)
		if err != nil {
			s.fail(w, "team text color", err)
			return
		}
		teams = append(teams, cards.Team{ID: t.ID, Tag: t.Tag, Name: t.Name, Color: t.Color, TextColor: text, LogoURL: league.TeamLogoURL(t.ID, t.LogoVersion)})
	}
	byID := make(map[int64]*cards.Team, len(teams))
	for i := range teams {
		byID[teams[i].ID] = &teams[i]
	}
	teamRank := func(p league.SeasonPlayer) int {
		if p.Team == nil {
			return len(rank) + 1
		}
		return rank[p.Team.ID]
	}
	slices.SortStableFunc(players, func(a, b league.SeasonPlayer) int { return cmp.Compare(teamRank(a), teamRank(b)) })
	fronts, err := cards.Fronts(r.Context(), s.db, players)
	if err != nil {
		s.fail(w, "build card fronts", err)
		return
	}
	views := make([]playerView, 0, len(players))
	for _, p := range players {
		v := playerView{ID: p.ID, Slug: league.Slug(p.Nickname), Nickname: p.Nickname, President: p.President,
			FreeAgent: p.Team == nil, Substitute: p.Position == league.Substitute, Linked: p.Linked, Front: fronts[p.ID]}
		if p.RiotID != "" {
			v.RiotID = &p.RiotID
		}
		if p.Team != nil {
			v.Team = byID[p.Team.ID]
		}
		views = append(views, v)
	}
	writeJSON(w, http.StatusOK, playersView{Teams: teams, Players: views})
}

// playerProfile returns a player of the current season's list, the card at
// ?position= (a lane; none for each view's own position).
func (s *server) playerProfile(w http.ResponseWriter, r *http.Request) {
	p, ok := s.seasonPlayer(w, r)
	if !ok {
		return
	}
	role, ok := queryRole(w, r)
	if !ok {
		return
	}
	card, err := stats.BuildCard(r.Context(), s.db, p.ID, role)
	if err != nil {
		s.fail(w, "build player card", err)
		return
	}
	extras, err := cards.BuildExtras(r.Context(), s.db, p.PUUID, card.Queue)
	if err != nil {
		s.fail(w, "build player extras", err)
		return
	}
	writeJSON(w, http.StatusOK, profileView{Slug: league.Slug(p.Nickname), President: p.President,
		FreeAgent: p.Team == nil, Substitute: p.Position == league.Substitute, Card: card, Extras: extras})
}

// seasonPlayer returns the player the {id} path value names, if they are on
// the current season's list (docs/players.md). Otherwise it writes the
// error and returns false: a bad id is a 400; a pending player, or one
// outside the season, a 404 player_not_found.
func (s *server) seasonPlayer(w http.ResponseWriter, r *http.Request) (league.SeasonPlayer, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, codeInvalidPlayerID)
		return league.SeasonPlayer{}, false
	}
	seasonID, err := league.CurrentSeasonID(r.Context(), s.db)
	if errors.Is(err, league.ErrNoSeason) {
		writeError(w, http.StatusNotFound, codePlayerNotFound)
		return league.SeasonPlayer{}, false
	}
	if err != nil {
		s.fail(w, "load season", err)
		return league.SeasonPlayer{}, false
	}
	players, err := league.LoadSeasonPlayers(r.Context(), s.db, seasonID)
	if err != nil {
		s.fail(w, "load season players", err)
		return league.SeasonPlayer{}, false
	}
	i := slices.IndexFunc(players, func(p league.SeasonPlayer) bool { return p.ID == id })
	if i < 0 {
		writeError(w, http.StatusNotFound, codePlayerNotFound)
		return league.SeasonPlayer{}, false
	}
	return players[i], true
}
