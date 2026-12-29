package domain

import (
	"fmt"
	"testing"
	"time"
)

func ids(n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = fmt.Sprintf("c%02d", i)
	}
	return out
}

func input(n, legs int) FixtureInput {
	return FixtureInput{
		ClubIDs:   ids(n),
		FirstDate: time.Date(2026, 10, 12, 9, 0, 0, 0, Lagos), // a Monday
		Slots:     []MatchSlot{{0, "20:00"}, {0, "20:30"}},
		Legs:      legs,
	}
}

func TestGenerateFixturesDoubleRoundRobin(t *testing.T) {
	for _, n := range []int{2, 3, 4, 5, 8, 9} {
		fx, err := GenerateFixtures(input(n, 2))
		if err != nil {
			t.Fatalf("n=%d: %v", n, err)
		}

		// Every ordered pair (home, away) appears exactly once.
		pairs := map[string]int{}
		home := map[string]int{}
		away := map[string]int{}
		perWeek := map[int]map[string]int{}
		for _, f := range fx {
			if f.HomeClubID == f.AwayClubID {
				t.Fatalf("n=%d: club plays itself", n)
			}
			pairs[f.HomeClubID+">"+f.AwayClubID]++
			home[f.HomeClubID]++
			away[f.AwayClubID]++
			if perWeek[f.Matchweek] == nil {
				perWeek[f.Matchweek] = map[string]int{}
			}
			perWeek[f.Matchweek][f.HomeClubID]++
			perWeek[f.Matchweek][f.AwayClubID]++
		}
		if want := n * (n - 1); len(fx) != want {
			t.Errorf("n=%d: %d fixtures, want %d", n, len(fx), want)
		}
		for p, c := range pairs {
			if c != 1 {
				t.Errorf("n=%d: pairing %s appears %d times", n, p, c)
			}
		}
		for _, id := range ids(n) {
			if home[id] != n-1 || away[id] != n-1 {
				t.Errorf("n=%d: %s has %d home and %d away, want %d each", n, id, home[id], away[id], n-1)
			}
		}
		// No club plays twice in a matchweek.
		for w, m := range perWeek {
			for id, c := range m {
				if c > 1 {
					t.Errorf("n=%d week %d: %s plays %d times", n, w, id, c)
				}
			}
		}
		// Week count: n-1 per leg for even n, n per leg for odd n.
		weeks := n - 1
		if n%2 == 1 {
			weeks = n
		}
		if got := len(perWeek); got != weeks*2 {
			t.Errorf("n=%d: %d matchweeks, want %d", n, got, weeks*2)
		}
	}
}

func TestGenerateFixturesSingleLeg(t *testing.T) {
	fx, err := GenerateFixtures(input(6, 1))
	if err != nil {
		t.Fatal(err)
	}
	if len(fx) != 15 {
		t.Errorf("%d fixtures, want 15", len(fx))
	}
	meet := map[string]int{}
	for _, f := range fx {
		a, b := f.HomeClubID, f.AwayClubID
		if a > b {
			a, b = b, a
		}
		meet[a+b]++
	}
	for k, c := range meet {
		if c != 1 {
			t.Errorf("%s meet %d times", k, c)
		}
	}
}

func TestGenerateFixturesDatesAndSlots(t *testing.T) {
	fx, err := GenerateFixtures(input(4, 2))
	if err != nil {
		t.Fatal(err)
	}
	// First Sunday on or after Mon 12 Oct 2026 is 18 Oct; weeks are 7 days apart.
	first := fx[0].KickoffAt.In(Lagos)
	if first.Weekday() != time.Sunday || first.Day() != 18 || first.Month() != time.October {
		t.Errorf("first match at %v, want Sunday 18 Oct", first)
	}
	if first.Hour() != 20 || first.Minute() != 0 {
		t.Errorf("first slot %02d:%02d, want 20:00", first.Hour(), first.Minute())
	}
	second := fx[1].KickoffAt.In(Lagos)
	if second.Hour() != 20 || second.Minute() != 30 || fx[1].Matchweek != 1 {
		t.Errorf("second match should be 20:30 in the same matchweek, got %v (week %d)", second, fx[1].Matchweek)
	}
	last := fx[len(fx)-1]
	if last.Matchweek != 6 {
		t.Errorf("last matchweek %d, want 6", last.Matchweek)
	}
	if got := last.KickoffAt.In(Lagos); got.Day() != 18+7*5-31 || got.Month() != time.November {
		t.Errorf("week 6 should be 22 Nov, got %v", got)
	}
}

func TestGenerateFixturesErrors(t *testing.T) {
	cases := map[string]func(*FixtureInput){
		"one club":    func(i *FixtureInput) { i.ClubIDs = []string{"a"} },
		"duplicate":   func(i *FixtureInput) { i.ClubIDs = []string{"a", "a"} },
		"bad legs":    func(i *FixtureInput) { i.Legs = 3 },
		"bad day":     func(i *FixtureInput) { i.Slots = []MatchSlot{{7, "20:00"}} },
		"no slots":    func(i *FixtureInput) { i.Slots = nil },
		"bad slot":    func(i *FixtureInput) { i.Slots = []MatchSlot{{0, "8pm"}} },
		"bad minutes": func(i *FixtureInput) { i.Slots = []MatchSlot{{0, "20:75"}} },
	}
	for name, mutate := range cases {
		in := input(4, 2)
		mutate(&in)
		if _, err := GenerateFixtures(in); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
}

// Every match gets its own slot, whatever the weekly calendar looks like: three
// slots on three days, a day with many kick-offs, or the same time listed twice.
func TestGenerateFixturesDealsOneMatchPerSlot(t *testing.T) {
	in := input(6, 1) // 15 matches
	in.Slots = []MatchSlot{{4, "21:00"}, {2, "19:00"}, {2, "19:30"}, {2, "20:00"}, {2, "20:00"}}
	fx, err := GenerateFixtures(in)
	if err != nil {
		t.Fatal(err)
	}
	if len(fx) != 15 {
		t.Fatalf("%d fixtures, want 15", len(fx))
	}
	// Week order is Tue 19:00, 19:30, 20:00, 20:00, then Thu 21:00; then next week.
	want := []string{"Tue 13 19:00", "Tue 13 19:30", "Tue 13 20:00", "Tue 13 20:00", "Thu 15 21:00", "Tue 20 19:00"}
	for i, w := range want {
		if got := fx[i].KickoffAt.In(Lagos).Format("Mon 2 15:04"); got != w {
			t.Errorf("match %d at %q, want %q", i, got, w)
		}
	}
	// Nothing repeats a (day, time) except where the organiser listed it twice.
	perSlot := map[string]int{}
	for _, f := range fx {
		perSlot[f.KickoffAt.Format(time.RFC3339)]++
	}
	for k, c := range perSlot {
		if c > 2 || (c == 2 && k[11:16] != "20:00") {
			t.Errorf("%d matches at %s", c, k)
		}
	}
}

// As many slots as you like in one week: a long list never reuses a time within
// the week, and more matches than the list holds roll into the next week.
func TestGenerateFixturesAnyNumberOfSlots(t *testing.T) {
	in := input(10, 2) // 90 matches
	var slots []MatchSlot
	for d := 0; d < 7; d++ {
		for _, tm := range []string{"17:00", "18:00", "19:00", "20:00", "21:00"} {
			slots = append(slots, MatchSlot{d, tm})
		}
	}
	in.Slots = slots // 35 a week
	fx, err := GenerateFixtures(in)
	if err != nil {
		t.Fatal(err)
	}
	if len(fx) != 90 {
		t.Fatalf("%d fixtures, want 90", len(fx))
	}
	seen := map[string]bool{}
	for _, f := range fx {
		k := f.KickoffAt.Format(time.RFC3339)
		if seen[k] {
			t.Fatalf("two matches at %s", k)
		}
		seen[k] = true
	}
	last := fx[len(fx)-1].KickoffAt.In(Lagos)
	if first := fx[0].KickoffAt.In(Lagos); last.Sub(first) < 14*24*time.Hour || last.Sub(first) > 21*24*time.Hour {
		t.Errorf("90 matches at 35 a week should span 3 weeks, got %v to %v", first, last)
	}
}

// Four matches can kick off at once, but four clubs only make two matches. The
// next matchweek must not start in the spare slots while its clubs are still
// playing: it waits for the next Sunday, and the spare slots stay empty.
func TestGenerateFixturesSameTimeSlotsDontDoubleBook(t *testing.T) {
	in := input(4, 2) // 12 matches, 2 a matchweek
	in.Slots = []MatchSlot{{0, "20:00"}, {0, "20:00"}, {0, "20:00"}, {0, "20:00"}}
	fx, err := GenerateFixtures(in)
	if err != nil {
		t.Fatal(err)
	}
	if len(fx) != 12 {
		t.Fatalf("%d fixtures, want 12", len(fx))
	}
	perDay := map[string]int{}
	for _, f := range fx {
		perDay[f.KickoffAt.In(Lagos).Format("Mon 2 Jan 15:04")]++
	}
	want := []string{"Sun 18 Oct 20:00", "Sun 25 Oct 20:00", "Sun 1 Nov 20:00", "Sun 8 Nov 20:00", "Sun 15 Nov 20:00", "Sun 22 Nov 20:00"}
	if len(perDay) != len(want) {
		t.Errorf("matches fall on %v, want two on each of %v", perDay, want)
	}
	for _, d := range want {
		if perDay[d] != 2 {
			t.Errorf("%d matches on %s, want 2", perDay[d], d)
		}
	}
}

// Whatever the calendar, no club is ever booked into two matches at the same
// moment, the list stays in kick-off order, and each club plays its matchweeks
// in order.
func TestGenerateFixturesNeverDoubleBooksAClub(t *testing.T) {
	layouts := map[string][]MatchSlot{
		"default":           {{0, "20:00"}, {0, "20:30"}},
		"one time, 4 times": {{0, "20:00"}, {0, "20:00"}, {0, "20:00"}, {0, "20:00"}},
		"pairs of times":    {{0, "20:00"}, {0, "20:00"}, {0, "21:00"}, {0, "21:00"}},
		"busy weekend":      {{5, "19:00"}, {5, "19:00"}, {5, "19:00"}, {6, "18:00"}, {6, "18:00"}, {6, "20:00"}},
		"one slot a week":   {{3, "21:00"}},
	}
	for name, slots := range layouts {
		for _, n := range []int{2, 3, 4, 5, 6, 7, 8, 10} {
			for _, legs := range []int{1, 2} {
				in := input(n, legs)
				in.Slots = slots
				fx, err := GenerateFixtures(in)
				if err != nil {
					t.Fatalf("%s n=%d legs=%d: %v", name, n, legs, err)
				}
				if want := n * (n - 1) / 2 * legs; len(fx) != want {
					t.Errorf("%s n=%d legs=%d: %d fixtures, want %d", name, n, legs, len(fx), want)
				}
				booked := map[string]bool{}
				last := map[string]Fixture{}
				for i, f := range fx {
					if i > 0 && f.KickoffAt.Before(fx[i-1].KickoffAt) {
						t.Errorf("%s n=%d legs=%d: match %d kicks off before match %d", name, n, legs, i, i-1)
					}
					for _, c := range []string{f.HomeClubID, f.AwayClubID} {
						at := c + " at " + f.KickoffAt.Format(time.RFC3339)
						if booked[at] {
							t.Errorf("%s n=%d legs=%d: %s twice", name, n, legs, at)
						}
						booked[at] = true
						if p, ok := last[c]; ok && (f.Matchweek <= p.Matchweek || !f.KickoffAt.After(p.KickoffAt)) {
							t.Errorf("%s n=%d legs=%d: %s plays matchweek %d at %v after matchweek %d at %v", name, n, legs, c, f.Matchweek, f.KickoffAt, p.Matchweek, p.KickoffAt)
						}
						last[c] = f
					}
				}
			}
		}
	}
}

func TestDealKickoffsStartsOnTheFirstSlotOnOrAfter(t *testing.T) {
	slots := []MatchSlot{{1, "22:00"}, {3, "09:30"}}
	// Tue 13 Oct: the next slot is Wed 14 09:30, then Mon 19 22:00.
	got, err := DealKickoffs(slots, time.Date(2026, 10, 13, 23, 0, 0, 0, Lagos), 3)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"Wed 14 09:30", "Mon 19 22:00", "Wed 21 09:30"}
	for i, w := range want {
		if g := got[i].In(Lagos).Format("Mon 2 15:04"); g != w {
			t.Errorf("slot %d: %q, want %q", i, g, w)
		}
	}
	if _, err := DealKickoffs(nil, time.Now(), 1); err == nil {
		t.Error("no slots should be an error")
	}
}
