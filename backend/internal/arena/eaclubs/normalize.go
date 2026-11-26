package eaclubs

import (
	"encoding/json"
	"fmt"
	"sort"
	"time"
)

// Result is one match seen from one club's history, in plain Go values.
type Result struct {
	EAMatchID string
	// PlayedAt is derived from EA's timestamp. Treat it as "recorded around
	// here", not as an exact kick-off.
	PlayedAt     time.Time
	ClubID       string // whose history this came from
	OpponentID   string
	GoalsFor     int
	GoalsAgainst int
	Players      []PlayerResult // this club's players only
}

// PlayerResult is a club player's line, with EA's raw event counters kept.
type PlayerResult struct {
	EAPlayerID    string
	Name          string
	Position      string
	Rating        float64
	Goals         int
	Assists       int
	Shots         int
	PassAttempts  int
	PassesMade    int
	TackleAttempt int
	TacklesMade   int
	Saves         int
	GoalsConceded int
	SecondsPlayed int
	MotM          bool
	EventAgg      [4]string
}

// Normalize turns a match from clubID's history into a Result. It fails when
// the match doesn't have exactly two clubs including clubID, rather than guess.
func Normalize(clubID string, m Match) (Result, error) {
	if m.MatchID == "" {
		return Result{}, fmt.Errorf("match has no matchId")
	}
	me, ok := m.Clubs[clubID]
	if !ok {
		return Result{}, fmt.Errorf("match %s: club %s not in clubs", m.MatchID, clubID)
	}
	if len(m.Clubs) != 2 {
		return Result{}, fmt.Errorf("match %s: expected 2 clubs, found %d", m.MatchID, len(m.Clubs))
	}
	r := Result{
		EAMatchID:    m.MatchID.String(),
		PlayedAt:     time.Unix(int64(m.Timestamp), 0).UTC(),
		ClubID:       clubID,
		GoalsFor:     me.Goals.Int(),
		GoalsAgainst: me.GoalsAgainst.Int(),
	}
	for id := range m.Clubs {
		if id != clubID {
			r.OpponentID = id
		}
	}
	for pid, p := range m.Players[clubID] {
		r.Players = append(r.Players, PlayerResult{
			EAPlayerID: pid, Name: p.Name.String(), Position: p.Pos.String(),
			Rating: float64(p.Rating), Goals: p.Goals.Int(), Assists: p.Assists.Int(),
			Shots: p.Shots.Int(), PassAttempts: p.PassAttempts.Int(), PassesMade: p.PassesMade.Int(),
			TackleAttempt: p.TackleAttempt.Int(), TacklesMade: p.TacklesMade.Int(),
			Saves: p.Saves.Int(), GoalsConceded: p.GoalsConceded.Int(),
			SecondsPlayed: p.SecondsPlayed.Int(), MotM: bool(p.MotM),
			EventAgg: [4]string{p.EventAgg0.String(), p.EventAgg1.String(), p.EventAgg2.String(), p.EventAgg3.String()},
		})
	}
	sort.Slice(r.Players, func(i, j int) bool { return r.Players[i].Name < r.Players[j].Name })
	return r, nil
}

// Verdict is the outcome of comparing the two clubs' views of one match.
type Verdict string

const (
	// VerifiedBoth: both histories hold the match and agree on the score.
	VerifiedBoth Verdict = "verified"
	// SingleSource: only one club's history has it (yet). Not a rejection.
	SingleSource Verdict = "single_source"
	// Mismatch: both have it but they disagree. Needs a human.
	Mismatch Verdict = "mismatch"
)

// Verify compares a match as seen by the two clubs. Pass nil for b when the
// opponent's history does not (yet) contain it.
func Verify(a Result, b *Result) (Verdict, string) {
	if b == nil {
		return SingleSource, "only one club's history has this match"
	}
	switch {
	case a.EAMatchID != b.EAMatchID:
		return Mismatch, "different EA match ids"
	case a.ClubID != b.OpponentID || b.ClubID != a.OpponentID:
		return Mismatch, "clubs do not mirror each other"
	case a.GoalsFor != b.GoalsAgainst || a.GoalsAgainst != b.GoalsFor:
		return Mismatch, fmt.Sprintf("scores differ: %d-%d vs %d-%d", a.GoalsFor, a.GoalsAgainst, b.GoalsAgainst, b.GoalsFor)
	}
	return VerifiedBoth, ""
}

// ObservedFields lists every JSON key seen at the match, club-side and player
// level across the given matches, with how many objects carried it. It is how
// the probe reports which of the brief's expected fields really exist.
func ObservedFields(matches []Match) (matchKeys, clubKeys, playerKeys map[string]int) {
	matchKeys, clubKeys, playerKeys = map[string]int{}, map[string]int{}, map[string]int{}
	for _, m := range matches {
		var top map[string]json.RawMessage
		if json.Unmarshal(m.Raw, &top) != nil {
			continue
		}
		for k := range top {
			matchKeys[k]++
		}
		var clubs map[string]map[string]json.RawMessage
		if json.Unmarshal(top["clubs"], &clubs) == nil {
			for _, side := range clubs {
				for k := range side {
					clubKeys[k]++
				}
			}
		}
		var players map[string]map[string]map[string]json.RawMessage
		if json.Unmarshal(top["players"], &players) == nil {
			for _, club := range players {
				for _, p := range club {
					for k := range p {
						playerKeys[k]++
					}
				}
			}
		}
	}
	return
}
