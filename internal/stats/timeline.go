package stats

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"

	"github.com/ThiVasconcelos/rakuzan_league/internal/riot"
)

// timelineVersion versions the card_timelines extraction. Bump it when the
// extraction changes: the timelines still in scope are fetched again (the
// raw JSON is not kept).
const timelineVersion = 1

// latestTimelines is how many of each league account's latest usable ranked
// games get a timeline (docs/riot_data.md, Timelines).
const latestTimelines = 10

// Minutes the timeline reads: total gold, and the lane differences.
var (
	goldMinutes = []int{5, 10, 15, 20, 25, 30}
	laneMinutes = []int{10, 15}
)

// earlyEnd ends the early game for early takedowns: 10:00, in ms.
const earlyEnd = 10 * 60 * 1000

// Summoner's Rift bounds in game units, (minX, minY)-(maxX, maxY): map
// points are normalized from them to the minimap image (docs/riot_data.md,
// Timelines).
const (
	riftMinX, riftMinY = -120.0, -120.0
	riftMaxX, riftMaxY = 14870.0, 14980.0
)

// Timeline is what a match-v5 timeline adds for one player: a
// card_timelines row. Values the game did not reach are null.
type Timeline struct {
	GoldAt         []*int      `json:"goldAt"` // total gold at each of goldMinutes
	Lane           []*LaneDiff `json:"lane"`   // against the lane opponent at each of laneMinutes
	EarlyTakedowns int         `json:"earlyTakedowns"`
	Kills          []Point     `json:"kills"`
	Deaths         []Point     `json:"deaths"`
	Assists        []Point     `json:"assists"`
}

// LaneDiff is the player minus their lane opponent at one minute.
type LaneDiff struct {
	Gold  int `json:"gold"`
	CS    int `json:"cs"`
	XP    int `json:"xp"`
	Level int `json:"level"`
}

// Point is a map point, [x, y, minute]: x and y 0-1 in image space (origin
// top-left, the minimap's orientation), and the minute of the event.
type Point [3]float64

// The parts of a match-v5 timeline the extraction reads.
type (
	timelineJSON struct {
		Info struct {
			Frames []frame `json:"frames"`
		} `json:"info"`
	}
	frame struct {
		ParticipantFrames map[string]participantFrame `json:"participantFrames"` // by participantId
		Events            []event                     `json:"events"`
	}
	participantFrame struct {
		TotalGold           int `json:"totalGold"`
		XP                  int `json:"xp"`
		Level               int `json:"level"`
		MinionsKilled       int `json:"minionsKilled"`
		JungleMinionsKilled int `json:"jungleMinionsKilled"`
	}
	event struct {
		Type      string `json:"type"`
		Timestamp int64  `json:"timestamp"` // ms
		KillerID  int    `json:"killerId"`
		VictimID  int    `json:"victimId"`
		Assisting []int  `json:"assistingParticipantIds"`
		Position  *struct {
			X float64 `json:"x"`
			Y float64 `json:"y"`
		} `json:"position"`
	}
)

// seat is who played in a participantId, from the match detail.
type seat struct {
	PUUID         string `json:"puuid"`
	ParticipantID int    `json:"participantId"`
	TeamID        int    `json:"teamId"`
	TeamPosition  string `json:"teamPosition"`
}

// ExtractTimeline returns each participant's Timeline, by PUUID, from a
// match-v5 detail and its timeline (docs/riot_data.md, Timelines).
func ExtractTimeline(detail, timeline []byte) (map[string]Timeline, error) {
	var m struct {
		Info struct {
			Participants []seat `json:"participants"`
		} `json:"info"`
	}
	if err := json.Unmarshal(detail, &m); err != nil {
		return nil, fmt.Errorf("decode match: %w", err)
	}
	var tl timelineJSON
	if err := json.Unmarshal(timeline, &tl); err != nil {
		return nil, fmt.Errorf("decode timeline: %w", err)
	}
	frames := tl.Info.Frames
	out := map[string]Timeline{}
	for _, p := range m.Info.Participants {
		if p.PUUID == "" || p.ParticipantID == 0 {
			continue
		}
		t := Timeline{GoldAt: make([]*int, len(goldMinutes)), Lane: make([]*LaneDiff, len(laneMinutes)),
			Kills: []Point{}, Deaths: []Point{}, Assists: []Point{}}
		for i, minute := range goldMinutes {
			if f, ok := frameAt(frames, minute, p.ParticipantID); ok {
				t.GoldAt[i] = &f.TotalGold
			}
		}
		// The lane opponent: the other team's player at the same position.
		if o := slices.IndexFunc(m.Info.Participants, func(o seat) bool {
			return p.TeamPosition != "" && o.TeamPosition == p.TeamPosition && o.TeamID != p.TeamID
		}); o >= 0 {
			for i, minute := range laneMinutes {
				mine, ok := frameAt(frames, minute, p.ParticipantID)
				theirs, okOpp := frameAt(frames, minute, m.Info.Participants[o].ParticipantID)
				if ok && okOpp {
					t.Lane[i] = &LaneDiff{
						Gold:  mine.TotalGold - theirs.TotalGold,
						CS:    mine.MinionsKilled + mine.JungleMinionsKilled - theirs.MinionsKilled - theirs.JungleMinionsKilled,
						XP:    mine.XP - theirs.XP,
						Level: mine.Level - theirs.Level,
					}
				}
			}
		}
		for _, f := range frames {
			for _, e := range f.Events {
				if e.Type == "CHAMPION_KILL" {
					t.addKill(e, p.ParticipantID)
				}
			}
		}
		out[p.PUUID] = t
	}
	return out, nil
}

// frameAt returns participant id's frame at minute. frames[i] is minute i
// below the last frame, the game's end, so a game shorter than minute has
// none.
func frameAt(frames []frame, minute, id int) (participantFrame, bool) {
	if minute >= len(frames)-1 {
		return participantFrame{}, false
	}
	f, ok := frames[minute].ParticipantFrames[strconv.Itoa(id)]
	return f, ok
}

// addKill counts a CHAMPION_KILL event for participant id: an early
// takedown before 10:00, and a kill, death or assist map point.
func (t *Timeline) addKill(e event, id int) {
	assisted := slices.Contains(e.Assisting, id)
	if (e.KillerID == id || assisted) && e.Timestamp < earlyEnd {
		t.EarlyTakedowns++
	}
	if e.Position == nil {
		return
	}
	pt := point(e.Position.X, e.Position.Y, e.Timestamp)
	switch {
	case e.KillerID == id:
		t.Kills = append(t.Kills, pt)
	case e.VictimID == id:
		t.Deaths = append(t.Deaths, pt)
	case assisted:
		t.Assists = append(t.Assists, pt)
	}
}

// point normalizes a game position to the minimap image, clamped to 0-1,
// with the minute of timestamp (ms).
func point(x, y float64, timestamp int64) Point {
	nx := (x - riftMinX) / (riftMaxX - riftMinX)
	ny := 1 - (y-riftMinY)/(riftMaxY-riftMinY)
	return Point{round(clamp01(nx), 3), round(clamp01(ny), 3), float64(timestamp / 60000)}
}

func clamp01(v float64) float64 { return math.Min(1, math.Max(0, v)) }

// PendingTimelines returns the matches whose timeline the accounts still
// lack: every championship game they played that Riot holds (queue 0,
// attached by an admin), then each account's latest usable ranked games,
// newest first. A match counts while one of the accounts in it has no row
// of the current version, so a match shared by league players appears
// once.
func PendingTimelines(ctx context.Context, db *sql.DB, puuids []string) ([]string, error) {
	list, err := json.Marshal(puuids)
	if err != nil {
		return nil, err
	}
	rows, err := db.QueryContext(ctx, `
		WITH games AS (
			SELECT cg.puuid, cg.match_id, cg.queue_id, rm.game_start,
				ROW_NUMBER() OVER (PARTITION BY cg.puuid, cg.queue_id = 0
				                   ORDER BY rm.game_start DESC, cg.match_id DESC) AS n
			FROM card_games cg
			JOIN riot_matches rm ON rm.match_id = cg.match_id
			WHERE cg.usable = 1 AND cg.queue_id IN (0, ?, ?)
			  AND cg.puuid IN (SELECT value FROM json_each(?))
		)
		SELECT match_id FROM games g
		WHERE (queue_id = 0 OR n <= ?)
		  AND NOT EXISTS (
			SELECT 1 FROM card_timelines ct
			WHERE ct.puuid = g.puuid AND ct.match_id = g.match_id AND ct.version = ?)
		GROUP BY match_id
		ORDER BY MIN(queue_id) <> 0, MAX(game_start) DESC, match_id DESC`,
		riot.QueueRankedSolo, riot.QueueRankedFlex, string(list), latestTimelines, timelineVersion)
	if err != nil {
		return nil, fmt.Errorf("load pending timelines: %w", err)
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// ErrUnreadableTimeline means a timeline, or its stored match, could not be
// decoded: nothing was stored.
var ErrUnreadableTimeline = errors.New("stats: unreadable timeline")

// StoreTimeline extracts a fetched timeline and stores a card_timelines row
// for every league account in the stored match (player_matches). A nil
// timeline means Riot has none: the rows record it, so it is not asked
// again.
func StoreTimeline(ctx context.Context, db *sql.DB, matchID string, timeline []byte) error {
	var (
		data   []byte
		puuids string
	)
	if err := db.QueryRowContext(ctx, `
		SELECT rm.data, (SELECT json_group_array(puuid) FROM player_matches WHERE match_id = rm.match_id)
		FROM riot_matches rm WHERE rm.match_id = ?`, matchID).Scan(&data, &puuids); err != nil {
		return fmt.Errorf("load match %s: %w", matchID, err)
	}
	var accounts []string
	if err := json.Unmarshal([]byte(puuids), &accounts); err != nil {
		return err
	}
	var extracted map[string]Timeline
	if timeline != nil {
		detail, err := gunzip(data)
		if err == nil {
			extracted, err = ExtractTimeline(detail, timeline)
		}
		if err != nil {
			return fmt.Errorf("%w: %s: %w", ErrUnreadableTimeline, matchID, err)
		}
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, puuid := range accounts {
		var row any // NULL: Riot has no timeline
		if timeline != nil {
			t, ok := extracted[puuid]
			if !ok {
				continue // the account is not in the match
			}
			b, err := json.Marshal(t)
			if err != nil {
				return err
			}
			row = string(b)
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT OR REPLACE INTO card_timelines (puuid, match_id, version, data) VALUES (?, ?, ?, ?)`,
			puuid, matchID, timelineVersion, row); err != nil {
			return fmt.Errorf("store timeline %s %s: %w", matchID, puuid, err)
		}
	}
	return tx.Commit()
}
