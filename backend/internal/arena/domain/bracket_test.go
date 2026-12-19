package domain

import "testing"

func TestPlanBracket(t *testing.T) {
	ranked := []string{"a", "b", "c", "d", "e"}

	semis, err := PlanBracket(4, ranked)
	if err != nil {
		t.Fatal(err)
	}
	if len(semis) != 3 {
		t.Fatalf("4 spots should plan 3 matches, got %d", len(semis))
	}
	if semis[0].HomeClubID != "a" || semis[0].AwayClubID != "d" || semis[1].HomeClubID != "b" || semis[1].AwayClubID != "c" {
		t.Errorf("semis should be 1v4 and 2v3, got %+v", semis[:2])
	}
	if semis[0].FeedsKey != "final" || semis[0].FeedsSlot != "home" || semis[1].FeedsSlot != "away" {
		t.Errorf("semi winners should feed the final's home and away: %+v", semis[:2])
	}
	if semis[2].Stage != StageFinal || semis[2].HomeClubID != "" || semis[2].AwayClubID != "" {
		t.Errorf("the final starts empty: %+v", semis[2])
	}

	final, err := PlanBracket(2, ranked)
	if err != nil || len(final) != 1 || final[0].HomeClubID != "a" || final[0].AwayClubID != "b" {
		t.Errorf("2 spots is a straight 1v2 final, got %+v, %v", final, err)
	}

	if _, err := PlanBracket(0, ranked); err == nil {
		t.Error("0 spots should refuse")
	}
	if _, err := PlanBracket(4, ranked[:3]); err == nil {
		t.Error("4 spots with 3 clubs should refuse")
	}
	if _, err := PlanBracket(2, ranked[:1]); err == nil {
		t.Error("a final with 1 club should refuse")
	}
	if _, err := PlanBracket(8, ranked); err == nil {
		t.Error("unsupported spot counts should refuse")
	}
}

func TestPlanBracketSeven(t *testing.T) {
	ranked := []string{"a", "b", "c", "d", "e", "f", "g"}

	if _, err := PlanBracket(7, ranked[:6]); err == nil {
		t.Error("7 spots with 6 clubs should refuse")
	}

	quarterOpponents := map[string]bool{}
	byeFeeders := map[string]bool{}
	for i := 0; i < 200; i++ {
		plan, err := PlanBracket(7, ranked)
		if err != nil {
			t.Fatal(err)
		}
		if len(plan) != 6 {
			t.Fatalf("7 spots should plan 6 matches, got %d", len(plan))
		}
		byKey := map[string]BracketMatch{}
		for _, m := range plan {
			byKey[m.Key] = m
		}

		// "a" (1st) has a bye: straight into semi1, no quarter-final for it.
		if byKey["semi1"].HomeClubID != "a" {
			t.Fatalf("semi1's home should be the bye, got %+v", byKey["semi1"])
		}
		for _, k := range []string{"quarter1", "quarter2", "quarter3"} {
			if byKey[k].HomeClubID == "a" || byKey[k].AwayClubID == "a" {
				t.Fatalf("the bye should not appear in %s: %+v", k, byKey[k])
			}
		}

		// "b", "c", "d" (2nd-4th) each anchor one quarter-final against one of
		// "e", "f", "g" (5th-7th), with no repeats.
		anchors := map[string]string{"quarter1": "b", "quarter2": "c", "quarter3": "d"}
		seenOpponents := map[string]bool{}
		for k, anchor := range anchors {
			m := byKey[k]
			if m.HomeClubID != anchor {
				t.Fatalf("%s should be anchored by %s, got %+v", k, anchor, m)
			}
			if m.AwayClubID != "e" && m.AwayClubID != "f" && m.AwayClubID != "g" {
				t.Fatalf("%s's opponent should be one of e/f/g, got %+v", k, m)
			}
			if seenOpponents[m.AwayClubID] {
				t.Fatalf("opponent %s assigned to more than one quarter-final", m.AwayClubID)
			}
			seenOpponents[m.AwayClubID] = true
		}
		quarterOpponents[byKey["quarter1"].AwayClubID] = true

		// Exactly one quarter-final feeds semi1 (joining the bye); the other two
		// feed semi2. Both semis feed the final.
		feedsSemi1, feedsSemi2 := 0, 0
		var byeFeeder string
		for _, k := range []string{"quarter1", "quarter2", "quarter3"} {
			m := byKey[k]
			switch {
			case m.FeedsKey == "semi1" && m.FeedsSlot == "away":
				feedsSemi1++
				byeFeeder = k
			case m.FeedsKey == "semi2":
				feedsSemi2++
			default:
				t.Fatalf("%s feeds somewhere unexpected: %+v", k, m)
			}
		}
		if feedsSemi1 != 1 || feedsSemi2 != 2 {
			t.Fatalf("expected exactly 1 quarter-final into semi1 and 2 into semi2, got %d/%d", feedsSemi1, feedsSemi2)
		}
		byeFeeders[byeFeeder] = true
		if byKey["semi1"].FeedsKey != "final" || byKey["semi1"].FeedsSlot != "home" ||
			byKey["semi2"].FeedsKey != "final" || byKey["semi2"].FeedsSlot != "away" {
			t.Fatalf("both semis should feed the final: %+v / %+v", byKey["semi1"], byKey["semi2"])
		}
		if byKey["final"].Stage != StageFinal || byKey["final"].HomeClubID != "" || byKey["final"].AwayClubID != "" {
			t.Fatalf("the final starts empty: %+v", byKey["final"])
		}
	}

	if len(quarterOpponents) < 2 {
		t.Error("quarter1's opponent should vary across draws, the pairing isn't random")
	}
	if len(byeFeeders) < 2 {
		t.Error("the quarter-final feeding the bye's semi should vary across draws, the draw isn't random")
	}
}

func TestKnockoutWinner(t *testing.T) {
	m := func(hs, as int, pen string) Match {
		x := Match{Status: MatchCompleted, HomeClubID: sp("h"), AwayClubID: sp("a"), HomeScore: ip(hs), AwayScore: ip(as)}
		if pen != "" {
			x.PenaltyWinner = sp(pen)
		}
		return x
	}
	cases := []struct {
		name string
		m    Match
		want string
		err  bool
	}{
		{"home wins", m(2, 1, ""), "h", false},
		{"away wins", m(0, 3, ""), "a", false},
		{"level, home on pens", m(1, 1, "home"), "h", false},
		{"level, away on pens", m(1, 1, "away"), "a", false},
		{"level, no pens", m(1, 1, ""), "", true},
		{"pens ignored when decisive", m(2, 0, "away"), "h", false},
		{"not played", Match{Status: MatchScheduled, HomeClubID: sp("h"), AwayClubID: sp("a")}, "", true},
	}
	for _, c := range cases {
		got, err := KnockoutWinner(c.m)
		if (err != nil) != c.err || got != c.want {
			t.Errorf("%s: got %q, %v; want %q (err=%v)", c.name, got, err, c.want, c.err)
		}
	}
}
