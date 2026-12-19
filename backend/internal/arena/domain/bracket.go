package domain

import (
	"crypto/rand"
	"errors"
	"fmt"
	"math/big"
)

// BracketMatch is one match in a planned playoff. Key names it inside the plan so
// a later match can say which earlier one feeds it.
type BracketMatch struct {
	Key        string
	Stage      string
	HomeClubID string // empty until a feeder match is decided
	AwayClubID string
	FeedsKey   string // the match the winner moves into ("" for the final)
	FeedsSlot  string // "home" or "away"
}

// PlanBracket pairs the top of a division for the playoffs. ranked is the league
// table's club ids, best first. spots is the division's playoff_spots:
//
//	7: 1st has a bye to the semis; 2nd, 3rd and 4th each face a random one of
//	   5th/6th/7th in the quarter-finals, and a random quarter-final's winner
//	   joins 1st in the semis, the other two meeting in the other semi
//	4: semi-finals 1st v 4th and 2nd v 3rd, winners meet in the final
//	2: a straight final, 1st v 2nd
func PlanBracket(spots int, ranked []string) ([]BracketMatch, error) {
	switch spots {
	case 0:
		return nil, errors.New("this division has no playoffs")
	case 2:
		if len(ranked) < 2 {
			return nil, errors.New("at least 2 clubs are needed for a final")
		}
		return []BracketMatch{{Key: "final", Stage: StageFinal, HomeClubID: ranked[0], AwayClubID: ranked[1]}}, nil
	case 4:
		if len(ranked) < 4 {
			return nil, fmt.Errorf("at least 4 clubs are needed for the semi-finals, this division has %d", len(ranked))
		}
		return []BracketMatch{
			{Key: "semi1", Stage: StageSemi, HomeClubID: ranked[0], AwayClubID: ranked[3], FeedsKey: "final", FeedsSlot: "home"},
			{Key: "semi2", Stage: StageSemi, HomeClubID: ranked[1], AwayClubID: ranked[2], FeedsKey: "final", FeedsSlot: "away"},
			{Key: "final", Stage: StageFinal},
		}, nil
	case 7:
		if len(ranked) < 7 {
			return nil, fmt.Errorf("at least 7 clubs are needed for this bracket, this division has %d", len(ranked))
		}
		opponents, err := shuffleStrings(ranked[4:7])
		if err != nil {
			return nil, err
		}
		quarterKeys, err := shuffleStrings([]string{"quarter1", "quarter2", "quarter3"})
		if err != nil {
			return nil, err
		}
		// quarterKeys[0]'s winner joins the bye in semi1; the other two meet in semi2.
		feedsKey := map[string]string{quarterKeys[0]: "semi1", quarterKeys[1]: "semi2", quarterKeys[2]: "semi2"}
		feedsSlot := map[string]string{quarterKeys[0]: "away", quarterKeys[1]: "home", quarterKeys[2]: "away"}
		return []BracketMatch{
			{Key: "quarter1", Stage: StageQuarter, HomeClubID: ranked[1], AwayClubID: opponents[0], FeedsKey: feedsKey["quarter1"], FeedsSlot: feedsSlot["quarter1"]},
			{Key: "quarter2", Stage: StageQuarter, HomeClubID: ranked[2], AwayClubID: opponents[1], FeedsKey: feedsKey["quarter2"], FeedsSlot: feedsSlot["quarter2"]},
			{Key: "quarter3", Stage: StageQuarter, HomeClubID: ranked[3], AwayClubID: opponents[2], FeedsKey: feedsKey["quarter3"], FeedsSlot: feedsSlot["quarter3"]},
			{Key: "semi1", Stage: StageSemi, HomeClubID: ranked[0], FeedsKey: "final", FeedsSlot: "home"},
			{Key: "semi2", Stage: StageSemi, FeedsKey: "final", FeedsSlot: "away"},
			{Key: "final", Stage: StageFinal},
		}, nil
	default:
		return nil, fmt.Errorf("unsupported number of playoff places: %d", spots)
	}
}

// shuffleStrings returns a copy of items in a cryptographically random order
// (Fisher-Yates), so the playoff draw can't be predicted or steered.
func shuffleStrings(items []string) ([]string, error) {
	out := make([]string, len(items))
	copy(out, items)
	for i := len(out) - 1; i > 0; i-- {
		n, err := rand.Int(rand.Reader, big.NewInt(int64(i+1)))
		if err != nil {
			return nil, fmt.Errorf("random draw failed: %w", err)
		}
		j := int(n.Int64())
		out[i], out[j] = out[j], out[i]
	}
	return out, nil
}

// ErrNoWinner means a knockout match has no decisive result yet.
var ErrNoWinner = errors.New("a knockout match needs a winner: if the score is level, say who won on penalties")

// KnockoutWinner returns the club that goes through. A level score needs a
// penalty winner.
func KnockoutWinner(m Match) (string, error) {
	if !m.Played() || m.HomeClubID == nil || m.AwayClubID == nil {
		return "", ErrNoWinner
	}
	switch {
	case *m.HomeScore > *m.AwayScore:
		return *m.HomeClubID, nil
	case *m.AwayScore > *m.HomeScore:
		return *m.AwayClubID, nil
	}
	if m.PenaltyWinner != nil {
		switch *m.PenaltyWinner {
		case "home":
			return *m.HomeClubID, nil
		case "away":
			return *m.AwayClubID, nil
		}
	}
	return "", ErrNoWinner
}
