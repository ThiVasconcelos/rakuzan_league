package ingest

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/ThiVasconcelos/rakuzan_league/internal/cards"
	"github.com/ThiVasconcelos/rakuzan_league/internal/league"
	"github.com/ThiVasconcelos/rakuzan_league/internal/riot"
)

// Refusals of an attach; the API answers each with its own code.
var (
	ErrInvalidMatchID  = errors.New("ingest: invalid match ID")
	ErrMatchNotFound   = errors.New("ingest: match not found") // also what a plain custom game answers
	ErrMatchNotCustom  = errors.New("ingest: not a custom game on Summoner's Rift")
	ErrMatchNotRift    = errors.New("ingest: not a game on Summoner's Rift")
	ErrMatchIncomplete = errors.New("ingest: remade or unfinished match")
)

const (
	customQueue   = 0  // match-v5 queueId of a custom or tournament-code game
	summonersRift = 11 // match-v5 mapId
	blueTeam      = 100
	matchIDPrefix = "BR1_"
)

// ParseMatchID reads a match ID as an admin pastes it: BR1_<digits>, the
// prefix in any case, or the digits alone. It returns the canonical ID.
func ParseMatchID(s string) (string, error) {
	digits, _ := strings.CutPrefix(strings.ToUpper(strings.TrimSpace(s)), matchIDPrefix)
	n, err := strconv.ParseUint(digits, 10, 64)
	if err != nil || n == 0 {
		return "", ErrInvalidMatchID
	}
	return matchIDPrefix + strconv.FormatUint(n, 10), nil
}

// Attach records game number of a series from a Riot match: a
// tournament-code game, since our key cannot see plain custom games
// (docs/riot_data.md, Championship games). It fetches the detail, refuses
// anything but a finished custom game on Summoner's Rift, and stores the
// match for the cards with the game (league.AttachMatch). ctx bounds it.
func (in *Ingester) Attach(ctx context.Context, seriesID int64, number int, rawID string) (league.SeriesGame, error) {
	id, err := ParseMatchID(rawID)
	if err != nil {
		return league.SeriesGame{}, err
	}
	if err := league.CheckGameSlot(ctx, in.db, seriesID, number); err != nil {
		return league.SeriesGame{}, err
	}
	raw, err := in.riot.Match(ctx, id)
	if errors.Is(err, riot.ErrNotFound) {
		return league.SeriesGame{}, ErrMatchNotFound
	}
	if err != nil {
		return league.SeriesGame{}, fmt.Errorf("match %s: %w", id, err)
	}
	game, err := ReadMatch(id, raw)
	// Not a custom game on the Rift is the first refusal, a remade ranked
	// game included.
	if errors.Is(err, ErrMatchNotRift) || errors.Is(err, ErrMatchIncomplete) && game.QueueID != customQueue {
		return league.SeriesGame{}, ErrMatchNotCustom
	}
	if err != nil {
		return league.SeriesGame{}, err
	}
	return in.AttachDetail(ctx, seriesID, number, raw, game)
}

// AttachDetail is Attach with the match in hand: its detail and the game
// ReadMatch read from it — a tournament code's game, which
// internal/tournament fetched to check the code. It refuses anything but
// a custom game.
func (in *Ingester) AttachDetail(ctx context.Context, seriesID int64, number int, raw json.RawMessage,
	game league.MatchGame) (league.SeriesGame, error) {
	if game.QueueID != customQueue {
		return league.SeriesGame{}, ErrMatchNotCustom
	}
	id := game.MatchID
	data, err := gzipBytes(raw)
	if err != nil {
		return league.SeriesGame{}, err
	}
	sg, err := league.AttachMatch(ctx, in.db, seriesID, number, game, func(tx *sql.Tx) error {
		// Queue 0 rows: cards.Sync derives their card_games rows like any
		// match, and the ranked view never reads queue 0.
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO riot_matches (match_id, queue_id, game_start, game_duration, remake, data, fetched_at)
			VALUES (?, ?, ?, ?, 0, ?, ?)
			ON CONFLICT (match_id) DO NOTHING`,
			id, customQueue, game.PlayedAt.UTC().Format(time.RFC3339), game.Duration, data, in.timestamp()); err != nil {
			return fmt.Errorf("store match %s: %w", id, err)
		}
		for _, l := range game.Lines {
			if _, err := tx.ExecContext(ctx,
				`INSERT OR IGNORE INTO player_matches (puuid, match_id, queue_id) VALUES (?, ?, ?)`,
				l.PUUID, id, customQueue); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return sg, err
	}
	// Best effort: the next collection run fetches a timeline missed here.
	if err := in.FetchTimeline(ctx, id); err != nil {
		in.logger.Warn("attached match timeline not stored", "match_id", id, "err", err)
	}
	return sg, nil
}

// ReadMatch reads a game's scoreboard from a match-v5 detail, as Attach
// stores a championship game: cs is lane plus jungle CS, gold goldEarned,
// damage to champions, vision score; kill participation and damage share
// from challenges (league.SetShares computes a missing one from the team
// totals); each line's TeamID is the match's (100 blue, 200 red). It takes
// any queue on Summoner's Rift — the admin's test games read normal and
// ranked games too (internal/tournament) — and refuses another map
// (ErrMatchNotRift), and a remake, an unfinished game or one outside 10
// to 90 minutes (ErrMatchIncomplete). A refused game still carries the
// match's queue, tournament code, duration and start, without lines.
func ReadMatch(id string, raw json.RawMessage) (league.MatchGame, error) {
	var m struct {
		Info struct {
			QueueID            int    `json:"queueId"`
			MapID              int    `json:"mapId"`
			TournamentCode     string `json:"tournamentCode"`
			GameDuration       int    `json:"gameDuration"`       // seconds
			GameStartTimestamp int64  `json:"gameStartTimestamp"` // epoch ms
			Participants       []struct {
				PUUID                       string `json:"puuid"`
				TeamID                      int    `json:"teamId"`
				ChampionID                  int    `json:"championId"`
				Win                         bool   `json:"win"`
				Kills                       int    `json:"kills"`
				Deaths                      int    `json:"deaths"`
				Assists                     int    `json:"assists"`
				TotalMinionsKilled          int    `json:"totalMinionsKilled"`
				NeutralMinionsKilled        int    `json:"neutralMinionsKilled"`
				GoldEarned                  int    `json:"goldEarned"`
				TotalDamageDealtToChampions int    `json:"totalDamageDealtToChampions"`
				VisionScore                 int    `json:"visionScore"`
				Challenges                  struct {
					KillParticipation    *float64 `json:"killParticipation"`
					TeamDamagePercentage *float64 `json:"teamDamagePercentage"`
				} `json:"challenges"`
			} `json:"participants"`
		} `json:"info"`
	}
	if err := json.Unmarshal(raw, &m); err != nil {
		return league.MatchGame{}, fmt.Errorf("match %s: %w", id, err)
	}
	g := league.MatchGame{MatchID: id, QueueID: m.Info.QueueID, TournamentCode: m.Info.TournamentCode,
		Duration: m.Info.GameDuration, PlayedAt: time.UnixMilli(m.Info.GameStartTimestamp)}
	if m.Info.MapID != summonersRift {
		return g, ErrMatchNotRift
	}
	// The cards' derivation applies the remake rule; its rows carry the
	// league position of each teamPosition.
	rows := cards.DeriveMatch(raw)
	if len(rows) == 0 || m.Info.GameDuration < league.GameMinDuration || m.Info.GameDuration > league.GameMaxDuration {
		return g, ErrMatchIncomplete
	}
	position := map[string]league.Position{}
	for _, r := range rows {
		position[r.PUUID] = r.Position
	}
	for _, p := range m.Info.Participants {
		l := league.MatchLine{Blue: p.TeamID == blueTeam, GameLine: league.GameLine{
			TeamID: int64(p.TeamID), PUUID: p.PUUID, Position: position[p.PUUID], ChampionID: p.ChampionID,
			Kills: p.Kills, Deaths: p.Deaths, Assists: p.Assists, CS: p.TotalMinionsKilled + p.NeutralMinionsKilled,
			Gold: p.GoldEarned, Damage: p.TotalDamageDealtToChampions, VisionScore: p.VisionScore,
			KillParticipation: p.Challenges.KillParticipation, DamageShare: p.Challenges.TeamDamagePercentage,
		}}
		g.BlueWon = g.BlueWon || l.Blue && p.Win
		g.Lines = append(g.Lines, l)
	}
	return g, nil
}
