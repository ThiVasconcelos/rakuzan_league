package league

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/ThiVasconcelos/rakuzan_league/internal/riot"
)

// SeedFile describes a season to bootstrap: teams, rosters, calendar and
// round pairings. Playoff stages get one series each, with sides resolved
// by the bracket.
type SeedFile struct {
	Slug       string      `json:"slug"`
	Name       string      `json:"name"`
	Timezone   string      `json:"timezone"`
	ReserveDay string      `json:"reserveDay"`
	Breaks     []seedBreak `json:"breaks"`
	Teams      []seedTeam  `json:"teams"`
	Stages     []seedStage `json:"stages"`
}

type seedBreak struct {
	StartsOn string `json:"startsOn"`
	EndsOn   string `json:"endsOn"`
}

type seedTeam struct {
	Tag    string       `json:"tag"`
	Name   string       `json:"name"`
	Color  string       `json:"color"`
	Roster []seedPlayer `json:"roster"`
}

type seedPlayer struct {
	Nickname  string   `json:"nickname"`
	RiotID    string   `json:"riotId"` // Name#TAG, optional; the PUUID is resolved on ingest
	Position  Position `json:"position"`
	President bool     `json:"president"`
}

// riotName splits the optional Riot ID into game name and tag line, by the
// rule every Riot ID in the app follows (riot.ParseRiotID).
func (p seedPlayer) riotName() (gameName, tagLine string, err error) {
	if p.RiotID == "" {
		return "", "", nil
	}
	gameName, tagLine, ok := riot.ParseRiotID(p.RiotID)
	if !ok {
		return "", "", fmt.Errorf("player %s: riotId %q: want Name#TAG", p.Nickname, p.RiotID)
	}
	return gameName, tagLine, nil
}

type seedStage struct {
	Kind     StageKind   `json:"kind"`
	Number   int         `json:"number"`
	BestOf   int         `json:"bestOf"`
	StartsOn string      `json:"startsOn"`
	Pairings [][2]string `json:"pairings"`
}

// ErrSeasonExists means the seed's season is already in the database.
var ErrSeasonExists = errors.New("season already exists")

// ReadSeedFile decodes and validates a seed file.
func ReadSeedFile(path string) (SeedFile, error) {
	f, err := os.Open(path)
	if err != nil {
		return SeedFile{}, err
	}
	defer f.Close()
	dec := json.NewDecoder(f)
	dec.DisallowUnknownFields()
	var seed SeedFile
	if err := dec.Decode(&seed); err != nil {
		return SeedFile{}, fmt.Errorf("%s: %w", path, err)
	}
	if err := seed.Validate(); err != nil {
		return SeedFile{}, fmt.Errorf("%s: %w", path, err)
	}
	return seed, nil
}

// Validate checks the seed against the league format.
func (sf SeedFile) Validate() error {
	if sf.Slug == "" || sf.Name == "" {
		return errors.New("slug and name are required")
	}
	loc, err := time.LoadLocation(sf.Timezone)
	if err != nil {
		return fmt.Errorf("timezone: %w", err)
	}
	if sf.ReserveDay != "" {
		if _, err := time.ParseInLocation(dateLayout, sf.ReserveDay, loc); err != nil {
			return fmt.Errorf("reserveDay: %w", err)
		}
	}
	for _, b := range sf.Breaks {
		if err := validateDates(loc, b.StartsOn, b.EndsOn); err != nil {
			return fmt.Errorf("break: %w", err)
		}
	}
	if err := sf.validateTeams(); err != nil {
		return err
	}
	return sf.validateStages(loc)
}

func validateDates(loc *time.Location, from, to string) error {
	start, err := time.ParseInLocation(dateLayout, from, loc)
	if err != nil {
		return err
	}
	end, err := time.ParseInLocation(dateLayout, to, loc)
	if err != nil {
		return err
	}
	if end.Before(start) {
		return fmt.Errorf("%s ends before it starts", from)
	}
	return nil
}

func (sf SeedFile) validateTeams() error {
	tags := map[string]bool{}
	for _, t := range sf.Teams {
		if t.Tag == "" || t.Name == "" {
			return errors.New("team tag and name are required")
		}
		if tags[t.Tag] {
			return fmt.Errorf("team %s: duplicate tag", t.Tag)
		}
		tags[t.Tag] = true
		if err := ValidateTeamColor(t.Color); err != nil {
			return fmt.Errorf("team %s: %w", t.Tag, err)
		}
		presidents := 0
		for _, p := range t.Roster {
			if p.Nickname == "" {
				return fmt.Errorf("team %s: player without nickname", t.Tag)
			}
			if p.Position != "" && !slices.Contains(Positions, p.Position) {
				return fmt.Errorf("team %s: player %s: unknown position %q", t.Tag, p.Nickname, p.Position)
			}
			if _, _, err := p.riotName(); err != nil {
				return fmt.Errorf("team %s: %w", t.Tag, err)
			}
			if p.President {
				presidents++
			}
		}
		if presidents > 1 {
			return fmt.Errorf("team %s: more than one president", t.Tag)
		}
	}
	if len(tags) < 2 {
		return errors.New("a season needs at least two teams")
	}
	return nil
}

func (sf SeedFile) validateStages(loc *time.Location) error {
	type pair struct{ a, b string }
	played := map[pair]int{}
	kinds := map[StageKind]int{}
	var previous time.Time

	for _, st := range sf.Stages {
		name := fmt.Sprintf("stage %s %d", st.Kind, st.Number)
		kinds[st.Kind]++
		if st.BestOf != 1 && st.BestOf != 3 && st.BestOf != 5 {
			return fmt.Errorf("%s: bestOf must be 1, 3 or 5", name)
		}
		starts, err := time.ParseInLocation(dateLayout, st.StartsOn, loc)
		if err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		if starts.Weekday() != time.Monday {
			return fmt.Errorf("%s: startsOn %s is not a Monday", name, st.StartsOn)
		}
		if !previous.IsZero() && starts.Before(previous.AddDate(0, 0, 7)) {
			return fmt.Errorf("%s: overlaps the previous stage week", name)
		}
		previous = starts

		switch st.Kind {
		case StageRound:
			if len(st.Pairings) == 0 {
				return fmt.Errorf("%s: no pairings", name)
			}
			busy := map[string]bool{}
			for _, p := range st.Pairings {
				for _, tag := range p {
					if !slices.ContainsFunc(sf.Teams, func(t seedTeam) bool { return t.Tag == tag }) {
						return fmt.Errorf("%s: unknown team %q", name, tag)
					}
					if busy[tag] {
						return fmt.Errorf("%s: team %s plays twice", name, tag)
					}
					busy[tag] = true
				}
				a, b := min(p[0], p[1]), max(p[0], p[1])
				played[pair{a, b}]++
			}
		case StageSemifinal, StageFinal:
			if len(st.Pairings) > 0 {
				return fmt.Errorf("%s: playoff sides come from the bracket, not pairings", name)
			}
		default:
			return fmt.Errorf("%s: unknown kind", name)
		}
	}

	if kinds[StageSemifinal] != 1 || kinds[StageFinal] != 1 {
		return errors.New("a season needs exactly one semifinal and one final")
	}
	// Single round robin: every pair of teams meets exactly once.
	for i, a := range sf.Teams {
		for _, b := range sf.Teams[i+1:] {
			x, y := min(a.Tag, b.Tag), max(a.Tag, b.Tag)
			if n := played[pair{x, y}]; n != 1 {
				return fmt.Errorf("%s vs %s is paired %d times, want 1", x, y, n)
			}
		}
	}
	return nil
}

// Apply writes the seed in one transaction. With replace, an existing
// season with the same slug is deleted first — results included.
func (sf SeedFile) Apply(ctx context.Context, db *sql.DB, replace bool) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var exists bool
	if err := tx.QueryRowContext(ctx,
		`SELECT EXISTS (SELECT 1 FROM seasons WHERE slug = ?)`, sf.Slug).Scan(&exists); err != nil {
		return err
	}
	if exists && !replace {
		return fmt.Errorf("%s: %w", sf.Slug, ErrSeasonExists)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM seasons WHERE slug = ?`, sf.Slug); err != nil {
		return err
	}

	var seasonID int64
	if err := tx.QueryRowContext(ctx,
		`INSERT INTO seasons (slug, name, timezone, reserve_day) VALUES (?, ?, ?, NULLIF(?, '')) RETURNING id`,
		sf.Slug, sf.Name, sf.Timezone, sf.ReserveDay).Scan(&seasonID); err != nil {
		return fmt.Errorf("insert season: %w", err)
	}
	for _, b := range sf.Breaks {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO season_breaks (season_id, starts_on, ends_on) VALUES (?, ?, ?)`,
			seasonID, b.StartsOn, b.EndsOn); err != nil {
			return fmt.Errorf("insert break: %w", err)
		}
	}

	teamIDs := map[string]int64{}
	for _, t := range sf.Teams {
		var id int64
		if err := tx.QueryRowContext(ctx,
			`INSERT INTO teams (season_id, tag, name, color) VALUES (?, ?, ?, ?) RETURNING id`,
			seasonID, t.Tag, t.Name, t.Color).Scan(&id); err != nil {
			return fmt.Errorf("insert team %s: %w", t.Tag, err)
		}
		teamIDs[t.Tag] = id
		for _, p := range t.Roster {
			playerID, err := upsertPlayer(ctx, tx, p)
			if err != nil {
				return fmt.Errorf("upsert player %s: %w", p.Nickname, err)
			}
			if _, err := tx.ExecContext(ctx,
				`INSERT INTO roster_entries (team_id, player_id, position, is_president) VALUES (?, ?, NULLIF(?, ''), ?)`,
				id, playerID, p.Position, p.President); err != nil {
				return fmt.Errorf("insert roster entry %s/%s: %w", t.Tag, p.Nickname, err)
			}
		}
	}

	for _, st := range sf.Stages {
		var stageID int64
		if err := tx.QueryRowContext(ctx,
			`INSERT INTO stages (season_id, kind, number, best_of, starts_on) VALUES (?, ?, ?, ?, ?) RETURNING id`,
			seasonID, st.Kind, st.Number, st.BestOf, st.StartsOn).Scan(&stageID); err != nil {
			return fmt.Errorf("insert stage %s %d: %w", st.Kind, st.Number, err)
		}
		if st.Kind != StageRound {
			if _, err := tx.ExecContext(ctx, `INSERT INTO series (stage_id) VALUES (?)`, stageID); err != nil {
				return fmt.Errorf("insert playoff series: %w", err)
			}
			continue
		}
		for _, p := range st.Pairings {
			if _, err := tx.ExecContext(ctx,
				`INSERT INTO series (stage_id, team_a_id, team_b_id) VALUES (?, ?, ?)`,
				stageID, teamIDs[p[0]], teamIDs[p[1]]); err != nil {
				return fmt.Errorf("insert series %s vs %s: %w", p[0], p[1], err)
			}
		}
	}
	return tx.Commit()
}

// upsertPlayer adds p or updates the stored player, and returns its id. A
// different Riot ID replaces the stored one and unlinks the PUUID, so the
// next ingest resolves the account again. The same Riot ID in another case
// (Riot matches them case-insensitively) keeps the link and the canonical
// spelling ingest stored. No Riot ID in p keeps the stored one.
func upsertPlayer(ctx context.Context, tx *sql.Tx, p seedPlayer) (int64, error) {
	gameName, tagLine, _ := p.riotName() // validated
	var (
		id                    int64
		storedName, storedTag sql.NullString
	)
	err := tx.QueryRowContext(ctx,
		`SELECT id, riot_game_name, riot_tag_line FROM players WHERE nickname = ?`, p.Nickname,
	).Scan(&id, &storedName, &storedTag)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		err = tx.QueryRowContext(ctx,
			`INSERT INTO players (nickname, riot_game_name, riot_tag_line) VALUES (?, NULLIF(?, ''), NULLIF(?, '')) RETURNING id`,
			p.Nickname, gameName, tagLine).Scan(&id)
		return id, err
	case err != nil:
		return 0, err
	case gameName == "" || strings.EqualFold(gameName, storedName.String) && strings.EqualFold(tagLine, storedTag.String):
		return id, nil
	}
	_, err = tx.ExecContext(ctx,
		`UPDATE players SET riot_game_name = ?, riot_tag_line = ?, puuid = NULL WHERE id = ?`, gameName, tagLine, id)
	return id, err
}
