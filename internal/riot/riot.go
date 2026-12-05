// Package riot is a minimal Riot Games API client for a Brazilian league:
// platform br1, regional routing americas. What each endpoint returns and
// its limits: docs/riot_data.md.
package riot

import (
	"errors"
	"strings"
	"time"
	"unicode/utf8"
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

// Riot ID length limits, in characters: "Name#TAG".
const (
	minGameName, maxGameName = 3, 16
	minTagLine, maxTagLine   = 3, 5
)

// ParseRiotID splits a Riot ID, "Name#TAG", into game name and tag line,
// without the spaces around either. It checks the shape and Riot's length
// limits, not that the account exists.
func ParseRiotID(id string) (gameName, tagLine string, ok bool) {
	gameName, tagLine, ok = strings.Cut(id, "#")
	if !ok || strings.Contains(tagLine, "#") {
		return "", "", false
	}
	gameName, tagLine = strings.TrimSpace(gameName), strings.TrimSpace(tagLine)
	if n := utf8.RuneCountInString(gameName); n < minGameName || n > maxGameName {
		return "", "", false
	}
	if n := utf8.RuneCountInString(tagLine); n < minTagLine || n > maxTagLine {
		return "", "", false
	}
	return gameName, tagLine, true
}

// Summoner is the summoner-v4 profile of an account.
type Summoner struct {
	ProfileIconID int `json:"profileIconId"`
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
