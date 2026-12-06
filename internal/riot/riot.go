// Package riot is a minimal Riot Games API client for a Brazilian league:
// platform br1, regional routing americas. What each endpoint returns and
// its limits: docs/riot_data.md.
package riot

import (
	"errors"
	"strings"
	"time"
	"unicode"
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

// Riot ID length limits, in characters (any script: "PIT#猫CAT" is one):
// Riot's maximums, and no minimum beyond a character each — the user,
// 2026-12-06: players with names in other scripts were turned away, and a
// name that is too short for Riot is an account Riot does not find.
const (
	minGameName, maxGameName = 1, 16
	minTagLine, maxTagLine   = 1, 5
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

// IDKey returns the key of a Riot ID ("Name#TAG", or either half): Riot IDs
// ignore case, so two of them name the same account exactly when their keys
// are equal. Case folds in every script, as strings.EqualFold folds it:
// "JOÃO BIGODE#GAREN" and "joão bigode#garen" share a key. SQLite's NOCASE
// folds only A to Z; SQL compares Riot IDs with the riot_id collation,
// built on this key (internal/db).
func IDKey(id string) string {
	return strings.Map(func(r rune) rune {
		key := r // the smallest rune of r's case orbit
		for f := unicode.SimpleFold(r); f != r; f = unicode.SimpleFold(f) {
			key = min(key, f)
		}
		return key
	}, id)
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
