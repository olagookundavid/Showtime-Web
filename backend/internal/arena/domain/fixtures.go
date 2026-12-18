package domain

import (
	"errors"
	"fmt"
	"time"
)

// Lagos is West Africa Time. It has no daylight saving, so a fixed zone is exact
// and doesn't depend on the server having tz data installed.
var Lagos = time.FixedZone("WAT", 60*60)

// FixtureInput describes the league to schedule.
type FixtureInput struct {
	ClubIDs []string
	// FirstDate is the earliest the first game day may fall; it lands on the first
	// of MatchDays on or after this date.
	FirstDate time.Time
	// MatchDays are the weekdays games are played on, 0 (Sunday) to 6 (Saturday),
	// in Lagos. Any number of them.
	MatchDays []int
	// Slots are kick-off times ("20:00") used in turn within each game day.
	Slots []string
	// MatchesPerDay is how many matches are played on each game day. 0 plays a
	// whole matchweek per game day, so every club plays once.
	MatchesPerDay int
	// Legs is 1 (everyone plays everyone once) or 2 (home and away).
	Legs int
}

// Fixture is one scheduled league match.
type Fixture struct {
	Matchweek  int
	HomeClubID string
	AwayClubID string
	KickoffAt  time.Time
}

// ParseSlot reads "HH:MM".
func ParseSlot(s string) (hour, min int, err error) {
	if _, err = fmt.Sscanf(s, "%d:%d", &hour, &min); err != nil || hour < 0 || hour > 23 || min < 0 || min > 59 || len(s) != 5 {
		return 0, 0, fmt.Errorf("kick-off time %q must look like 20:00", s)
	}
	return hour, min, nil
}

// GenerateFixtures builds a round-robin with the circle method. With an odd number
// of clubs each matchweek one club rests. In a two-leg league the second half
// mirrors the first with home and away swapped, so every club plays exactly as
// many home games as away games.
func GenerateFixtures(in FixtureInput) ([]Fixture, error) {
	n := len(in.ClubIDs)
	if n < 2 {
		return nil, errors.New("a division needs at least 2 clubs to make fixtures")
	}
	if in.Legs != 1 && in.Legs != 2 {
		return nil, errors.New("legs must be 1 or 2")
	}
	if len(in.MatchDays) == 0 {
		return nil, errors.New("pick at least one match day")
	}
	days := map[int]bool{}
	for _, d := range in.MatchDays {
		if d < 0 || d > 6 {
			return nil, errors.New("match days must be between 0 (Sunday) and 6 (Saturday)")
		}
		days[d] = true
	}
	if in.MatchesPerDay < 0 {
		return nil, errors.New("matches per day can't be negative")
	}
	if len(in.Slots) == 0 {
		return nil, errors.New("add at least one kick-off time")
	}
	type hm struct{ h, m int }
	slots := make([]hm, len(in.Slots))
	for i, s := range in.Slots {
		h, m, err := ParseSlot(s)
		if err != nil {
			return nil, err
		}
		slots[i] = hm{h, m}
	}
	seen := make(map[string]bool, n)
	for _, id := range in.ClubIDs {
		if id == "" || seen[id] {
			return nil, errors.New("club list has an empty or repeated club")
		}
		seen[id] = true
	}

	// The circle method needs an even field: a nil entry is the bye.
	teams := append([]string(nil), in.ClubIDs...)
	if n%2 == 1 {
		teams = append(teams, "")
	}
	size := len(teams)
	rounds := size - 1

	type pair struct{ home, away string }
	first := make([][]pair, rounds)
	for r := 0; r < rounds; r++ {
		for i := 0; i < size/2; i++ {
			a, b := teams[i], teams[size-1-i]
			if a == "" || b == "" {
				continue
			}
			// Alternate who is at home so the fixed club and the others both
			// swing between home and away.
			if (r+i)%2 == 1 {
				a, b = b, a
			}
			first[r] = append(first[r], pair{a, b})
		}
		// Rotate everyone except teams[0].
		last := teams[size-1]
		copy(teams[2:], teams[1:size-1])
		teams[1] = last
	}

	// Flatten the rounds into one ordered list, then deal it out to game days.
	type slotted struct {
		week       int
		home, away string
	}
	var queue [][]slotted // one entry per matchweek, in play order
	week := 0
	for leg := 0; leg < in.Legs; leg++ {
		for r := 0; r < rounds; r++ {
			week++
			var round []slotted
			for _, p := range first[r] {
				home, away := p.home, p.away
				if leg == 1 {
					home, away = away, home
				}
				round = append(round, slotted{week, home, away})
			}
			queue = append(queue, round)
		}
	}
	var flat []slotted
	for _, round := range queue {
		flat = append(flat, round...)
	}

	day := in.FirstDate.In(Lagos)
	day = time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, Lagos)
	var out []Fixture
	next := 0     // next fixture in flat
	roundIdx := 0 // next round when a whole round is played per game day
	for next < len(flat) {
		for !days[int(day.Weekday())] {
			day = day.AddDate(0, 0, 1)
		}
		var today []slotted
		if in.MatchesPerDay == 0 {
			for len(today) == 0 && roundIdx < len(queue) { // a bye-only round has no matches
				today = queue[roundIdx]
				roundIdx++
			}
			next += len(today)
		} else {
			end := next + in.MatchesPerDay
			if end > len(flat) {
				end = len(flat)
			}
			today = flat[next:end]
			next = end
		}
		for i, f := range today {
			s := slots[i%len(slots)]
			out = append(out, Fixture{
				Matchweek:  f.week,
				HomeClubID: f.home,
				AwayClubID: f.away,
				KickoffAt:  time.Date(day.Year(), day.Month(), day.Day(), s.h, s.m, 0, 0, Lagos),
			})
		}
		day = day.AddDate(0, 0, 1)
	}
	return out, nil
}
