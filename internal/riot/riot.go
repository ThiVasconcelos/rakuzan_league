// Package riot is a minimal Riot Games API client for a Brazilian league:
// platform br1, regional routing americas. What each endpoint returns and
// its limits: docs/riot_data.md.
package riot

import (
	"errors"
	"time"
)

// Ranked queues collected for player cards.
const (
	QueueRankedSolo = 420
	QueueRankedFlex = 440
)

// MaxMatchIDsPerPage is the largest count match-v5 accepts per page.
const MaxMatchIDsPerPage = 100

// ErrNotFound is returned when Riot answers 404.
var ErrNotFound = errors.New("riot: not found")

// Account is an account-v1 Riot account.
type Account struct {
	PUUID    string `json:"puuid"`
	GameName string `json:"gameName"`
	TagLine  string `json:"tagLine"`
}

// LeagueEntry is one league-v4 ranked queue entry.
type LeagueEntry struct {
	QueueType    string `json:"queueType"`
	Tier         string `json:"tier"`
	Rank         string `json:"rank"`
	LeaguePoints int    `json:"leaguePoints"`
	Wins         int    `json:"wins"`
	Losses       int    `json:"losses"`
}

// MatchIDsQuery filters a page of match-v5 match IDs, newest first.
type MatchIDsQuery struct {
	Queue     int       // 0: every queue
	StartTime time.Time // zero: no lower bound
	Start     int
	Count     int // 1..MaxMatchIDsPerPage
}
