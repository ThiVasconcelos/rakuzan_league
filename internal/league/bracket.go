package league

// Slot says where one side of a playoff series comes from.
type Slot string

const (
	SlotRank1           Slot = "rank_1"
	SlotRank2           Slot = "rank_2"
	SlotRank3           Slot = "rank_3"
	SlotSemifinalWinner Slot = "semifinal_winner"
)

// PlayoffSlots gives the sides of a playoff stage's series: the semifinal
// is 2nd vs 3rd, the final is 1st vs the semifinal winner.
func PlayoffSlots(kind StageKind) (a, b Slot, ok bool) {
	switch kind {
	case StageSemifinal:
		return SlotRank2, SlotRank3, true
	case StageFinal:
		return SlotRank1, SlotSemifinalWinner, true
	default:
		return "", "", false
	}
}

// ResolveBracket fills undecided playoff sides in place. Rank slots resolve
// once every regular season series is closed; the semifinal winner slot
// once the semifinal has a result. Sides already set are kept, so a
// playoff result never moves to another team. A withdrawn team never takes
// a slot (Standings sorts it last anyway): the side stays undecided.
func ResolveBracket(stages []Stage, standings []Standing) {
	closed, total := RegularSeasonProgress(stages)
	resolved := map[Slot]int64{}
	withdrawn := map[int64]bool{}
	for _, s := range standings {
		withdrawn[s.TeamID] = s.Withdrawn
	}
	if total > 0 && closed == total {
		for _, s := range standings {
			if s.Withdrawn {
				continue
			}
			switch s.Rank {
			case 1:
				resolved[SlotRank1] = s.TeamID
			case 2:
				resolved[SlotRank2] = s.TeamID
			case 3:
				resolved[SlotRank3] = s.TeamID
			}
		}
	}

	// Stages are in calendar order, so the semifinal resolves before the final reads it.
	for i := range stages {
		slotA, slotB, ok := PlayoffSlots(stages[i].Kind)
		if !ok {
			continue
		}
		for j := range stages[i].Series {
			s := &stages[i].Series[j]
			if s.TeamA == 0 {
				s.TeamA = resolved[slotA]
			}
			if s.TeamB == 0 {
				s.TeamB = resolved[slotB]
			}
			if w := s.Winner(); stages[i].Kind == StageSemifinal && w != 0 && !withdrawn[w] {
				resolved[SlotSemifinalWinner] = w
			}
		}
	}
}
