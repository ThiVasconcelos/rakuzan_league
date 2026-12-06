package riot

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strconv"
)

// The Tournament API (docs/riot_data.md, Tournament codes): tournament-v5
// for real lobby codes, which needs a Production key granted the API, or
// Riot's tournament-stub-v5, which answers any key with fake codes and no
// lobby. Both live on the regional host and share the app rate limits.

// TournamentMode selects the Tournament API: RIOT_TOURNAMENT.
type TournamentMode string

const (
	TournamentOff  TournamentMode = "off"
	TournamentStub TournamentMode = "stub"
	TournamentReal TournamentMode = "real"
)

// ParseTournamentMode reads RIOT_TOURNAMENT; empty is TournamentOff.
func ParseTournamentMode(s string) (TournamentMode, error) {
	switch m := TournamentMode(s); m {
	case "":
		return TournamentOff, nil
	case TournamentOff, TournamentStub, TournamentReal:
		return m, nil
	}
	return "", fmt.Errorf("riot: tournament mode %q: want off, stub or real", s)
}

// TournamentRegion is the provider region of the BR shard.
const TournamentRegion = "BR"

// ErrStubGames is returned for games by code in stub mode: the stub plays
// no game, and tournament-stub-v5 has no such endpoint.
var ErrStubGames = errors.New("riot: tournament-stub-v5 has no games by code")

// Code parameters of a 5v5 championship lobby (tournament-v5
// TournamentCodeParametersV5).
const (
	PickTournamentDraft = "TOURNAMENT_DRAFT"
	MapSummonersRift    = "SUMMONERS_RIFT"
	SpectatorAll        = "ALL"
)

// CodeParams are the settings of a tournament code's lobby. An empty
// AllowedParticipants lets anyone with the code join. EnoughPlayers asks
// Riot to refuse a code whose AllowedParticipants cannot fill both teams.
type CodeParams struct {
	AllowedParticipants []string `json:"allowedParticipants,omitempty"` // PUUIDs
	Metadata            string   `json:"metadata,omitempty"`
	TeamSize            int      `json:"teamSize"` // 1..5
	PickType            string   `json:"pickType"`
	MapType             string   `json:"mapType"`
	SpectatorType       string   `json:"spectatorType"`
	EnoughPlayers       bool     `json:"enoughPlayers"`
}

// TournamentGame is a game Riot played with a tournament code; its match
// ID is the platform's prefix and GameID.
type TournamentGame struct {
	GameID    int64  `json:"gameId"`
	ShortCode string `json:"shortCode"`
}

// LobbyEvent is one event of a tournament code's lobby: a player joining,
// switching teams or leaving, champion select starting, the game starting.
type LobbyEvent struct {
	Timestamp string `json:"timestamp"` // as Riot writes it: the stub's is "Sat Dec 05 20:31:06 UTC 2026"
	EventType string `json:"eventType"`
	PUUID     string `json:"puuid"`
}

// Tournament is the Tournament API in one mode, on the client's key and
// rate limits; it embeds the client for the match-v5 and account calls.
type Tournament struct {
	*Client
	base string // path prefix
	stub bool
}

// Tournament returns the Tournament API: Riot's stub when stub is set,
// else tournament-v5.
func (c *Client) Tournament(stub bool) *Tournament {
	t := &Tournament{Client: c, base: "/lol/tournament/v5", stub: stub}
	if stub {
		t.base = "/lol/tournament-stub/v5"
	}
	return t
}

// RegisterProvider registers a tournament provider whose games Riot
// reports by POSTing to callbackURL, and returns its id.
func (t *Tournament) RegisterProvider(ctx context.Context, region, callbackURL string) (int64, error) {
	var id int64
	err := t.post(ctx, map[string]string{"region": region, "url": callbackURL}, t.region, nil, &id, t.base+"/providers")
	return id, err
}

// RegisterTournament registers a tournament of the provider and returns
// its id.
func (t *Tournament) RegisterTournament(ctx context.Context, providerID int64, name string) (int64, error) {
	var id int64
	err := t.post(ctx, map[string]any{"providerId": providerID, "name": name}, t.region, nil, &id, t.base+"/tournaments")
	return id, err
}

// CreateCodes creates count codes of the tournament with the lobby
// settings p.
func (t *Tournament) CreateCodes(ctx context.Context, tournamentID int64, count int, p CodeParams) ([]string, error) {
	if count < 1 || count > 1000 {
		return nil, fmt.Errorf("riot: tournament code count %d outside 1..1000", count)
	}
	query := url.Values{"count": {strconv.Itoa(count)}, "tournamentId": {strconv.FormatInt(tournamentID, 10)}}
	var codes []string
	err := t.post(ctx, p, t.region, query, &codes, t.base+"/codes")
	return codes, err
}

// GamesByCode returns the games played with a code; ErrStubGames in stub
// mode, without a request.
func (t *Tournament) GamesByCode(ctx context.Context, code string) ([]TournamentGame, error) {
	if t.stub {
		return nil, ErrStubGames
	}
	var games []TournamentGame
	err := t.get(ctx, t.region, nil, &games, t.base+"/games/by-code/%s", code)
	return games, err
}

// LobbyEvents returns the events of a code's lobby, oldest first.
func (t *Tournament) LobbyEvents(ctx context.Context, code string) ([]LobbyEvent, error) {
	var events struct {
		EventList []LobbyEvent `json:"eventList"`
	}
	err := t.get(ctx, t.region, nil, &events, t.base+"/lobby-events/by-code/%s", code)
	return events.EventList, err
}
