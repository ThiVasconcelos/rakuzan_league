package league

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/ThiVasconcelos/rakuzan_league/internal/riot"
)

// A game file (docs/league_rules.md, Championship games — "Game files"): a
// match the LoL client exported (web/public/ferramentas/exportar-partidas.txt) or a match-v5 detail, which an
// admin uploads for a game while no Riot key can read the league's custom
// games. Its ten lines are mapped to the two rosters by Riot ID (or PUUID)
// and stored as a typed scoreboard: the file itself is never kept.

// ErrInvalidGameFile means the upload is not a match the parser knows.
var ErrInvalidGameFile = errors.New("league: not a game file")

// GameFile is what the parser reads from either format.
type GameFile struct {
	GameID   string
	Duration int       // seconds
	PlayedAt time.Time // zero when the file does not say
	Custom   bool      // a custom game (the league's), as the file says
	Lines    []FileLine
}

// FileLine is one participant of the file. Position is "" when the file
// does not say.
type FileLine struct {
	RiotID                                                string // Name#TAG, "" when the file lacks it
	PUUID                                                 string
	Blue                                                  bool
	Win                                                   bool
	ChampionID                                            int
	Position                                              Position
	Kills, Deaths, Assists, CS, Gold, Damage, VisionScore int
	// What settles the lane (inferPositions): the file's own word (match-v5's
	// teamPosition is declared; the client's lane and role are Riot's guess
	// from where the player stood, often wrong in a custom game), the two
	// summoner spells and the jungle camps taken.
	hint     Position
	declared bool
	support  bool // the client's role says support
	spells   [2]int
	jungleCS int
	roleItem int // the role quest's item (roleBoundItem)
}

// Problem is why a file's line could not become a scoreboard line; the
// admin reads them on the preview.
type Problem struct {
	Code   string `json:"code"`   // unknown_player, side_mixed, position_clash, lines_count, duration, not_custom, stand_in
	RiotID string `json:"riotId"` // the line's Riot ID, when the problem is about one
	// A stand_in names the player and the team they filled in for; it is a
	// problem until the admin confirms the stand-ins.
	Nickname string `json:"nickname,omitempty"`
	TeamID   int64  `json:"teamId,omitempty"`
}

// lcuMatch is the client's match format (web/public/ferramentas/exportar-partidas.txt).
type lcuMatch struct {
	GameID       json.Number `json:"gameId"`
	GameDuration int         `json:"gameDuration"`
	GameCreation int64       `json:"gameCreation"`
	GameType     string      `json:"gameType"`
	Participants []struct {
		ParticipantID int `json:"participantId"`
		TeamID        int `json:"teamId"`
		ChampionID    int `json:"championId"`
		Spell1ID      int `json:"spell1Id"`
		Spell2ID      int `json:"spell2Id"`
		Stats         struct {
			RoleBoundItem               int  `json:"roleBoundItem"`
			Win                         bool `json:"win"`
			Kills                       int  `json:"kills"`
			Deaths                      int  `json:"deaths"`
			Assists                     int  `json:"assists"`
			TotalMinionsKilled          int  `json:"totalMinionsKilled"`
			NeutralMinionsKilled        int  `json:"neutralMinionsKilled"`
			GoldEarned                  int  `json:"goldEarned"`
			TotalDamageDealtToChampions int  `json:"totalDamageDealtToChampions"`
			VisionScore                 int  `json:"visionScore"`
		} `json:"stats"`
		Timeline struct {
			Lane string `json:"lane"`
			Role string `json:"role"`
		} `json:"timeline"`
	} `json:"participants"`
	ParticipantIdentities []struct {
		ParticipantID int `json:"participantId"`
		Player        struct {
			PUUID    string `json:"puuid"`
			GameName string `json:"gameName"`
			TagLine  string `json:"tagLine"`
		} `json:"player"`
	} `json:"participantIdentities"`
}

// v5Match is the Riot API's match-v5 detail, the format the collection
// stores and a tournament-code game would come in.
type v5Match struct {
	Metadata struct {
		MatchID string `json:"matchId"`
	} `json:"metadata"`
	Info struct {
		GameDuration int    `json:"gameDuration"`
		GameCreation int64  `json:"gameCreation"`
		GameType     string `json:"gameType"`
		Participants []struct {
			PUUID                       string `json:"puuid"`
			RiotIDGameName              string `json:"riotIdGameName"`
			RiotIDTagline               string `json:"riotIdTagline"`
			TeamID                      int    `json:"teamId"`
			Win                         bool   `json:"win"`
			ChampionID                  int    `json:"championId"`
			TeamPosition                string `json:"teamPosition"`
			Summoner1ID                 int    `json:"summoner1Id"`
			Summoner2ID                 int    `json:"summoner2Id"`
			RoleBoundItem               int    `json:"roleBoundItem"`
			Kills                       int    `json:"kills"`
			Deaths                      int    `json:"deaths"`
			Assists                     int    `json:"assists"`
			TotalMinionsKilled          int    `json:"totalMinionsKilled"`
			NeutralMinionsKilled        int    `json:"neutralMinionsKilled"`
			GoldEarned                  int    `json:"goldEarned"`
			TotalDamageDealtToChampions int    `json:"totalDamageDealtToChampions"`
			VisionScore                 int    `json:"visionScore"`
		} `json:"participants"`
	} `json:"info"`
}

// ParseGameFile reads a game file in either format. ErrInvalidGameFile
// when neither fits (no participants).
func ParseGameFile(data []byte) (GameFile, error) {
	data = undoLatin1(data)
	var v5 v5Match
	if json.Unmarshal(data, &v5) == nil && len(v5.Info.Participants) > 0 {
		f := GameFile{GameID: v5.Metadata.MatchID, Duration: v5.Info.GameDuration, Custom: v5.Info.GameType == "CUSTOM_GAME"}
		if v5.Info.GameCreation > 0 {
			f.PlayedAt = time.UnixMilli(v5.Info.GameCreation).UTC()
		}
		for _, p := range v5.Info.Participants {
			f.Lines = append(f.Lines, FileLine{
				RiotID: riotID(p.RiotIDGameName, p.RiotIDTagline), PUUID: p.PUUID, Blue: p.TeamID == 100, Win: p.Win,
				ChampionID: p.ChampionID, hint: filePosition(p.TeamPosition, ""), declared: p.TeamPosition != "",
				Kills: p.Kills, Deaths: p.Deaths, Assists: p.Assists, CS: p.TotalMinionsKilled + p.NeutralMinionsKilled,
				Gold: p.GoldEarned, Damage: p.TotalDamageDealtToChampions, VisionScore: p.VisionScore,
				spells: [2]int{p.Summoner1ID, p.Summoner2ID}, jungleCS: p.NeutralMinionsKilled, roleItem: p.RoleBoundItem,
			})
		}
		inferPositions(f.Lines)
		return f, nil
	}
	var lcu lcuMatch
	if err := json.Unmarshal(data, &lcu); err != nil || len(lcu.Participants) == 0 {
		return GameFile{}, ErrInvalidGameFile
	}
	f := GameFile{GameID: lcu.GameID.String(), Duration: lcu.GameDuration, Custom: lcu.GameType == "CUSTOM_GAME"}
	if lcu.GameCreation > 0 {
		f.PlayedAt = time.UnixMilli(lcu.GameCreation).UTC()
	}
	who := map[int]FileLine{}
	for _, id := range lcu.ParticipantIdentities {
		who[id.ParticipantID] = FileLine{RiotID: riotID(id.Player.GameName, id.Player.TagLine), PUUID: id.Player.PUUID}
	}
	for _, p := range lcu.Participants {
		l := who[p.ParticipantID]
		l.Blue, l.Win, l.ChampionID = p.TeamID == 100, p.Stats.Win, p.ChampionID
		l.hint = filePosition(p.Timeline.Lane, p.Timeline.Role)
		l.support = strings.Contains(p.Timeline.Role, "SUPPORT")
		l.spells, l.jungleCS, l.roleItem = [2]int{p.Spell1ID, p.Spell2ID}, p.Stats.NeutralMinionsKilled, p.Stats.RoleBoundItem
		l.Kills, l.Deaths, l.Assists = p.Stats.Kills, p.Stats.Deaths, p.Stats.Assists
		l.CS, l.Gold, l.Damage, l.VisionScore = p.Stats.TotalMinionsKilled+p.Stats.NeutralMinionsKilled,
			p.Stats.GoldEarned, p.Stats.TotalDamageDealtToChampions, p.Stats.VisionScore
		f.Lines = append(f.Lines, l)
	}
	inferPositions(f.Lines)
	return f, nil
}

// Summoner spells that tell a lane (Data Dragon keys).
const (
	spellSmite    = 11
	spellTeleport = 12
	spellHeal     = 7
	spellBarrier  = 21
)

func (l *FileLine) has(spell int) bool { return l.spells[0] == spell || l.spells[1] == spell }

// roleItems are the role quests' items (since 2025 each lane has its own
// quest; Data Dragon names them "Missão da rota superior", "Recompensa da
// missão da selva"…): the quest itself and its rewards. The bot lane's
// reward is boots and a support may still hold a ward in that slot, so
// those two may be left to the other signs.
var roleItems = map[int]Position{
	1222: "top", 1220: "top", 1221: "top",
	1204: "jungle", 1205: "jungle", 1209: "jungle", 1210: "jungle",
	1201: "mid", 1206: "mid",
	1202: "bot", 1207: "bot",
	1203: "support", 1208: "support",
}

// inferPositions settles each team's five lanes (the user, 2026-12-13: "cada
// custom não mostra em qual rota cada player jogou?" — it guesses, from where
// the player stood, and in a custom game it guesses wrong: a top laner with
// Teleport and 294 lane minions down as JUNGLE). A team whose five lanes the
// file declares (match-v5's teamPosition) keeps them. Otherwise: Smite is the
// jungle (with no Smite, the one the file calls jungle, else the most camps); a support role is the
// support (or, with none, the fewest minions of the rest); top, mid and bot
// come from the file's guess where it names one of them for one player
// alone; what is left, Teleport goes top and Heal or Barrier bot, the rest
// by elimination. Before all that, the role quest (the user, 2026-12-13:
// "cada rota tem sua missão"): a player holding one lane's quest item, and
// alone in the team with it, is that lane — the surest sign in the file.
func inferPositions(lines []FileLine) {
	for _, blue := range []bool{true, false} {
		var team []*FileLine
		for i := range lines {
			if lines[i].Blue == blue {
				team = append(team, &lines[i])
			}
		}
		if len(team) != TeamLines {
			for _, l := range team {
				l.Position = l.hint
			}
			continue
		}
		declared := map[Position]bool{}
		for _, l := range team {
			if l.declared && l.hint != "" {
				declared[l.hint] = true
			}
		}
		if len(declared) == TeamLines {
			for _, l := range team {
				l.Position = l.hint
			}
			continue
		}
		for _, l := range team {
			l.Position = ""
		}
		taken := map[Position]bool{}
		set := func(l *FileLine, p Position) { l.Position, taken[p] = p, true }
		open := func() []*FileLine {
			var out []*FileLine
			for _, l := range team {
				if l.Position == "" {
					out = append(out, l)
				}
			}
			return out
		}
		pick := func(ls []*FileLine, better func(a, b *FileLine) bool) *FileLine {
			var best *FileLine
			for _, l := range ls {
				if best == nil || better(l, best) {
					best = l
				}
			}
			return best
		}
		// The role quests' items, where one player alone holds a lane's.
		quest := map[Position][]*FileLine{}
		for _, l := range team {
			if p, ok := roleItems[l.roleItem]; ok {
				quest[p] = append(quest[p], l)
			}
		}
		for _, p := range lanePositions {
			if ls := quest[p]; len(ls) == 1 {
				set(ls[0], p)
			}
		}
		// The jungle: Smite, else the one the file calls jungle, else the most camps.
		if !taken["jungle"] {
			var smite, called []*FileLine
			for _, l := range open() {
				if l.has(spellSmite) {
					smite = append(smite, l)
				}
				if l.hint == "jungle" {
					called = append(called, l)
				}
			}
			switch {
			case len(smite) == 1:
				set(smite[0], "jungle")
			case len(called) == 1 && len(smite) == 0:
				set(called[0], "jungle")
			default:
				set(pick(open(), func(a, b *FileLine) bool { return a.jungleCS > b.jungleCS }), "jungle")
			}
		}
		// The support: the support role, else the fewest minions.
		if !taken["support"] {
			var sup []*FileLine
			for _, l := range open() {
				if l.support || l.hint == "support" {
					sup = append(sup, l)
				}
			}
			if len(sup) == 1 {
				set(sup[0], "support")
			} else {
				set(pick(open(), func(a, b *FileLine) bool { return a.CS-a.jungleCS < b.CS-b.jungleCS }), "support")
			}
		}
		// Top, mid and bot from the file's guess, where one player alone has it.
		for _, p := range []Position{"top", "mid", "bot"} {
			if taken[p] {
				continue
			}
			var named []*FileLine
			for _, l := range open() {
				if l.hint == p {
					named = append(named, l)
				}
			}
			if len(named) == 1 {
				set(named[0], p)
			}
		}
		// The rest: Teleport top, Heal or Barrier bot, then elimination.
		for _, rule := range []struct {
			p     Position
			spell [2]int
		}{{"top", [2]int{spellTeleport}}, {"bot", [2]int{spellHeal, spellBarrier}}} {
			if taken[rule.p] {
				continue
			}
			var fit []*FileLine
			for _, l := range open() {
				if l.has(rule.spell[0]) || (rule.spell[1] != 0 && l.has(rule.spell[1])) {
					fit = append(fit, l)
				}
			}
			if len(fit) == 1 {
				set(fit[0], rule.p)
			}
		}
		for _, l := range open() {
			for _, p := range lanePositions {
				if !taken[p] {
					set(l, p)
					break
				}
			}
		}
	}
}

func riotID(name, tag string) string {
	if name == "" || tag == "" {
		return ""
	}
	return name + "#" + tag
}

// filePosition maps Riot's lane words to a Position: match-v5's
// teamPosition (TOP … UTILITY), or the client's lane and role (BOTTOM with
// DUO_SUPPORT is the support). Anything else is unknown.
func filePosition(lane, role string) Position {
	switch lane {
	case "TOP":
		return "top"
	case "JUNGLE":
		return "jungle"
	case "MIDDLE", "MID":
		return "mid"
	case "BOTTOM", "BOT":
		if role == "DUO_SUPPORT" {
			return "support"
		}
		return "bot"
	case "UTILITY", "SUPPORT":
		return "support"
	}
	return ""
}

// rosterPlayer is an approved player of one of the series' teams.
type rosterPlayer struct {
	id       int64
	nickname string
	team     int64
	position Position
}

// ImportGameFile maps a game file to the series' rosters and, unless
// preview, stores it as game number's scoreboard. The game comes back as
// it would be stored (nicknames from the rosters) with the problems found;
// with any problem nothing is stored. A registered player on neither
// roster is a stand-in for the side they played on (2026-12-13): a
// stand_in problem unless standIns, the admin's confirmation.
func ImportGameFile(ctx context.Context, db *sql.DB, seriesID int64, number int, f GameFile, now time.Time, preview, standIns bool) (SeriesGame, []Problem, error) {
	l, err := locate(ctx, db, seriesID)
	if err != nil {
		return SeriesGame{}, nil, err
	}
	if err := l.gameSlot(number); err != nil {
		return SeriesGame{}, nil, err
	}
	a, b, err := l.sides()
	if err != nil {
		return SeriesGame{}, nil, err
	}
	byKey, byPUUID, err := rosterIndex(ctx, db, a, b)
	if err != nil {
		return SeriesGame{}, nil, err
	}
	problems := []Problem{}
	if len(f.Lines) != 2*TeamLines {
		problems = append(problems, Problem{Code: "lines_count"})
	}
	if f.Duration < GameMinDuration || f.Duration > GameMaxDuration {
		problems = append(problems, Problem{Code: "duration"})
	}
	g := SeriesGame{Number: number, Duration: f.Duration, PlayedAt: Instant(l.playedAt(f.PlayedAt, now))}
	sides := map[bool]int64{}
	taken := map[int64]map[Position]bool{a: {}, b: {}}
	var winner int64
	type lateLine struct {
		line    FileLine
		rp      rosterPlayer
		standIn bool
	}
	// Lines with no free lane of their own (the file's and the roster's
	// taken — custom games mark lanes badly — or a stand-in with no roster
	// lane): once the rest hold theirs, each takes the one its team has left.
	var late []lateLine
	// Rostered players first: they say which team played which side.
	resolved := make([]rosterPlayer, len(f.Lines))
	known := make([]bool, len(f.Lines))
	for i, fl := range f.Lines {
		rp, ok := byPUUID[fl.PUUID]
		if !ok || fl.PUUID == "" {
			rp, ok = byKey[riot.IDKey(fl.RiotID)]
		}
		if ok {
			resolved[i], known[i] = rp, true
			if _, seen := sides[fl.Blue]; !seen {
				sides[fl.Blue] = rp.team
			}
		}
	}
	for i, fl := range f.Lines {
		rp, ok := resolved[i], known[i]
		standIn := false
		if !ok {
			// Off both rosters: a registered player is a stand-in for the side.
			team, sided := sides[fl.Blue]
			player, found, err := registeredPlayer(ctx, db, fl.PUUID, fl.RiotID)
			if err != nil {
				return SeriesGame{}, nil, err
			}
			if !found || !sided {
				problems = append(problems, Problem{Code: "unknown_player", RiotID: fl.RiotID})
				continue
			}
			rp, standIn = rosterPlayer{id: player.id, nickname: player.nickname, team: team}, true
			if fl.Position == "" || taken[team][fl.Position] {
				// No lane of their own on the roster: once the rest are placed
				// they take the one their team has left (custom games mark lanes
				// badly; the file's own lane comes first).
				late = append(late, lateLine{line: fl, rp: rp, standIn: true})
				if !standIns {
					problems = append(problems, Problem{Code: "stand_in", RiotID: fl.RiotID, Nickname: rp.nickname, TeamID: team})
				}
				continue
			}
			if !standIns {
				problems = append(problems, Problem{Code: "stand_in", RiotID: fl.RiotID, Nickname: rp.nickname, TeamID: team})
			}
		}
		if team, seen := sides[fl.Blue]; seen && team != rp.team {
			problems = append(problems, Problem{Code: "side_mixed", RiotID: fl.RiotID})
		}
		sides[fl.Blue] = rp.team
		if fl.Win {
			winner = rp.team
		}
		position := fl.Position
		if position == "" || taken[rp.team][position] {
			position = rp.position
		}
		if position == "" || position == "substitute" || taken[rp.team][position] {
			late = append(late, lateLine{line: fl, rp: rp, standIn: standIn})
			continue
		}
		taken[rp.team][position] = true
		g.Lines = append(g.Lines, GameLine{PlayerID: rp.id, Nickname: rp.nickname, TeamID: rp.team, Position: position,
			ChampionID: fl.ChampionID, Kills: fl.Kills, Deaths: fl.Deaths, Assists: fl.Assists, CS: fl.CS,
			Gold: fl.Gold, Damage: fl.Damage, VisionScore: fl.VisionScore, StandIn: standIn})
	}
	for _, ls := range late {
		left := Position("")
		free := 0
		for _, p := range lanePositions {
			if !taken[ls.rp.team][p] {
				left, free = p, free+1
			}
		}
		if free != 1 {
			problems = append(problems, Problem{Code: "position_clash", RiotID: ls.line.RiotID})
			continue
		}
		taken[ls.rp.team][left] = true
		fl := ls.line
		if fl.Win {
			winner = ls.rp.team
		}
		g.Lines = append(g.Lines, GameLine{PlayerID: ls.rp.id, Nickname: ls.rp.nickname, TeamID: ls.rp.team, Position: left,
			ChampionID: fl.ChampionID, Kills: fl.Kills, Deaths: fl.Deaths, Assists: fl.Assists, CS: fl.CS,
			Gold: fl.Gold, Damage: fl.Damage, VisionScore: fl.VisionScore, StandIn: ls.standIn})
	}
	g.BlueTeamID, g.WinnerTeamID = sides[true], winner
	if len(g.Lines) == 2*TeamLines {
		SetShares(g.Lines)
		sortLines(g)
	}
	if len(problems) > 0 || preview {
		return g, problems, nil
	}
	sb := Scoreboard{BlueTeamID: g.BlueTeamID, WinnerTeamID: g.WinnerTeamID, Duration: g.Duration, PlayedAt: f.PlayedAt, Lines: g.Lines}
	saved, err := SaveScoreboard(ctx, db, seriesID, number, sb, now)
	return saved, problems, err
}

// undoLatin1 repairs a file whose UTF-8 was read as Latin-1 and written
// back as UTF-8 — Windows PowerShell 5.1 reads a response with no charset
// that way, and the export script did until 2026-12-13 ("BulhÃµes" for
// "Bulhões"). Every character then sits under U+0100 and, taken as bytes,
// spells valid UTF-8 with multi-byte runes; a file right as it is keeps
// a lone accented byte (invalid) or a rune above U+00FF, and stays.
func undoLatin1(data []byte) []byte {
	s := string(data)
	out := make([]byte, 0, len(data))
	multi := false
	for _, r := range s {
		if r > 0xFF {
			return data
		}
		if r >= 0x80 {
			multi = true
		}
		out = append(out, byte(r))
	}
	if !multi || !utf8.Valid(out) {
		return data
	}
	return out
}

// registeredPlayer finds a player of the site by PUUID or Riot ID (a free
// agent, another team's player): a stand-in's candidate.
func registeredPlayer(ctx context.Context, db *sql.DB, puuid, riotID string) (rosterPlayer, bool, error) {
	var rp rosterPlayer
	if puuid != "" {
		err := db.QueryRowContext(ctx, `SELECT id, nickname FROM players WHERE puuid = ?`, puuid).Scan(&rp.id, &rp.nickname)
		if err == nil {
			return rp, true, nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return rp, false, err
		}
	}
	name, tag, ok := strings.Cut(riotID, "#")
	if !ok {
		return rp, false, nil
	}
	err := db.QueryRowContext(ctx, `SELECT id, nickname FROM players WHERE riot_game_name = ? COLLATE riot_id AND riot_tag_line = ? COLLATE riot_id`,
		name, tag).Scan(&rp.id, &rp.nickname)
	if errors.Is(err, sql.ErrNoRows) {
		return rp, false, nil
	}
	return rp, err == nil, err
}

// rosterIndex indexes the approved players of two teams by Riot ID key and
// by PUUID.
func rosterIndex(ctx context.Context, db *sql.DB, a, b int64) (byKey, byPUUID map[string]rosterPlayer, err error) {
	rows, err := db.QueryContext(ctx, `
		SELECT p.id, p.nickname, r.team_id, COALESCE(r.position, ''), COALESCE(p.riot_game_name, ''),
			COALESCE(p.riot_tag_line, ''), COALESCE(p.puuid, '')
		FROM players p JOIN roster_entries r ON r.player_id = p.id AND r.status = 'approved'
		WHERE r.team_id IN (?, ?)`, a, b)
	if err != nil {
		return nil, nil, fmt.Errorf("load rosters for a game file: %w", err)
	}
	defer rows.Close()
	byKey, byPUUID = map[string]rosterPlayer{}, map[string]rosterPlayer{}
	for rows.Next() {
		var (
			rp                  rosterPlayer
			position, name, tag string
			puuid               string
		)
		if err := rows.Scan(&rp.id, &rp.nickname, &rp.team, &position, &name, &tag, &puuid); err != nil {
			return nil, nil, err
		}
		rp.position = Position(position)
		if id := riotID(name, tag); id != "" {
			byKey[riot.IDKey(id)] = rp
		}
		if puuid != "" {
			byPUUID[puuid] = rp
		}
	}
	return byKey, byPUUID, rows.Err()
}
