package cards

import (
	_ "embed"
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"sync"
)

// champions.json maps a championId to its Data Dragon id and en_US name,
// from Data Dragon 16.23.1 champion.json. Refresh it when a champion is
// released; until then the match's championName stands in for both.
//
//go:embed champions.json
var championsJSON []byte

var championTable = sync.OnceValue(func() map[string]Champion {
	var table map[string]Champion
	if err := json.Unmarshal(championsJSON, &table); err != nil {
		panic("cards: champions.json: " + err.Error())
	}
	return table
})

// ChampionOf returns the Data Dragon id and name of a championId. match-v5's
// championName is the Data Dragon id with one known exception
// (FiddleSticks), so it is only the fallback.
func ChampionOf(key int, matchName string) Champion {
	if c, ok := ChampionByKey(key); ok {
		return c
	}
	return Champion{ID: matchName, Name: matchName}
}

// ChampionByKey returns the champion of a championId in the embedded table.
func ChampionByKey(key int) (Champion, bool) {
	c, ok := championTable()[strconv.Itoa(key)]
	return c, ok
}

// ChampionKey is a champion with its championId, as the admin's scoreboard
// picker lists it.
type ChampionKey struct {
	Key int `json:"key"`
	Champion
}

// ChampionList returns every champion of the embedded table, by name.
func ChampionList() []ChampionKey {
	out := make([]ChampionKey, 0, len(championTable()))
	for key, c := range championTable() {
		k, err := strconv.Atoi(key)
		if err != nil {
			panic("cards: champions.json key " + key)
		}
		out = append(out, ChampionKey{Key: k, Champion: c})
	}
	slices.SortFunc(out, func(a, b ChampionKey) int { return strings.Compare(a.Name, b.Name) })
	return out
}
