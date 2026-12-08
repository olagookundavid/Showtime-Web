package domain

import (
	"testing"
	"time"
)

func f(v float64) *float64 { return &v }

func TestMarginBand(t *testing.T) {
	cases := []struct {
		home, away int
		side, band string
	}{
		{14, 14, SideDraw, ""},
		{20, 14, SideHome, "1-6"},
		{20, 13, SideHome, "7-12"},
		{26, 14, SideHome, "7-12"},
		{27, 14, SideHome, "13-18"},
		{32, 14, SideHome, "13-18"},
		{33, 14, SideHome, "19+"},
		{0, 6, SideAway, "1-6"},
		{0, 7, SideAway, "7-12"},
		{0, 19, SideAway, "19+"},
	}
	for _, c := range cases {
		side, band := MarginBand(c.home, c.away)
		if side != c.side || band != c.band {
			t.Errorf("MarginBand(%d,%d) = %s,%q want %s,%q", c.home, c.away, side, band, c.side, c.band)
		}
	}
}

func TestValidateMarket(t *testing.T) {
	good := []PredictionMarket{
		{Kind: PredMatchResult},
		{Kind: PredTotalOU, Line: f(38.5)},
		{Kind: PredMatchXPOU, Line: f(0.5)},
		{Kind: PredTeamXPOU, Line: f(2.5), TeamSide: SideAway},
		{Kind: PredFirstScore},
		{Kind: PredFirstTD, FeaturedPlayerIDs: []string{"a", "b"}},
	}
	for _, m := range good {
		if err := ValidateMarket(m); err != nil {
			t.Errorf("%s should be valid: %v", m.Kind, err)
		}
	}
	bad := map[string]PredictionMarket{
		"unknown kind":        {Kind: "NOPE"},
		"half-time (removed)": {Kind: "HALFTIME_OU", Line: f(12.5)},
		"no line":             {Kind: PredTotalOU},
		"whole-number line":   {Kind: PredTotalOU, Line: f(38)},
		"negative line":       {Kind: PredTotalOU, Line: f(-0.5)},
		"team xp no side":     {Kind: PredTeamXPOU, Line: f(2.5)},
		"first td no players": {Kind: PredFirstTD},
		"duplicate featured":  {Kind: PredFirstTD, FeaturedPlayerIDs: []string{"a", "a"}},
		"reserved id":         {Kind: PredFirstTD, FeaturedPlayerIDs: []string{FirstTDOther}},
	}
	for name, m := range bad {
		if err := ValidateMarket(m); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
}

func TestValidatePick(t *testing.T) {
	td := PredictionMarket{Kind: PredFirstTD, FeaturedPlayerIDs: []string{"p1", "p2"}}
	ok := []struct {
		m PredictionMarket
		p Pick
	}{
		{PredictionMarket{Kind: PredMatchResult}, Pick{Side: SideHome, Band: "7-12"}},
		{PredictionMarket{Kind: PredMatchResult}, Pick{Side: SideAway}},
		{PredictionMarket{Kind: PredMatchResult}, Pick{Side: SideDraw}},
		{PredictionMarket{Kind: PredTotalOU, Line: f(38.5)}, Pick{Choice: ChoiceUnder}},
		{PredictionMarket{Kind: PredFirstScore}, Pick{Side: SideNone}},
		{td, Pick{PlayerID: "p2"}},
		{td, Pick{PlayerID: FirstTDOther}},
		{td, Pick{PlayerID: FirstTDNone}},
	}
	for i, c := range ok {
		if err := ValidatePick(c.m, c.p); err != nil {
			t.Errorf("case %d should be valid: %v", i, err)
		}
	}
	bad := []struct {
		m PredictionMarket
		p Pick
	}{
		{PredictionMarket{Kind: PredMatchResult}, Pick{}},
		{PredictionMarket{Kind: PredMatchResult}, Pick{Side: SideHome, Band: "50+"}},
		{PredictionMarket{Kind: PredMatchResult}, Pick{Side: SideDraw, Band: "1-6"}},
		{PredictionMarket{Kind: PredMatchResult}, Pick{Side: SideNone}},
		{PredictionMarket{Kind: PredTotalOU, Line: f(38.5)}, Pick{Choice: "MAYBE"}},
		{PredictionMarket{Kind: PredFirstScore}, Pick{Side: SideDraw}},
		{td, Pick{PlayerID: "stranger"}},
		{td, Pick{}},
	}
	for i, c := range bad {
		if err := ValidatePick(c.m, c.p); err == nil {
			t.Errorf("bad case %d should be rejected", i)
		}
	}
}

func TestGradeTotal_ProvisionalUntilConfirmed(t *testing.T) {
	m := PredictionMarket{Kind: PredTotalOU, Line: f(38.5)}
	over, under := Pick{Choice: ChoiceOver}, Pick{Choice: ChoiceUnder}

	snap := MatchSnapshot{HomeScore: 20, AwayScore: 12} // 32, match in progress
	if g := Grade(m, over, snap).State; g != StatePending {
		t.Fatalf("below line mid-match: over = %s, want PENDING", g)
	}

	snap = MatchSnapshot{HomeScore: 26, AwayScore: 14} // 40, past the line
	if g := Grade(m, over, snap).State; g != StateClinched {
		t.Errorf("past line: over = %s, want CLINCHED", g)
	}
	if g := Grade(m, under, snap).State; g != StateBusted {
		t.Errorf("past line: under = %s, want BUSTED", g)
	}

	// An admin deletes a TD to correct a mistake: the clinch is undone.
	snap = MatchSnapshot{HomeScore: 20, AwayScore: 14} // 34
	if g := Grade(m, over, snap).State; g != StatePending {
		t.Errorf("after correction: over = %s, want PENDING (clinch must un-clinch)", g)
	}

	// Marked FINAL under the line: under is called, but only provisionally.
	snap.MatchOver = true
	if g := Grade(m, under, snap).State; g != StateClinched {
		t.Errorf("FINAL, not confirmed: under = %s, want CLINCHED", g)
	}
	if g := Grade(m, over, snap).State; g != StateBusted {
		t.Errorf("FINAL, not confirmed: over = %s, want BUSTED", g)
	}

	// Results confirmed: settles.
	snap.Confirmed = true
	if g := Grade(m, under, snap).State; g != StateWon {
		t.Errorf("confirmed: under = %s, want WON", g)
	}
	if g := Grade(m, over, snap).State; g != StateLost {
		t.Errorf("confirmed: over = %s, want LOST", g)
	}
}

func TestGradeXP(t *testing.T) {
	home := PredictionMarket{Kind: PredTeamXPOU, Line: f(2.5), TeamSide: SideHome}
	away := PredictionMarket{Kind: PredTeamXPOU, Line: f(2.5), TeamSide: SideAway}
	both := PredictionMarket{Kind: PredMatchXPOU, Line: f(3.5)}
	over, under := Pick{Choice: ChoiceOver}, Pick{Choice: ChoiceUnder}

	snap := MatchSnapshot{Confirmed: true, HasPlayLog: true, HomeXP: 3, AwayXP: 1}
	if g := Grade(home, over, snap).State; g != StateWon {
		t.Errorf("home 3 XP over 2.5: %s, want WON", g)
	}
	if g := Grade(away, over, snap).State; g != StateLost {
		t.Errorf("away 1 XP over 2.5: %s, want LOST", g)
	}
	if g := Grade(both, over, snap).State; g != StateWon {
		t.Errorf("combined 4 XP over 3.5: %s, want WON", g)
	}

	// Marked FINAL but stats still being entered: the under side must NOT be
	// called yet — the play log may be incomplete.
	snap = MatchSnapshot{MatchOver: true, HasPlayLog: true, HomeXP: 1}
	if g := Grade(home, under, snap).State; g != StatePending {
		t.Errorf("FINAL, log mid-entry: under = %s, want PENDING", g)
	}
	// ...but an over that's already passed is safe to show.
	snap.HomeXP = 3
	if g := Grade(home, over, snap).State; g != StateClinched {
		t.Errorf("FINAL, already past line: over = %s, want CLINCHED", g)
	}

	// Confirmed on the score alone, no play log: XP picks void.
	snap = MatchSnapshot{Confirmed: true, HomeScore: 21, AwayScore: 14}
	if g := Grade(home, under, snap).State; g != StateVoid {
		t.Errorf("confirmed without play log: %s, want VOID", g)
	}
	if g := Grade(both, under, snap).State; g != StateVoid {
		t.Errorf("confirmed without play log (match XP): %s, want VOID", g)
	}
}

func TestGradeMatchResult(t *testing.T) {
	m := PredictionMarket{Kind: PredMatchResult}

	// Nothing is decided while the match is in progress, even with a big lead.
	if g := Grade(m, Pick{Side: SideHome, Band: "19+"}, MatchSnapshot{HomeScore: 30}).State; g != StatePending {
		t.Errorf("in progress: %s, want PENDING", g)
	}

	// Marked FINAL: provisional verdict with points showing.
	over := MatchSnapshot{MatchOver: true, HomeScore: 20, AwayScore: 12} // home by 8 → 7-12
	r := Grade(m, Pick{Side: SideHome, Band: "7-12"}, over)
	if r.State != StateClinched || !r.WinnerRight || !r.BandRight {
		t.Errorf("FINAL, not confirmed, right call: %+v", r)
	}
	if r = Grade(m, Pick{Side: SideAway}, over); r.State != StateBusted {
		t.Errorf("FINAL, not confirmed, wrong call: %+v", r)
	}

	final := over
	final.Confirmed = true
	r = Grade(m, Pick{Side: SideHome, Band: "7-12"}, final)
	if r.State != StateWon || !r.WinnerRight || !r.BandRight {
		t.Errorf("right winner + band: %+v", r)
	}
	r = Grade(m, Pick{Side: SideHome, Band: "1-6"}, final)
	if r.State != StateWon || !r.WinnerRight || r.BandRight {
		t.Errorf("right winner, wrong band: %+v", r)
	}
	r = Grade(m, Pick{Side: SideHome}, final)
	if r.State != StateWon || !r.WinnerRight || r.BandRight {
		t.Errorf("winner only: %+v", r)
	}
	r = Grade(m, Pick{Side: SideAway, Band: "7-12"}, final)
	if r.State != StateLost || r.WinnerRight || r.BandRight {
		t.Errorf("wrong winner must not get band credit: %+v", r)
	}

	draw := MatchSnapshot{Confirmed: true, HomeScore: 12, AwayScore: 12}
	r = Grade(m, Pick{Side: SideDraw}, draw)
	if r.State != StateWon || !r.WinnerRight || r.BandRight {
		t.Errorf("called the draw: %+v", r)
	}
	if r = Grade(m, Pick{Side: SideHome, Band: "1-6"}, draw); r.State != StateLost {
		t.Errorf("draw vs home pick: %+v", r)
	}
}

func TestGradeFirstScore(t *testing.T) {
	m := PredictionMarket{Kind: PredFirstScore}
	if g := Grade(m, Pick{Side: SideHome}, MatchSnapshot{}).State; g != StatePending {
		t.Errorf("no score yet: %s, want PENDING", g)
	}
	snap := MatchSnapshot{HasPlayLog: true, FirstScoreSide: SideAway}
	if g := Grade(m, Pick{Side: SideAway}, snap).State; g != StateClinched {
		t.Errorf("away scored first, picked away: %s, want CLINCHED", g)
	}
	if g := Grade(m, Pick{Side: SideHome}, snap).State; g != StateBusted {
		t.Errorf("away scored first, picked home: %s, want BUSTED", g)
	}
	if g := Grade(m, Pick{Side: SideNone}, snap).State; g != StateBusted {
		t.Errorf("a score happened, picked none: %s, want BUSTED", g)
	}
	snap.Confirmed = true
	if g := Grade(m, Pick{Side: SideAway}, snap).State; g != StateWon {
		t.Errorf("confirmed: %s, want WON", g)
	}

	// Marked FINAL with a score but the play log hasn't been entered yet:
	// "no score" must NOT be paid out — it stays pending.
	late := MatchSnapshot{MatchOver: true, HomeScore: 14, AwayScore: 7}
	if g := Grade(m, Pick{Side: SideNone}, late).State; g != StatePending {
		t.Errorf("FINAL, no log yet, picked none: %s, want PENDING", g)
	}
	// Confirmed without ever getting a play log: void.
	late.Confirmed = true
	if g := Grade(m, Pick{Side: SideHome}, late).State; g != StateVoid {
		t.Errorf("confirmed without play log: %s, want VOID", g)
	}
	// Play log exists but has no scoring play, yet the score isn't 0–0: bad data, void.
	odd := MatchSnapshot{Confirmed: true, HasPlayLog: true, HomeScore: 7}
	if g := Grade(m, Pick{Side: SideNone}, odd).State; g != StateVoid {
		t.Errorf("score without a scoring play: %s, want VOID", g)
	}

	// Confirmed 0–0 with a play log: only "no score" wins.
	scoreless := MatchSnapshot{Confirmed: true, HasPlayLog: true}
	if g := Grade(m, Pick{Side: SideNone}, scoreless).State; g != StateWon {
		t.Errorf("scoreless, picked none: %s, want WON", g)
	}
	if g := Grade(m, Pick{Side: SideHome}, scoreless).State; g != StateLost {
		t.Errorf("scoreless, picked home: %s, want LOST", g)
	}
}

func TestGradeFirstTD(t *testing.T) {
	m := PredictionMarket{Kind: PredFirstTD, FeaturedPlayerIDs: []string{"p1", "p2"}}
	if g := Grade(m, Pick{PlayerID: "p1"}, MatchSnapshot{}).State; g != StatePending {
		t.Errorf("no TD yet: %s, want PENDING", g)
	}
	// A featured player scores first.
	snap := MatchSnapshot{HasPlayLog: true, FirstTDPlayerID: "p2"}
	if g := Grade(m, Pick{PlayerID: "p2"}, snap).State; g != StateClinched {
		t.Errorf("named the scorer: %s, want CLINCHED", g)
	}
	if g := Grade(m, Pick{PlayerID: "p1"}, snap).State; g != StateBusted {
		t.Errorf("named the wrong player: %s, want BUSTED", g)
	}
	if g := Grade(m, Pick{PlayerID: FirstTDOther}, snap).State; g != StateBusted {
		t.Errorf("OTHER when a featured player scored: %s, want BUSTED", g)
	}
	// Someone not featured scores first: OTHER wins.
	snap = MatchSnapshot{Confirmed: true, HasPlayLog: true, FirstTDPlayerID: "stranger"}
	if g := Grade(m, Pick{PlayerID: FirstTDOther}, snap).State; g != StateWon {
		t.Errorf("OTHER when a non-featured player scored: %s, want WON", g)
	}
	if g := Grade(m, Pick{PlayerID: "p1"}, snap).State; g != StateLost {
		t.Errorf("featured pick when a stranger scored: %s, want LOST", g)
	}

	// No touchdown: only payable once confirmed, with a play log.
	if g := Grade(m, Pick{PlayerID: FirstTDNone}, MatchSnapshot{MatchOver: true}).State; g != StatePending {
		t.Errorf("'no TD' before confirmation: %s, want PENDING", g)
	}
	if g := Grade(m, Pick{PlayerID: FirstTDNone}, MatchSnapshot{Confirmed: true, HasPlayLog: true}).State; g != StateWon {
		t.Errorf("confirmed, no TD, picked none: %s, want WON", g)
	}
	if g := Grade(m, Pick{PlayerID: FirstTDNone}, MatchSnapshot{Confirmed: true}).State; g != StateVoid {
		t.Errorf("confirmed without play log: %s, want VOID", g)
	}

	// TD logged without a scorer: can't grade, must not pay out "no TD".
	unknown := MatchSnapshot{HasPlayLog: true, FirstTDScorerUnknown: true}
	if g := Grade(m, Pick{PlayerID: FirstTDNone}, unknown).State; g != StatePending {
		t.Errorf("scorer unknown, not confirmed: %s, want PENDING", g)
	}
	unknown.Confirmed = true
	if g := Grade(m, Pick{PlayerID: FirstTDNone}, unknown).State; g != StateVoid {
		t.Errorf("scorer unknown, confirmed: %s, want VOID", g)
	}

	// Picked a featured player who isn't on either team sheet: void, not lost.
	sheet := map[string]bool{"p2": true, "stranger": true}
	absent := MatchSnapshot{HasPlayLog: true, FirstTDPlayerID: "p2", TeamSheetPlayerIDs: sheet}
	if g := Grade(m, Pick{PlayerID: "p1"}, absent).State; g != StatePending {
		t.Errorf("absent player, not confirmed: %s, want PENDING", g)
	}
	absent.Confirmed = true
	if g := Grade(m, Pick{PlayerID: "p1"}, absent).State; g != StateVoid {
		t.Errorf("absent player, confirmed: %s, want VOID", g)
	}
	// Players who are on the sheet are graded normally.
	if g := Grade(m, Pick{PlayerID: "p2"}, absent).State; g != StateWon {
		t.Errorf("present player who scored: %s, want WON", g)
	}
	// Unknown sheet (nil) never voids for absence.
	noSheet := MatchSnapshot{Confirmed: true, HasPlayLog: true, FirstTDPlayerID: "p2"}
	if g := Grade(m, Pick{PlayerID: "p1"}, noSheet).State; g != StateLost {
		t.Errorf("sheet unknown: %s, want LOST", g)
	}
}

func TestGradeVoid(t *testing.T) {
	m := PredictionMarket{Kind: PredTotalOU, Line: f(38.5)}
	snap := MatchSnapshot{Voided: true, Confirmed: true, HomeScore: 50}
	r := Grade(m, Pick{Choice: ChoiceOver}, snap)
	if r.State != StateVoid || !r.State.Settled() {
		t.Errorf("voided match: %+v", r)
	}
	if pts := DefaultPredictionPoints().Score(PredTotalOU, r, true); pts != 0 {
		t.Errorf("void pick scored %d, want 0", pts)
	}
}

func TestScore(t *testing.T) {
	pp := DefaultPredictionPoints()

	won := Result{State: StateWon, WinnerRight: true, BandRight: true}
	if got := pp.Score(PredMatchResult, won, false); got != 8 {
		t.Errorf("winner + band = %d, want 8", got)
	}
	if got := pp.Score(PredMatchResult, won, true); got != 16 {
		t.Errorf("winner + band with banker = %d, want 16", got)
	}
	winnerOnly := Result{State: StateWon, WinnerRight: true}
	if got := pp.Score(PredMatchResult, winnerOnly, false); got != 3 {
		t.Errorf("winner only = %d, want 3", got)
	}
	lost := Result{State: StateLost}
	if got := pp.Score(PredMatchResult, lost, true); got != 0 {
		t.Errorf("lost with banker = %d, want 0 (banker only doubles, never penalises)", got)
	}

	if got := pp.Score(PredFirstTD, Result{State: StateWon}, false); got != 8 {
		t.Errorf("first TD won = %d, want 8", got)
	}
	// Clinched shows projected points; busted/pending show none.
	if got := pp.Score(PredFirstTD, Result{State: StateClinched}, true); got != 16 {
		t.Errorf("first TD clinched + banker = %d, want 16", got)
	}
	for _, s := range []PickState{StatePending, StateBusted, StateLost, StateVoid} {
		if got := pp.Score(PredTotalOU, Result{State: s}, false); got != 0 {
			t.Errorf("state %s scored %d, want 0", s, got)
		}
	}
}

func TestValidateCard(t *testing.T) {
	rules := DefaultCardRules()
	card := func(picks ...CardPick) error { return ValidateCard(picks, rules) }

	if err := card(
		CardPick{MarketID: "m1", MatchID: "A", Kind: PredMatchResult},
		CardPick{MarketID: "m2", MatchID: "B", Kind: PredMatchResult},
		CardPick{MarketID: "b1", MatchID: "A", Kind: PredTotalOU, Banker: true},
		CardPick{MarketID: "b2", MatchID: "B", Kind: PredFirstScore},
		CardPick{MarketID: "b3", MatchID: "B", Kind: PredFirstTD},
	); err != nil {
		t.Errorf("a legal card was rejected: %v", err)
	}

	if err := card(
		CardPick{MarketID: "b1", Kind: PredTotalOU},
		CardPick{MarketID: "b2", Kind: PredFirstScore},
		CardPick{MarketID: "b3", Kind: PredFirstTD},
		CardPick{MarketID: "b4", Kind: PredMatchXPOU},
	); err == nil {
		t.Error("4 bonus picks should exceed the allowance of 3")
	}
	if err := card(
		CardPick{MarketID: "m1", MatchID: "A", Kind: PredMatchResult},
		CardPick{MarketID: "m2", MatchID: "A", Kind: PredMatchResult},
	); err == nil {
		t.Error("two winner picks for one fixture should be rejected")
	}
	if err := card(
		CardPick{MarketID: "b1", Kind: PredTotalOU, Banker: true},
		CardPick{MarketID: "b2", Kind: PredFirstScore, Banker: true},
	); err == nil {
		t.Error("two bankers should be rejected")
	}
	if err := card(
		CardPick{MarketID: "b1", Kind: PredTotalOU},
		CardPick{MarketID: "b1", Kind: PredTotalOU},
	); err == nil {
		t.Error("two picks on one market should be rejected")
	}
	// Match picks are free: five fixtures, five winner picks, no bonus used.
	if err := card(
		CardPick{MarketID: "m1", MatchID: "A", Kind: PredMatchResult},
		CardPick{MarketID: "m2", MatchID: "B", Kind: PredMatchResult},
		CardPick{MarketID: "m3", MatchID: "C", Kind: PredMatchResult},
		CardPick{MarketID: "m4", MatchID: "D", Kind: PredMatchResult},
		CardPick{MarketID: "m5", MatchID: "E", Kind: PredMatchResult},
	); err != nil {
		t.Errorf("five match picks should be fine: %v", err)
	}
}

func customMarket(answer string) PredictionMarket {
	return PredictionMarket{
		Kind: PredCustom, Question: "Will there be a safety?", Options: []string{"Yes", "No"}, Points: 6, Answer: answer,
	}
}

func TestValidateCustomScenario(t *testing.T) {
	if err := ValidateMarket(customMarket("")); err != nil {
		t.Fatalf("a good scenario was refused: %v", err)
	}
	bad := map[string]PredictionMarket{
		"no question":          {Kind: PredCustom, Options: []string{"Yes", "No"}, Points: 3},
		"one option":           {Kind: PredCustom, Question: "q?", Options: []string{"Yes"}, Points: 3},
		"seven options":        {Kind: PredCustom, Question: "q?", Options: []string{"a", "b", "c", "d", "e", "f", "g"}, Points: 3},
		"duplicate option":     {Kind: PredCustom, Question: "q?", Options: []string{"Yes", "yes"}, Points: 3},
		"blank option":         {Kind: PredCustom, Question: "q?", Options: []string{"Yes", " "}, Points: 3},
		"zero points":          {Kind: PredCustom, Question: "q?", Options: []string{"Yes", "No"}},
		"answer not an option": {Kind: PredCustom, Question: "q?", Options: []string{"Yes", "No"}, Points: 3, Answer: "Maybe"},
	}
	for name, m := range bad {
		if err := ValidateMarket(m); err == nil {
			t.Errorf("%s: want an error", name)
		}
	}
	if err := ValidatePick(customMarket(""), Pick{Option: "Maybe"}); err == nil {
		t.Error("a pick outside the options must be refused")
	}
	if err := ValidatePick(customMarket(""), Pick{Option: "Yes"}); err != nil {
		t.Errorf("a valid option was refused: %v", err)
	}
}

func TestGradeCustomScenario(t *testing.T) {
	yes := Pick{Option: "Yes"}
	finished := MatchSnapshot{MatchOver: true}
	confirmed := MatchSnapshot{MatchOver: true, Confirmed: true}

	if got := Grade(customMarket(""), yes, finished).State; got != StatePending {
		t.Errorf("no answer yet = %s, want PENDING", got)
	}
	if got := Grade(customMarket(""), yes, confirmed).State; got != StateVoid {
		t.Errorf("confirmed with no answer = %s, want VOID", got)
	}
	if got := Grade(customMarket("Yes"), yes, finished).State; got != StateClinched {
		t.Errorf("right, unconfirmed = %s, want CLINCHED", got)
	}
	if got := Grade(customMarket("No"), yes, finished).State; got != StateBusted {
		t.Errorf("wrong, unconfirmed = %s, want BUSTED", got)
	}
	if got := Grade(customMarket("Yes"), yes, confirmed).State; got != StateWon {
		t.Errorf("right, confirmed = %s, want WON", got)
	}
	if got := Grade(customMarket("No"), yes, confirmed).State; got != StateLost {
		t.Errorf("wrong, confirmed = %s, want LOST", got)
	}
	if got := Grade(customMarket("Yes"), yes, MatchSnapshot{Voided: true}).State; got != StateVoid {
		t.Errorf("voided match = %s, want VOID", got)
	}
}

func TestCustomScenarioScoring(t *testing.T) {
	pp := DefaultPredictionPoints()
	m := customMarket("Yes")
	won := Result{State: StateWon}
	if got := pp.ScoreMarket(m, won, false); got != 6 {
		t.Errorf("a right scenario = %d, want its own 6 points", got)
	}
	if got := pp.ScoreMarket(m, won, true); got != 12 {
		t.Errorf("banker on a scenario = %d, want 12", got)
	}
	if got := pp.ScoreMarket(m, Result{State: StateLost}, true); got != 0 {
		t.Errorf("a wrong scenario scored %d", got)
	}
	if got := pp.PointsForMarket(m); got != 6 {
		t.Errorf("PointsForMarket = %d, want 6", got)
	}
}

func TestRoundClosesAtDefaultsToFirstKickoff(t *testing.T) {
	kick := time.Date(2099, 1, 1, 13, 0, 0, 0, time.UTC)
	custom := kick.Add(-2 * time.Hour)

	if got := RoundClosesAt(nil, &kick); got == nil || !got.Equal(kick) {
		t.Errorf("default close = %v, want the first kickoff %v", got, kick)
	}
	if got := RoundClosesAt(&custom, &kick); got == nil || !got.Equal(custom) {
		t.Errorf("a set close = %v, want %v", got, custom)
	}
	if got := RoundClosesAt(nil, nil); got != nil {
		t.Errorf("a round with no fixtures and no close time has no close, got %v", got)
	}

	if RoundClosed(nil, kick) {
		t.Error("no close time means not closed")
	}
	if RoundClosed(&kick, kick.Add(-time.Second)) {
		t.Error("closed a second early")
	}
	if !RoundClosed(&kick, kick) {
		t.Error("must be closed at the close time")
	}
}
