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
	// FirstDate is the earliest the first match may be played; it lands in the
	// first slot on or after this date.
	FirstDate time.Time
	// Slots are the weekly kick-off slots (a weekday and a time each). Matches are
	// dealt into them in order, one per slot, week after week, skipping any slot
	// that would put a club in two matches at the same time.
	Slots []MatchSlot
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
	if err := CheckSlots(in.Slots); err != nil {
		return nil, err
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

	// Flatten the rounds into one ordered list, then deal it out to the slots.
	type slotted struct {
		week       int
		home, away string
	}
	var flat []slotted
	week := 0
	for leg := 0; leg < in.Legs; leg++ {
		for r := 0; r < rounds; r++ {
			week++
			for _, p := range first[r] {
				home, away := p.home, p.away
				if leg == 1 {
					home, away = away, home
				}
				flat = append(flat, slotted{week, home, away})
			}
		}
	}
	// A club can't play two matches at once. When the organiser lists the same
	// time more than once, the next slot can kick off at the very moment one of
	// the two clubs is already playing (the end of one matchweek meeting the start
	// of the next). That match moves on to the first later slot that's free for
	// both, and the matches after it follow on from there. The skipped slot stays
	// empty, so the list stays in kick-off order and every club plays its
	// matchweeks in order.
	clock, err := newSlotClock(in.Slots, in.FirstDate)
	if err != nil {
		return nil, err
	}
	lastKickoff := make(map[string]time.Time, n)
	out := make([]Fixture, len(flat))
	for i, f := range flat {
		ko := clock.next()
		for !ko.After(lastKickoff[f.home]) || !ko.After(lastKickoff[f.away]) {
			ko = clock.next()
		}
		lastKickoff[f.home], lastKickoff[f.away] = ko, ko
		out[i] = Fixture{Matchweek: f.week, HomeClubID: f.home, AwayClubID: f.away, KickoffAt: ko}
	}
	return out, nil
}
