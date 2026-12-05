package league_test

import (
	"path/filepath"
	"testing"

	"github.com/ThiVasconcelos/rakuzan_league/internal/db"
	"github.com/ThiVasconcelos/rakuzan_league/internal/league"
)

func TestSlug(t *testing.T) {
	tests := []struct{ nickname, want string }{
		{"Pitbull", "pitbull"},
		{"Cenoura Milanesa", "cenoura-milanesa"},
		{"Bulhões", "bulhoes"},
		{"João Bigode", "joao-bigode"},
		{"Pikachu Dormindo (Mimi)", "pikachu-dormindo-mimi"},
		{"Gio (Sahip)", "gio-sahip"},
		{"  xX_Açaí_Xx  ", "xx-acai-xx"},
		{"D'Arc", "darc"},
		{"T1 Faker", "t1-faker"},
		{"ÉDÜ", "edu"},
		{"李", "player"},
		{"!!!", "player"},
	}
	for _, tt := range tests {
		if got := league.Slug(tt.nickname); got != tt.want {
			t.Errorf("Slug(%q) = %q, want %q", tt.nickname, got, tt.want)
		}
	}
}

func TestLoadSeasonPlayers(t *testing.T) {
	ctx := t.Context()
	conn, err := db.Open(ctx, filepath.Join(t.TempDir(), "league.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := conn.ExecContext(ctx, query, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO users (id, discord_id, name, created_at, last_login_at) VALUES (1, '1', 'u', '', '')`)
	exec(`INSERT INTO seasons (id, slug, name, timezone) VALUES (1, 'old', 'Old', 'America/Sao_Paulo'),
		(2, 's', 'Season', 'America/Sao_Paulo')`)
	exec(`INSERT INTO teams (id, season_id, tag, name, color) VALUES (1, 1, 'OLD', 'Old', '#b8892f'),
		(2, 2, 'GEN', 'Geralmente é Noob', '#b8892f'), (3, 2, 'ACC', 'Acchetta', '#8e5bd6')`)
	exec(`INSERT INTO users (id, discord_id, name, created_at, last_login_at) VALUES (2, '2', 'v', '', '')`)
	exec(`INSERT INTO players (id, nickname, riot_game_name, riot_tag_line, puuid, user_id) VALUES
		(1, 'Zeta', 'zeta', 'BR1', 'p1', 2), (2, 'alpha', NULL, NULL, NULL, NULL), (3, 'Mid', NULL, NULL, NULL, NULL),
		(4, 'Pending', NULL, NULL, NULL, NULL), (5, 'Old timer', NULL, NULL, NULL, NULL), (6, 'Free', 'free', 'BR1', 'p6', 1),
		(7, 'Waiting', NULL, NULL, NULL, NULL), (8, 'Signed', NULL, NULL, NULL, NULL), (9, 'Both', NULL, NULL, NULL, NULL)`)
	exec(`INSERT INTO roster_entries (team_id, player_id, position, is_president, status) VALUES
		(3, 1, NULL, 0, 'approved'), (3, 2, NULL, 1, 'approved'), (2, 3, 'mid', 0, 'approved'),
		(2, 4, 'top', 0, 'pending'), (1, 5, 'top', 0, 'approved'), (2, 8, 'support', 0, 'approved'),
		(3, 9, 'top', 0, 'approved'), (2, 9, 'bot', 0, 'approved')`)
	exec(`INSERT INTO free_agents (season_id, player_id, user_id, status, created_at) VALUES
		(2, 6, 1, 'approved', ''), (2, 7, 1, 'pending', ''), (2, 8, NULL, 'signed', ''), (1, 5, NULL, 'approved', '')`)

	got, err := league.LoadSeasonPlayers(ctx, conn, 2)
	if err != nil {
		t.Fatal(err)
	}
	type row struct {
		id        int64
		team      string
		position  league.Position
		president bool
		riotID    string
		linked    bool
	}
	want := []row{
		{3, "GEN", "mid", false, "", false},
		{9, "GEN", "bot", false, "", false}, // on two teams: the first one only
		{8, "GEN", "support", false, "", false},
		{2, "ACC", "", true, "", false}, // unset positions last, then by nickname in any case
		{1, "ACC", "", false, "zeta#BR1", true},
		{6, "", "", false, "free#BR1", true},
	}
	if len(got) != len(want) {
		t.Fatalf("got %d players %+v, want %d", len(got), got, len(want))
	}
	for i, w := range want {
		p := got[i]
		team := ""
		if p.Team != nil {
			team = p.Team.Tag
		}
		if p.ID != w.id || team != w.team || p.Position != w.position || p.President != w.president || p.RiotID != w.riotID ||
			p.Linked != w.linked {
			t.Errorf("player %d = {%d %s %q %v %q %v}, want %+v", i, p.ID, team, p.Position, p.President, p.RiotID, p.Linked, w)
		}
	}
	if got[5].PUUID != "p6" {
		t.Errorf("free agent PUUID = %q, want p6", got[5].PUUID)
	}
	if empty, err := league.LoadSeasonPlayers(ctx, conn, 99); err != nil || len(empty) != 0 {
		t.Errorf("unknown season = %v, %v; want none", empty, err)
	}
}
