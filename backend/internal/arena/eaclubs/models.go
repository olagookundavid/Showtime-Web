// Package eaclubs is a client for EA's undocumented Pro Clubs match-history
// feed (https://proclubs.ea.com/api/fc). It is a proof of concept: nothing in
// Arena depends on it yet.
//
// The feed is not documented or guaranteed by EA, so this package:
//   - keeps the raw JSON of everything it fetches,
//   - decodes loosely (numbers often arrive as strings, fields come and go),
//   - never lets competition logic touch EA's response shapes: callers use
//     Normalize and get plain Go values.
//
// The field names below come from community research and the integration
// brief, not from EA. They are UNVERIFIED for FC 26 until the probe has run
// against real clubs; cmd/eaprobe prints which fields actually appear.
package eaclubs

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Num decodes a JSON number or a numeric string ("3") into a float64. Empty
// strings and null decode to 0.
type Num float64

func (n *Num) UnmarshalJSON(b []byte) error {
	s := strings.TrimSpace(string(b))
	if s == "null" {
		*n = 0
		return nil
	}
	s = strings.TrimSpace(strings.Trim(s, `"`))
	if s == "" {
		*n = 0
		return nil
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return fmt.Errorf("not a number: %q", s)
	}
	*n = Num(f)
	return nil
}

// Int rounds to the nearest whole number.
func (n Num) Int() int { return int(math.Round(float64(n))) }

// Str decodes a JSON string, number or bool into its text form. EA sends ids
// and codes as either strings or numbers depending on the field.
type Str string

func (s *Str) UnmarshalJSON(b []byte) error {
	t := bytes.TrimSpace(b)
	if string(t) == "null" {
		*s = ""
		return nil
	}
	if len(t) > 0 && t[0] == '"' {
		var v string
		if err := json.Unmarshal(t, &v); err != nil {
			return err
		}
		*s = Str(v)
		return nil
	}
	*s = Str(t)
	return nil
}

func (s Str) String() string { return string(s) }

// Flag decodes true/false, 1/0 and "1"/"0".
type Flag bool

func (f *Flag) UnmarshalJSON(b []byte) error {
	switch strings.ToLower(strings.Trim(strings.TrimSpace(string(b)), `"`)) {
	case "1", "true":
		*f = true
	default:
		*f = false
	}
	return nil
}

// Match is one entry of the /clubs/matches response.
type Match struct {
	MatchID   Str `json:"matchId"`
	Timestamp Num `json:"timestamp"` // unix seconds; NOT an exact kick-off time
	// Clubs and Players are keyed by EA club id. Players are then keyed by
	// EA player id.
	Clubs   map[string]ClubSide              `json:"clubs"`
	Players map[string]map[string]PlayerLine `json:"players"`
	// Raw is the untouched JSON of this match.
	Raw json.RawMessage `json:"-"`
}

// ClubSide is one club's side of a match.
type ClubSide struct {
	Goals        Num `json:"goals"`
	GoalsAgainst Num `json:"goalsAgainst"`
	Result       Str `json:"result"`
}

// PlayerLine is one player's statistics in a match.
type PlayerLine struct {
	Name          Str  `json:"playername"`
	Pos           Str  `json:"pos"`
	Rating        Num  `json:"rating"`
	Goals         Num  `json:"goals"`
	Assists       Num  `json:"assists"`
	Shots         Num  `json:"shots"`
	PassAttempts  Num  `json:"passattempts"`
	PassesMade    Num  `json:"passesmade"`
	TackleAttempt Num  `json:"tackleattempts"`
	TacklesMade   Num  `json:"tacklesmade"`
	Saves         Num  `json:"saves"`
	GoalsConceded Num  `json:"goalsconceded"`
	SecondsPlayed Num  `json:"secondsPlayed"`
	MotM          Flag `json:"mom"`

	// Encoded event counters ("event_id:count,..."). Kept as sent; decoding is
	// a separate step because the id mapping is unverified for FC 26.
	EventAgg0 Str `json:"match_event_aggregate_0"`
	EventAgg1 Str `json:"match_event_aggregate_1"`
	EventAgg2 Str `json:"match_event_aggregate_2"`
	EventAgg3 Str `json:"match_event_aggregate_3"`
}

// ParseMatches decodes a /clubs/matches body. It accepts a JSON array of
// matches or a single object, and keeps each match's raw JSON.
func ParseMatches(body []byte) ([]Match, error) {
	body = bytes.TrimSpace(body)
	if len(body) == 0 {
		return nil, fmt.Errorf("empty response")
	}
	var items []json.RawMessage
	if body[0] == '[' {
		if err := json.Unmarshal(body, &items); err != nil {
			return nil, fmt.Errorf("decode match list: %w", err)
		}
	} else {
		items = []json.RawMessage{body}
	}
	out := make([]Match, 0, len(items))
	for i, raw := range items {
		var m Match
		if err := json.Unmarshal(raw, &m); err != nil {
			return nil, fmt.Errorf("decode match %d: %w", i, err)
		}
		m.Raw = append(json.RawMessage(nil), raw...)
		out = append(out, m)
	}
	return out, nil
}
