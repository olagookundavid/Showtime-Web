package domain

import (
	"errors"
	"sort"
	"time"
)

// MatchSlot is one place in the weekly calendar where a match can be played: a
// weekday (0 = Sunday ... 6 = Saturday) and a kick-off time ("20:00"), in Lagos
// time. A season lists as many as the organiser likes. The same day and time may
// be listed twice, which puts two matches on at once.
type MatchSlot struct {
	Day  int    `json:"day"`
	Time string `json:"time"`
}

// SortSlots returns the slots in week order (Sunday first, earliest time first).
// Slots that are equal keep their order.
func SortSlots(slots []MatchSlot) []MatchSlot {
	out := append([]MatchSlot(nil), slots...)
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Day != out[j].Day {
			return out[i].Day < out[j].Day
		}
		return out[i].Time < out[j].Time
	})
	return out
}

// CheckSlots reports whether every slot has a real weekday and a valid time, and
// that there is at least one.
func CheckSlots(slots []MatchSlot) error {
	if len(slots) == 0 {
		return errors.New("add at least one kick-off slot")
	}
	for _, s := range slots {
		if s.Day < 0 || s.Day > 6 {
			return errors.New("slot days must be between 0 (Sunday) and 6 (Saturday)")
		}
		if _, _, err := ParseSlot(s.Time); err != nil {
			return err
		}
	}
	return nil
}

// DealKickoffs gives n matches a kick-off each, one per slot, in order. The first
// goes in the first slot on or after the start of the day `from` (Lagos), and the
// calendar repeats week after week for as long as it takes, so every match has
// its own slot until the weekly list runs out and then the next week begins.
func DealKickoffs(slots []MatchSlot, from time.Time, n int) ([]time.Time, error) {
	clock, err := newSlotClock(slots, from)
	if err != nil {
		return nil, err
	}
	out := make([]time.Time, n)
	for i := range out {
		out[i] = clock.next()
	}
	return out, nil
}

// slotClock walks the weekly calendar one kick-off at a time, from the start of
// a day (Lagos) onwards, repeating the week for as long as it is asked.
type slotClock struct {
	byDay map[time.Weekday][]MatchSlot
	day   time.Time // midnight (Lagos) of the day being dealt
	idx   int       // the next of that day's slots
}

func newSlotClock(slots []MatchSlot, from time.Time) (*slotClock, error) {
	if err := CheckSlots(slots); err != nil {
		return nil, err
	}
	byDay := map[time.Weekday][]MatchSlot{}
	for _, s := range SortSlots(slots) {
		byDay[time.Weekday(s.Day)] = append(byDay[time.Weekday(s.Day)], s)
	}
	f := from.In(Lagos)
	return &slotClock{byDay: byDay, day: time.Date(f.Year(), f.Month(), f.Day(), 0, 0, 0, 0, Lagos)}, nil
}

// next returns the next kick-off. CheckSlots guarantees at least one slot a
// week, so it always finds one within seven days.
func (c *slotClock) next() time.Time {
	for c.idx >= len(c.byDay[c.day.Weekday()]) {
		c.day = c.day.AddDate(0, 0, 1)
		c.idx = 0
	}
	s := c.byDay[c.day.Weekday()][c.idx]
	c.idx++
	h, m, _ := ParseSlot(s.Time)
	return time.Date(c.day.Year(), c.day.Month(), c.day.Day(), h, m, 0, 0, Lagos)
}
