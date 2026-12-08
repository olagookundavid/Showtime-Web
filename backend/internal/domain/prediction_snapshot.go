package domain

import (
	"math"
	"sort"
	"time"
)

// PredictionTeamRef is a team as the predictions feature needs it.
type PredictionTeamRef struct {
	ID        string
	Name      string
	ShortName string
	Logo      string
}

// PredictionMatchInfo is a match's identity, kickoff and score.
type PredictionMatchInfo struct {
	MatchID       string
	CompetitionID string
	HomeTeamID    string
	AwayTeamID    string
	Kickoff       time.Time
	Venue         string
	Status        string // SCHEDULED | LIVE | FINISHED | POSTPONED
	HomeScore     *int
	AwayScore     *int
	Home          PredictionTeamRef
	Away          PredictionTeamRef
}

// Locked reports whether picks on this match are closed: it has kicked off, or
// it is no longer a scheduled fixture (live, finished, postponed).
func (m PredictionMatchInfo) Locked(now time.Time) bool {
	return m.Status != "SCHEDULED" || !now.Before(m.Kickoff)
}

// PredictionMatchState is an admin's decision about a match: whether its stats
// are fully entered (Confirmed) or the match is void.
type PredictionMatchState struct {
	Confirmed   bool
	ConfirmedAt *time.Time
	Voided      bool
	VoidReason  string
	UpdatedAt   time.Time
}

// PredictionPlay is the part of a logged play that predictions care about.
type PredictionPlay struct {
	Seq           int
	PlayType      string
	Result        string
	OffenseTeamID string
	OffQBID       string // passer, or the ball carrier on a run
	TargetID      string // intended receiver / returner
	DefenderID    string
	ReturnedForTD bool
	// Running score after the play (set by the score engine).
	HomeAfter *int
	AwayAfter *int
}

var predictionRushTypes = map[string]bool{"RUN": true, "QBR": true, "SWP": true, "REV": true}

// BuildMatchSnapshot turns what the system knows about a match (its row, its
// play log, the admin's confirm/void decision and the team sheet) into the
// snapshot the graders work from. It is a pure function: regrading is just
// calling it again.
//
// sheet is the set of players on either team's sheet; nil/empty means unknown.
func BuildMatchSnapshot(m PredictionMatchInfo, plays []PredictionPlay, st PredictionMatchState, sheet map[string]bool) MatchSnapshot {
	snap := MatchSnapshot{
		Voided:     st.Voided || m.Status == "POSTPONED",
		MatchOver:  m.Status == "FINISHED",
		Confirmed:  st.Confirmed,
		HasPlayLog: len(plays) > 0,
	}
	if m.HomeScore != nil {
		snap.HomeScore = *m.HomeScore
	}
	if m.AwayScore != nil {
		snap.AwayScore = *m.AwayScore
	}
	if len(sheet) > 0 {
		snap.TeamSheetPlayerIDs = sheet
	}

	ordered := make([]PredictionPlay, len(plays))
	copy(ordered, plays)
	sort.SliceStable(ordered, func(i, j int) bool { return ordered[i].Seq < ordered[j].Seq })

	prevHome, prevAway := 0, 0
	for _, p := range ordered {
		// Successful extra points, by the team that kicked/threw/ran them. A
		// returned extra point is the defence scoring, so it isn't one.
		if p.Result == "XP" && !p.ReturnedForTD {
			switch p.OffenseTeamID {
			case m.HomeTeamID:
				snap.HomeXP++
			case m.AwayTeamID:
				snap.AwayXP++
			}
		}

		// First score: the first play that moves the running score, whichever
		// team it moved for (a pick-six moves the defence's score).
		if snap.FirstScoreSide == "" && p.HomeAfter != nil && p.AwayAfter != nil {
			h, a := *p.HomeAfter, *p.AwayAfter
			switch {
			case h > prevHome && a == prevAway:
				snap.FirstScoreSide = SideHome
			case a > prevAway && h == prevHome:
				snap.FirstScoreSide = SideAway
			case h > prevHome:
				snap.FirstScoreSide = SideHome
			case a > prevAway:
				snap.FirstScoreSide = SideAway
			}
			prevHome, prevAway = h, a
		}

		// First touchdown, and who scored it.
		if snap.FirstTDPlayerID == "" && !snap.FirstTDScorerUnknown && isTouchdown(p) {
			if scorer := touchdownScorer(p); scorer != "" {
				snap.FirstTDPlayerID = scorer
			} else {
				snap.FirstTDScorerUnknown = true
			}
		}
	}
	return snap
}

// isTouchdown: a TD result, or an interception returned the other way.
func isTouchdown(p PredictionPlay) bool {
	return p.Result == "TD" || (p.Result == "INT" && p.ReturnedForTD)
}

// touchdownScorer mirrors how the stat derivation credits touchdowns.
func touchdownScorer(p PredictionPlay) string {
	switch {
	case p.ReturnedForTD && (p.PlayType == "KO" || p.PlayType == "PUNT"):
		return p.TargetID // the returner
	case p.ReturnedForTD:
		return p.DefenderID // pick-six: the interceptor
	case predictionRushTypes[p.PlayType]:
		return p.OffQBID // the runner
	default:
		return p.TargetID // the receiver
	}
}

// SuggestLine rounds an expected value to the nearest half-point line (x.5), so
// a result can never land exactly on it. Never below 0.5.
func SuggestLine(expected float64) float64 {
	if expected < 0 || math.IsNaN(expected) {
		return 0.5
	}
	return math.Floor(expected) + 0.5
}

// SuggestedLines are the starting over/under lines for a match.
type SuggestedLines struct {
	Total   float64
	MatchXP float64
	HomeXP  float64
	AwayXP  float64
}

// TeamFormInput is a team's recent form, as the line suggester reads it.
type TeamFormInput struct {
	Games      int
	AvgFor     float64
	AvgAgainst float64
	XPGames    int
	AvgXP      float64
}

// Fallbacks when there isn't enough history to suggest from.
const (
	defaultTotalLine = 30.5
	defaultTeamXP    = 1.5
)

// SuggestLines proposes lines from each team's recent results. The expected
// score for a team blends how much it scores with how much its opponent
// concedes; the total is the sum. With too little history it falls back to the
// league average, then to fixed defaults. These are only suggestions — the
// admin edits them before publishing.
func SuggestLines(home, away TeamFormInput, leagueAvgTotal float64, leagueGames int) SuggestedLines {
	var out SuggestedLines
	switch {
	case home.Games >= 2 && away.Games >= 2:
		homeExp := (home.AvgFor + away.AvgAgainst) / 2
		awayExp := (away.AvgFor + home.AvgAgainst) / 2
		out.Total = SuggestLine(homeExp + awayExp)
	case leagueGames >= 3:
		out.Total = SuggestLine(leagueAvgTotal)
	default:
		out.Total = defaultTotalLine
	}
	teamXP := func(f TeamFormInput) float64 {
		if f.XPGames >= 2 {
			return SuggestLine(f.AvgXP)
		}
		return defaultTeamXP
	}
	out.HomeXP = teamXP(home)
	out.AwayXP = teamXP(away)
	if home.XPGames >= 2 && away.XPGames >= 2 {
		out.MatchXP = SuggestLine(home.AvgXP + away.AvgXP)
	} else {
		out.MatchXP = SuggestLine(defaultTeamXP * 2)
	}
	return out
}
