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
	if err := CheckSlots(slots); err != nil {
		return nil, err
	}
	sorted := SortSlots(slots)
	byDay := map[int][]MatchSlot{}
	for _, s := range sorted {
		byDay[s.Day] = append(byDay[s.Day], s)
	}
	f := from.In(Lagos)
	day := time.Date(f.Year(), f.Month(), f.Day(), 0, 0, 0, 0, Lagos)
	out := make([]time.Time, 0, n)
	for len(out) < n {
		for _, s := range byDay[int(day.Weekday())] {
			if len(out) == n {
				break
			}
			h, m, _ := ParseSlot(s.Time)
			out = append(out, time.Date(day.Year(), day.Month(), day.Day(), h, m, 0, 0, Lagos))
		}
		day = day.AddDate(0, 0, 1)
	}
	return out, nil
}
