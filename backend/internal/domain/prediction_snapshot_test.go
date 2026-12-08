package domain

import (
	"testing"
	"time"
)

func ip(v int) *int { return &v }

func testMatch() PredictionMatchInfo {
	return PredictionMatchInfo{
		MatchID: "m1", HomeTeamID: "H", AwayTeamID: "A", Status: "FINISHED",
		HomeScore: ip(13), AwayScore: ip(7),
	}
}

func TestBuildSnapshot_FirstScoreAndTD(t *testing.T) {
	plays := []PredictionPlay{
		// Out of order on purpose: seq decides.
		{Seq: 3, PlayType: "RUN", Result: "TD", OffenseTeamID: "A", OffQBID: "runnerA", HomeAfter: ip(7), AwayAfter: ip(7)},
		{Seq: 1, PlayType: "CP", Result: "1D", OffenseTeamID: "H", HomeAfter: ip(0), AwayAfter: ip(0)},
		{Seq: 2, PlayType: "TDP", Result: "TD", OffenseTeamID: "H", OffQBID: "qbH", TargetID: "recH", HomeAfter: ip(6), AwayAfter: ip(0)},
	}
	snap := BuildMatchSnapshot(testMatch(), plays, PredictionMatchState{}, nil)
	if snap.FirstScoreSide != SideHome {
		t.Errorf("first score = %q, want HOME", snap.FirstScoreSide)
	}
	if snap.FirstTDPlayerID != "recH" {
		t.Errorf("first TD scorer = %q, want recH (the receiver of the earliest TD)", snap.FirstTDPlayerID)
	}
	if !snap.HasPlayLog || !snap.MatchOver || snap.Confirmed || snap.Voided {
		t.Errorf("flags wrong: %+v", snap)
	}
	if snap.HomeScore != 13 || snap.AwayScore != 7 {
		t.Errorf("score = %d-%d, want 13-7", snap.HomeScore, snap.AwayScore)
	}
}

func TestBuildSnapshot_NoScoreYet(t *testing.T) {
	plays := []PredictionPlay{
		{Seq: 1, PlayType: "CP", Result: "1D", OffenseTeamID: "H", HomeAfter: ip(0), AwayAfter: ip(0)},
		{Seq: 2, PlayType: "INC", Result: "INC", OffenseTeamID: "H", HomeAfter: ip(0), AwayAfter: ip(0)},
	}
	snap := BuildMatchSnapshot(testMatch(), plays, PredictionMatchState{}, nil)
	if snap.FirstScoreSide != "" || snap.FirstTDPlayerID != "" || snap.FirstTDScorerUnknown {
		t.Errorf("nothing has scored yet: %+v", snap)
	}
}

func TestBuildSnapshot_DefenceScoresFirst(t *testing.T) {
	// A pick-six: home has the ball, away scores. The first score is AWAY, and
	// the scorer is the interceptor.
	plays := []PredictionPlay{
		{Seq: 1, PlayType: "INT", Result: "INT", OffenseTeamID: "H", OffQBID: "qbH", DefenderID: "dbA",
			ReturnedForTD: true, HomeAfter: ip(0), AwayAfter: ip(6)},
	}
	snap := BuildMatchSnapshot(testMatch(), plays, PredictionMatchState{}, nil)
	if snap.FirstScoreSide != SideAway {
		t.Errorf("first score = %q, want AWAY", snap.FirstScoreSide)
	}
	if snap.FirstTDPlayerID != "dbA" {
		t.Errorf("first TD scorer = %q, want dbA", snap.FirstTDPlayerID)
	}
}

func TestBuildSnapshot_TouchdownScorers(t *testing.T) {
	cases := []struct {
		name string
		play PredictionPlay
		want string
	}{
		{"pass TD → receiver", PredictionPlay{PlayType: "TDP", Result: "TD", OffQBID: "qb", TargetID: "rec"}, "rec"},
		{"run TD → carrier", PredictionPlay{PlayType: "RUN", Result: "TD", OffQBID: "runner"}, "runner"},
		{"QB run → carrier", PredictionPlay{PlayType: "QBR", Result: "TD", OffQBID: "qb"}, "qb"},
		{"throw-off return TD → returner", PredictionPlay{PlayType: "KO", Result: "TD", ReturnedForTD: true, TargetID: "ret", DefenderID: "cov"}, "ret"},
		{"punt return TD → returner", PredictionPlay{PlayType: "PUNT", Result: "TD", ReturnedForTD: true, TargetID: "ret"}, "ret"},
	}
	for _, c := range cases {
		c.play.Seq = 1
		snap := BuildMatchSnapshot(testMatch(), []PredictionPlay{c.play}, PredictionMatchState{}, nil)
		if snap.FirstTDPlayerID != c.want {
			t.Errorf("%s: scorer = %q, want %q", c.name, snap.FirstTDPlayerID, c.want)
		}
	}
}

func TestBuildSnapshot_TouchdownWithoutScorer(t *testing.T) {
	plays := []PredictionPlay{{Seq: 1, PlayType: "TDP", Result: "TD", OffenseTeamID: "H", HomeAfter: ip(6), AwayAfter: ip(0)}}
	snap := BuildMatchSnapshot(testMatch(), plays, PredictionMatchState{}, nil)
	if !snap.FirstTDScorerUnknown || snap.FirstTDPlayerID != "" {
		t.Errorf("a TD with no scorer must be flagged unknown: %+v", snap)
	}
	// And the grader must then refuse to pay "no touchdown".
	m := PredictionMarket{Kind: PredFirstTD, FeaturedPlayerIDs: []string{"p1"}}
	snap.Confirmed = true
	if g := Grade(m, Pick{PlayerID: FirstTDNone}, snap).State; g != StateVoid {
		t.Errorf("unknown scorer + confirmed: %s, want VOID", g)
	}
}

func TestBuildSnapshot_ExtraPoints(t *testing.T) {
	plays := []PredictionPlay{
		{Seq: 1, PlayType: "XP-P", Result: "XP", OffenseTeamID: "H"},
		{Seq: 2, PlayType: "PAT-R", Result: "XP", OffenseTeamID: "H"},
		{Seq: 3, PlayType: "XP-P", Result: "XPF", OffenseTeamID: "H"},                     // failed
		{Seq: 4, PlayType: "XP-P", Result: "XP", OffenseTeamID: "A", ReturnedForTD: true}, // returned: defence scored
		{Seq: 5, PlayType: "PAT-R", Result: "XP", OffenseTeamID: "A"},
	}
	snap := BuildMatchSnapshot(testMatch(), plays, PredictionMatchState{}, nil)
	if snap.HomeXP != 2 || snap.AwayXP != 1 {
		t.Errorf("XP = %d/%d, want 2/1 (failed and returned extra points don't count)", snap.HomeXP, snap.AwayXP)
	}
}

func TestBuildSnapshot_StatusAndState(t *testing.T) {
	m := testMatch()
	m.Status = "POSTPONED"
	if !BuildMatchSnapshot(m, nil, PredictionMatchState{}, nil).Voided {
		t.Error("a postponed match must void its picks")
	}
	m.Status = "FINISHED"
	snap := BuildMatchSnapshot(m, nil, PredictionMatchState{Voided: true}, nil)
	if !snap.Voided {
		t.Error("an admin-voided match must void its picks")
	}
	snap = BuildMatchSnapshot(m, nil, PredictionMatchState{Confirmed: true}, nil)
	if !snap.Confirmed || snap.HasPlayLog {
		t.Errorf("confirmed with no log: %+v", snap)
	}
	live := testMatch()
	live.Status = "LIVE"
	live.HomeScore, live.AwayScore = nil, nil
	snap = BuildMatchSnapshot(live, nil, PredictionMatchState{}, nil)
	if snap.MatchOver || snap.HomeScore != 0 || snap.AwayScore != 0 {
		t.Errorf("live match with no score: %+v", snap)
	}
	sheet := map[string]bool{"p1": true}
	if got := BuildMatchSnapshot(m, nil, PredictionMatchState{}, sheet).TeamSheetPlayerIDs; !got["p1"] {
		t.Error("team sheet should be carried through")
	}
	if got := BuildMatchSnapshot(m, nil, PredictionMatchState{}, map[string]bool{}).TeamSheetPlayerIDs; got != nil {
		t.Error("an empty team sheet means unknown, not 'nobody is on it'")
	}
}

func TestMatchLocked(t *testing.T) {
	k := time.Date(2026, 12, 6, 13, 0, 0, 0, time.UTC)
	m := PredictionMatchInfo{Status: "SCHEDULED", Kickoff: k}
	if m.Locked(k.Add(-time.Minute)) {
		t.Error("before kickoff should be open")
	}
	if !m.Locked(k) || !m.Locked(k.Add(time.Hour)) {
		t.Error("at/after kickoff should be locked")
	}
	m.Status = "LIVE"
	if !m.Locked(k.Add(-time.Hour)) {
		t.Error("a LIVE match is locked even if the clock says it hasn't started")
	}
	m.Status = "POSTPONED"
	if !m.Locked(k.Add(-time.Hour)) {
		t.Error("a postponed match is not open for picks")
	}
}

func TestSuggestLine(t *testing.T) {
	cases := map[float64]float64{0: 0.5, 0.4: 0.5, 1.0: 1.5, 1.9: 1.5, 2.0: 2.5, 37.2: 37.5, 38.0: 38.5, -3: 0.5}
	for in, want := range cases {
		if got := SuggestLine(in); got != want {
			t.Errorf("SuggestLine(%v) = %v, want %v", in, got, want)
		}
	}
	// Every suggestion must be a valid market line.
	for _, x := range []float64{0, 1, 17.3, 40, 55.9} {
		l := SuggestLine(x)
		if err := ValidateMarket(PredictionMarket{Kind: PredTotalOU, Line: &l}); err != nil {
			t.Errorf("SuggestLine(%v) = %v is not a valid line: %v", x, l, err)
		}
	}
}

func TestSuggestLines(t *testing.T) {
	// Both teams have history: blend what each scores with what the other concedes.
	home := TeamFormInput{Games: 4, AvgFor: 20, AvgAgainst: 14, XPGames: 4, AvgXP: 2.2}
	away := TeamFormInput{Games: 4, AvgFor: 16, AvgAgainst: 18, XPGames: 4, AvgXP: 1.4}
	l := SuggestLines(home, away, 30, 20)
	// home exp = (20+18)/2 = 19, away exp = (16+14)/2 = 15 → 34 → 34.5
	if l.Total != 34.5 {
		t.Errorf("total = %v, want 34.5", l.Total)
	}
	if l.HomeXP != 2.5 || l.AwayXP != 1.5 || l.MatchXP != 3.5 {
		t.Errorf("xp lines = %v/%v/%v, want 2.5/1.5/3.5", l.HomeXP, l.AwayXP, l.MatchXP)
	}
	// No team history: league average.
	l = SuggestLines(TeamFormInput{}, TeamFormInput{}, 28.4, 10)
	if l.Total != 28.5 {
		t.Errorf("league fallback total = %v, want 28.5", l.Total)
	}
	// Nothing at all: fixed defaults, still valid half-point lines.
	l = SuggestLines(TeamFormInput{}, TeamFormInput{}, 0, 0)
	if l.Total != 30.5 || l.HomeXP != 1.5 || l.AwayXP != 1.5 || l.MatchXP != 3.5 {
		t.Errorf("defaults = %+v", l)
	}
}
