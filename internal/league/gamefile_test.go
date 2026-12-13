package league_test

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/ThiVasconcelos/rakuzan_league/internal/league"
)

// lcuFile builds a client-format game file: JDG's five players blue and
// winning, MDP's red, each identified by the Riot ID given.
func lcuFile(t *testing.T, ids map[int64]string, jdgIDs, mdpIDs []int64, custom bool) []byte {
	t.Helper()
	lanes := []string{"TOP", "JUNGLE", "MIDDLE", "BOTTOM", "BOTTOM"}
	roles := []string{"SOLO", "NONE", "SOLO", "DUO_CARRY", "DUO_SUPPORT"}
	var participants, identities []map[string]any
	n := 0
	for side, team := range [][]int64{jdgIDs, mdpIDs} {
		for i, id := range team {
			n++
			participants = append(participants, map[string]any{
				"participantId": n, "teamId": 100 + 100*side, "championId": n,
				"stats": map[string]any{"win": side == 0, "kills": 2 + i, "deaths": 3, "assists": 4, "totalMinionsKilled": 180,
					"neutralMinionsKilled": 20, "goldEarned": 10000, "totalDamageDealtToChampions": 15000, "visionScore": 20},
				"timeline": map[string]any{"lane": lanes[i], "role": roles[i]},
			})
			name, tag := "", ""
			if rid := ids[id]; rid != "" {
				name, tag = rid[:len(rid)-len("#tag")], "tag"
			}
			identities = append(identities, map[string]any{"participantId": n, "player": map[string]any{"puuid": "", "gameName": name, "tagLine": tag}})
		}
	}
	gameType := "CUSTOM_GAME"
	if !custom {
		gameType = "MATCHED_GAME"
	}
	raw, err := json.Marshal(map[string]any{"gameId": 7001, "gameDuration": 1935, "gameCreation": int64(1797112800000), "gameType": gameType,
		"participants": participants, "participantIdentities": identities})
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// nameRosters gives each of the two rosters' first five players a Riot ID
// "Nick#tag" and returns them.
func nameRosters(t *testing.T, conn *sql.DB) (ids map[int64]string, jdgIDs, mdpIDs []int64) {
	t.Helper()
	ids = map[int64]string{}
	jdgIDs, mdpIDs = rosterOf(t, conn, jdg)[:5], rosterOf(t, conn, mdp)[:5]
	for _, id := range append(append([]int64{}, jdgIDs...), mdpIDs...) {
		name := fmt.Sprintf("Player %d", id)
		if _, err := conn.Exec(`UPDATE players SET riot_game_name = ?, riot_tag_line = 'tag', puuid = NULL WHERE id = ?`, name, id); err != nil {
			t.Fatal(err)
		}
		ids[id] = name + "#tag"
	}
	return ids, jdgIDs, mdpIDs
}

func TestParseGameFile(t *testing.T) {
	conn := played(t)
	ids, jdgIDs, mdpIDs := nameRosters(t, conn)
	f, err := league.ParseGameFile(lcuFile(t, ids, jdgIDs, mdpIDs, true))
	if err != nil || f.GameID != "7001" || f.Duration != 1935 || !f.Custom || len(f.Lines) != 10 || f.PlayedAt.IsZero() {
		t.Fatalf("client file = %+v, %v", f, err)
	}
	top, sup := f.Lines[0], f.Lines[4]
	if top.RiotID != ids[jdgIDs[0]] || !top.Blue || !top.Win || top.Position != "top" || top.CS != 200 || top.ChampionID != 1 ||
		sup.Position != "support" || f.Lines[9].Blue || f.Lines[9].Win {
		t.Errorf("lines = %+v", f.Lines)
	}
	v5 := []byte(`{"metadata": {"matchId": "BR1_9"}, "info": {"gameDuration": 1800, "gameCreation": 1765576800000, "gameType": "CUSTOM_GAME",
		"participants": [{"puuid": "p-1", "riotIdGameName": "A", "riotIdTagline": "BR1", "teamId": 200, "win": true, "championId": 3,
			"teamPosition": "UTILITY", "kills": 1, "deaths": 2, "assists": 3, "totalMinionsKilled": 30, "neutralMinionsKilled": 0,
			"goldEarned": 8000, "totalDamageDealtToChampions": 9000, "visionScore": 60}]}}`)
	if f, err := league.ParseGameFile(v5); err != nil || f.GameID != "BR1_9" || len(f.Lines) != 1 || f.Lines[0].Position != "support" ||
		f.Lines[0].Blue || f.Lines[0].RiotID != "A#BR1" || f.Lines[0].PUUID != "p-1" || f.Lines[0].VisionScore != 60 {
		t.Errorf("v5 file = %+v, %v", f, err)
	}
	for _, bad := range []string{`not json`, `{}`, `{"info": {"participants": []}}`, `[]`} {
		if _, err := league.ParseGameFile([]byte(bad)); !errors.Is(err, league.ErrInvalidGameFile) {
			t.Errorf("%s: err = %v, want ErrInvalidGameFile", bad, err)
		}
	}
}

func TestImportGameFile(t *testing.T) {
	conn := played(t)
	ids, jdgIDs, mdpIDs := nameRosters(t, conn)
	f, err := league.ParseGameFile(lcuFile(t, ids, jdgIDs, mdpIDs, true))
	if err != nil {
		t.Fatal(err)
	}
	// The preview: mapped, nothing stored.
	g, problems, err := league.ImportGameFile(t.Context(), conn, jdgMDP, 1, f, gameNow, true, false)
	if err != nil || len(problems) != 0 || len(g.Lines) != 10 || g.BlueTeamID != jdg || g.WinnerTeamID != jdg || g.Duration != 1935 ||
		g.PlayedAt != "2026-12-12T22:00:00Z" || g.Lines[0].Nickname == "" || g.Lines[0].PlayerID != jdgIDs[0] || g.Lines[0].Position != "top" ||
		g.Lines[4].Position != "support" || g.Lines[0].KillParticipation == nil {
		t.Fatalf("preview = %+v, %v, %v", g, problems, err)
	}
	if games, _ := league.Games(t.Context(), conn, jdgMDP); len(games) != 0 {
		t.Error("the preview stored the game")
	}
	// Saved: the game as a typed scoreboard.
	g, problems, err = league.ImportGameFile(t.Context(), conn, jdgMDP, 1, f, gameNow, false, false)
	if err != nil || len(problems) != 0 || g.MatchID != "" || len(g.Lines) != 10 {
		t.Fatalf("save = %+v, %v, %v", g, problems, err)
	}
	if games, _ := league.Games(t.Context(), conn, jdgMDP); len(games) != 1 || games[0].Lines[0].Kills != 2 || games[0].Duration != 1935 {
		t.Errorf("stored games = %+v", games)
	}
	// A Riot ID off the rosters: a problem naming it, nothing stored.
	ids2 := map[int64]string{}
	for k, v := range ids {
		ids2[k] = v
	}
	ids2[mdpIDs[2]] = "Stranger#tag"
	f2, _ := league.ParseGameFile(lcuFile(t, ids2, jdgIDs, mdpIDs, true))
	g, problems, err = league.ImportGameFile(t.Context(), conn, jdgMDP, 2, f2, gameNow, false, false)
	if err != nil || len(problems) != 1 || problems[0].Code != "unknown_player" || problems[0].RiotID != "Stranger#tag" || len(g.Lines) != 9 {
		t.Errorf("stranger = %+v, %v, %v", g, problems, err)
	}
	if games, _ := league.Games(t.Context(), conn, jdgMDP); len(games) != 1 {
		t.Error("a file with a problem stored a game")
	}
	// Riot IDs are matched whatever the case.
	for id, rid := range ids {
		ids[id] = rid[:1] + "LAYER" + rid[len("Player"):]
	}
	f3, _ := league.ParseGameFile(lcuFile(t, ids, jdgIDs, mdpIDs, true))
	if _, problems, err := league.ImportGameFile(t.Context(), conn, jdgMDP, 2, f3, gameNow, true, false); err != nil || len(problems) != 0 {
		t.Errorf("case-folded ids: %v, %v", problems, err)
	}
	// A game beyond the score: refused like any scoreboard.
	if _, _, err := league.ImportGameFile(t.Context(), conn, jdgMDP, 4, f, gameNow, true, false); !errors.Is(err, league.ErrInvalidGameNumber) && !errors.Is(err, league.ErrGameOutOfRange) {
		t.Errorf("game 4 = %v", err)
	}
}

// TestImportGameFileStandIn: a registered player off both rosters filled
// in for a side (2026-12-13): a stand_in problem naming them and the team
// until the admin confirms; then stored as a stand-in line, the rosters as
// they were.
func TestImportGameFileStandIn(t *testing.T) {
	conn := played(t)
	ids, jdgIDs, mdpIDs := nameRosters(t, conn)
	var fill int64
	if err := conn.QueryRowContext(t.Context(), `
		SELECT p.id FROM players p JOIN roster_entries r ON r.player_id = p.id AND r.status = 'approved'
		WHERE r.team_id NOT IN (?, ?) ORDER BY p.id LIMIT 1`, jdg, mdp).Scan(&fill); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.ExecContext(t.Context(), `UPDATE players SET riot_game_name = 'Fill', riot_tag_line = 'tag' WHERE id = ?`, fill); err != nil {
		t.Fatal(err)
	}
	ids[mdpIDs[2]] = "Fill#tag" // Fill played MDP's third lane
	f, err := league.ParseGameFile(lcuFile(t, ids, jdgIDs, mdpIDs, true))
	if err != nil {
		t.Fatal(err)
	}
	_, problems, err := league.ImportGameFile(t.Context(), conn, jdgMDP, 1, f, gameNow, false, false)
	if err != nil || len(problems) != 1 || problems[0].Code != "stand_in" || problems[0].RiotID != "Fill#tag" || problems[0].TeamID != mdp || problems[0].Nickname == "" {
		t.Fatalf("unconfirmed stand-in: %+v, %v", problems, err)
	}
	if games, _ := league.Games(t.Context(), conn, jdgMDP); len(games) != 0 {
		t.Fatal("an unconfirmed stand-in stored the game")
	}
	g, problems, err := league.ImportGameFile(t.Context(), conn, jdgMDP, 1, f, gameNow, false, true)
	if err != nil || len(problems) != 0 || len(g.Lines) != 10 {
		t.Fatalf("confirmed: %+v, %v, %v", g, problems, err)
	}
	games, _ := league.Games(t.Context(), conn, jdgMDP)
	stands := 0
	for _, l := range games[0].Lines {
		if l.StandIn {
			stands++
			if l.PlayerID != fill || l.TeamID != mdp {
				t.Errorf("stand-in line = %+v, want player %d for MDP", l, fill)
			}
		}
	}
	if stands != 1 {
		t.Errorf("%d stand-in lines, want 1", stands)
	}
	var onMDP bool
	_ = conn.QueryRowContext(t.Context(), `SELECT EXISTS (SELECT 1 FROM roster_entries WHERE team_id = ? AND player_id = ?)`, mdp, fill).Scan(&onMDP)
	if onMDP {
		t.Error("a stand-in joined the roster")
	}
}

// TestParseGameFileLatin1: a file whose UTF-8 was read as Latin-1 and
// written back (Windows PowerShell 5.1) is repaired; a right one is left
// as it is, accents and all (2026-12-13).
func TestParseGameFileLatin1(t *testing.T) {
	file := func(name string) []byte {
		return []byte(`{"metadata": {"matchId": "BR1_1"}, "info": {"gameDuration": 1800, "gameType": "CUSTOM_GAME",
			"participants": [{"riotIdGameName": "` + name + `", "riotIdTagline": "BR1", "teamId": 100, "win": true}]}}`)
	}
	broken := func(s string) string { // UTF-8 bytes read as Latin-1, then written as UTF-8
		out := []rune{}
		for _, b := range []byte(s) {
			out = append(out, rune(b))
		}
		return string(out)
	}
	for _, tt := range []struct{ in, want string }{
		{"Bulhões", "Bulhões"},
		{broken("Bulhões"), "Bulhões"},
		{broken("Himmel o Herói"), "Himmel o Herói"},
		{broken("ラウフ Ω"), "ラウフ Ω"},
		{"ラウフ Ω", "ラウフ Ω"},
		{"Héroi", "Héroi"},
		{"plain", "plain"},
	} {
		f, err := league.ParseGameFile(file(tt.in))
		if err != nil || f.Lines[0].RiotID != tt.want+"#BR1" {
			t.Errorf("%q: %+v, %v; want %q", tt.in, f.Lines, err, tt.want)
		}
	}
}

// TestInferPositions: a custom game's lanes are Riot's guess from where each
// player stood; the file of 2026-12-12 put a top laner (Teleport, 294 lane
// minions) and the jungler (Smite) both at JUNGLE and the support at
// MIDDLE. Smite, the support role, the file's unique guesses and Teleport
// settle it: Kyppe top, Jovi jungle (2026-12-13).
func TestInferPositions(t *testing.T) {
	type p struct {
		name, lane, role     string
		s1, s2, cs, jcs, rbi int
	}
	// Blue as the file had it, quests included; red with no quest items, the
	// spells and roles alone settling it.
	blue := []p{
		{"Kyppe", "JUNGLE", "NONE", 12, 4, 294, 0, 1221},
		{"Jovi", "JUNGLE", "NONE", 11, 4, 39, 199, 1209},
		{"Ortale", "MIDDLE", "CARRY", 14, 4, 236, 0, 1206},
		{"Bulhoes", "BOTTOM", "SOLO", 4, 3, 234, 4, 3006},
		{"Pikachu", "MIDDLE", "SUPPORT", 7, 4, 31, 0, 2055},
	}
	red := []p{
		{"Sato", "JUNGLE", "NONE", 14, 4, 213, 0, 0},
		{"Kairuus", "JUNGLE", "NONE", 11, 4, 15, 170, 0},
		{"Yato", "MIDDLE", "SOLO", 21, 4, 183, 0, 0},
		{"Gala", "BOTTOM", "CARRY", 4, 21, 242, 16, 0},
		{"Bsan", "BOTTOM", "SUPPORT", 4, 3, 21, 4, 0},
	}
	var parts, ids []string
	n := 0
	for team, side := range map[int][]p{100: blue, 200: red} {
		for _, x := range side {
			n++
			parts = append(parts, fmt.Sprintf(`{"participantId": %d, "teamId": %d, "championId": %d, "spell1Id": %d, "spell2Id": %d,
				"stats": {"win": %v, "totalMinionsKilled": %d, "neutralMinionsKilled": %d, "roleBoundItem": %d}, "timeline": {"lane": %q, "role": %q}}`,
				n, team, n, x.s1, x.s2, team == 100, x.cs, x.jcs, x.rbi, x.lane, x.role))
			ids = append(ids, fmt.Sprintf(`{"participantId": %d, "player": {"gameName": %q, "tagLine": "BR1"}}`, n, x.name))
		}
	}
	f, err := league.ParseGameFile([]byte(`{"gameId": 1, "gameDuration": 1800, "gameType": "CUSTOM_GAME", "participants": [` +
		strings.Join(parts, ",") + `], "participantIdentities": [` + strings.Join(ids, ",") + `]}`))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]league.Position{"Kyppe": "top", "Jovi": "jungle", "Ortale": "mid", "Bulhoes": "bot", "Pikachu": "support",
		"Sato": "top", "Kairuus": "jungle", "Yato": "mid", "Gala": "bot", "Bsan": "support"}
	for _, l := range f.Lines {
		name, _, _ := strings.Cut(l.RiotID, "#")
		if l.Position != want[name] {
			t.Errorf("%s at %q, want %q", name, l.Position, want[name])
		}
	}
}
