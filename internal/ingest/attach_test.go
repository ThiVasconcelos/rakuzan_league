package ingest

import (
	"encoding/json"
	"errors"
	"fmt"
	"testing"

	"github.com/ThiVasconcelos/rakuzan_league/internal/league"
)

func TestParseMatchID(t *testing.T) {
	accepted := map[string]string{
		"BR1_3310192592":     "BR1_3310192592",
		"br1_3310192592":     "BR1_3310192592",
		"Br1_42":             "BR1_42",
		"3310192592":         "BR1_3310192592",
		"  BR1_3310192592\n": "BR1_3310192592",
		"0042":               "BR1_42",
	}
	for in, want := range accepted {
		if got, err := ParseMatchID(in); err != nil || got != want {
			t.Errorf("ParseMatchID(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, in := range []string{"", "BR1_", "NA1_3310192592", "BR1_-5", "BR1_+5", "BR1_12a", "0", "BR1 123", "abc",
		"BR1_99999999999999999999", "BR1__42"} {
		if got, err := ParseMatchID(in); !errors.Is(err, ErrInvalidMatchID) {
			t.Errorf("ParseMatchID(%q) = %q, %v; want ErrInvalidMatchID", in, got, err)
		}
	}
}

// customMatch is a finished tournament-code game of JDG (blue, won) against
// MDP: each side's first five roster players, linked as p<id>.
func customMatch(t *testing.T, players [2][]int64, edit func(info map[string]any)) json.RawMessage {
	t.Helper()
	positions := []string{"TOP", "JUNGLE", "MIDDLE", "BOTTOM", "UTILITY"}
	var participants []any
	for side, team := range players {
		for i, id := range team[:5] {
			p := map[string]any{"puuid": fmt.Sprintf("p%d", id), "teamId": 100 * (side + 1), "teamPosition": positions[i],
				"championId": 1 + i + 5*side, "win": side == 0, "timePlayed": 1900,
				"kills": 3, "deaths": 2, "assists": 4, "totalMinionsKilled": 180, "neutralMinionsKilled": 12,
				"goldEarned": 11000, "totalDamageDealtToChampions": 16000, "visionScore": 22,
				"challenges": map[string]any{"teamDamagePercentage": 0.2}}
			participants = append(participants, p)
		}
	}
	info := map[string]any{"queueId": 0, "mapId": 11, "gameDuration": 1900, "gameStartTimestamp": 1797112800000,
		"endOfGameResult": "GameComplete", "participants": participants}
	if edit != nil {
		edit(info)
	}
	raw, err := json.Marshal(map[string]any{"metadata": map[string]any{"matchId": "BR1_77"}, "info": info})
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestAttach(t *testing.T) {
	const jdgMDP, jdg, mdp = 1, 1, 6
	tests := []struct {
		name      string
		number    int
		id        string
		edit      func(info map[string]any) // nil match: Riot answers 404
		noMatch   bool
		want      error
		wantCalls int
	}{
		{"a tournament-code game, then its timeline", 1, "br1_77", nil, false, nil, 2},
		{"a plain custom game answers 404", 1, "BR1_77", nil, true, ErrMatchNotFound, 1},
		{"a ranked game", 1, "BR1_77", func(info map[string]any) { info["queueId"] = 420 }, false, ErrMatchNotCustom, 1},
		{"another map", 1, "BR1_77", func(info map[string]any) { info["mapId"] = 12 }, false, ErrMatchNotCustom, 1},
		{"a remade ranked game", 1, "BR1_77", func(info map[string]any) {
			info["queueId"] = 420
			info["participants"].([]any)[0].(map[string]any)["gameEndedInEarlySurrender"] = true
		}, false, ErrMatchNotCustom, 1},
		{"a remake", 1, "BR1_77", func(info map[string]any) {
			info["participants"].([]any)[0].(map[string]any)["gameEndedInEarlySurrender"] = true
		}, false, ErrMatchIncomplete, 1},
		{"unfinished", 1, "BR1_77", func(info map[string]any) { info["endOfGameResult"] = "Abort_TooFewPlayers" }, false, ErrMatchIncomplete, 1},
		{"a bad ID asks Riot nothing", 1, "NA1_77", nil, false, ErrInvalidMatchID, 0},
		{"a game beyond the games played asks Riot nothing", 3, "BR1_77", nil, false, league.ErrGameOutOfRange, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := &fakeRiot{matches: map[string]json.RawMessage{}}
			in, conn := newIngester(t, f)
			if err := league.RecordResult(t.Context(), conn, jdgMDP, 2, 0); err != nil {
				t.Fatal(err)
			}
			exec(t, conn, `UPDATE players SET puuid = 'p' || id`)
			var players [2][]int64
			for side, team := range []int64{jdg, mdp} {
				rows, err := conn.Query(`SELECT player_id FROM roster_entries WHERE team_id = ? AND status = 'approved' ORDER BY player_id`, team)
				if err != nil {
					t.Fatal(err)
				}
				for rows.Next() {
					var id int64
					rows.Scan(&id)
					players[side] = append(players[side], id)
				}
				rows.Close()
			}
			if !tt.noMatch {
				f.matches["BR1_77"] = customMatch(t, players, tt.edit)
			}
			g, err := in.Attach(t.Context(), jdgMDP, tt.number, tt.id)
			if !errors.Is(err, tt.want) || len(f.calls) != tt.wantCalls {
				t.Fatalf("err = %v, calls %v; want %v, %d calls", err, f.calls, tt.want, tt.wantCalls)
			}
			if err != nil {
				if n := count(t, conn, `SELECT COUNT(*) FROM riot_matches`); n != 0 {
					t.Errorf("%d matches stored by a refused attach", n)
				}
				return
			}
			if g.MatchID != "BR1_77" || g.BlueTeamID != jdg || g.WinnerTeamID != jdg || g.Duration != 1900 ||
				g.PlayedAt != "2026-12-12T22:00:00Z" || len(g.Lines) != 10 {
				t.Fatalf("game = %+v", g)
			}
			// cs is lane plus jungle; the damage share from challenges, kill
			// participation from the team totals (absent from challenges).
			top := g.Lines[0]
			if top.CS != 192 || top.Position != "top" || *top.DamageShare != 0.2 || *top.KillParticipation != 7.0/15 {
				t.Errorf("top line = %+v", top)
			}
			if n := count(t, conn, `SELECT COUNT(*) FROM riot_matches WHERE match_id = 'BR1_77' AND queue_id = 0`); n != 1 {
				t.Errorf("%d stored matches", n)
			}
			if n := count(t, conn, `SELECT COUNT(*) FROM player_matches WHERE match_id = 'BR1_77' AND queue_id = 0`); n != 10 {
				t.Errorf("%d player matches", n)
			}
		})
	}
}
