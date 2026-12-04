package cards

import (
	_ "embed"
	"encoding/json"
	"strconv"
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

// champion returns the Data Dragon id and name of a championId. match-v5's
// championName is the Data Dragon id with one known exception
// (FiddleSticks), so it is only the fallback.
func champion(id int, matchName string) Champion {
	if c, ok := championTable()[strconv.Itoa(id)]; ok {
		return c
	}
	return Champion{ID: matchName, Name: matchName}
}
