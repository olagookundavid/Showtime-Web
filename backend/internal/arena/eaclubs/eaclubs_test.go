package eaclubs

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// SYNTHETIC sample, shaped from the community research and the integration
// brief. It tests our decoding, NOT EA's real format: replace it with a real
// saved response once the probe has run.
const sampleMatches = `[
 {"matchId":"900001","timestamp":1790000000,
  "clubs":{
   "111":{"goals":"3","goalsAgainst":"1","result":"1"},
   "222":{"goals":"1","goalsAgainst":"3","result":"2"}},
  "players":{
   "111":{"p1":{"playername":"Ada","pos":"forward","rating":"8.5","goals":"2","assists":"1","shots":"5",
                "passattempts":"20","passesmade":"17","tackleattempts":"1","tacklesmade":"1","saves":"0",
                "goalsconceded":"0","secondsPlayed":"5400","mom":"1",
                "match_event_aggregate_0":"0:2,24:17","match_event_aggregate_1":"97:10"}},
   "222":{"p9":{"playername":"Bayo","pos":"goalkeeper","rating":6.0,"goals":0,"mom":0}}}}
]`

func TestParseAndNormalize(t *testing.T) {
	ms, err := ParseMatches([]byte(sampleMatches))
	if err != nil || len(ms) != 1 {
		t.Fatalf("parse: %v (%d)", err, len(ms))
	}
	r, err := Normalize("111", ms[0])
	if err != nil {
		t.Fatal(err)
	}
	if r.EAMatchID != "900001" || r.OpponentID != "222" || r.GoalsFor != 3 || r.GoalsAgainst != 1 {
		t.Fatalf("bad result: %+v", r)
	}
	if len(r.Players) != 1 {
		t.Fatalf("players: %+v", r.Players)
	}
	p := r.Players[0]
	if p.Name != "Ada" || p.Goals != 2 || p.Rating != 8.5 || !p.MotM || p.SecondsPlayed != 5400 || p.EventAgg[1] != "97:10" {
		t.Fatalf("bad player: %+v", p)
	}
	if !r.PlayedAt.Equal(time.Unix(1790000000, 0).UTC()) {
		t.Fatalf("time: %v", r.PlayedAt)
	}
	// Numbers arrive as strings OR numbers.
	other, _ := Normalize("222", ms[0])
	if other.Players[0].Rating != 6.0 || other.Players[0].MotM {
		t.Fatalf("mixed types: %+v", other.Players[0])
	}
	if _, err := Normalize("999", ms[0]); err == nil {
		t.Fatal("a club that is not in the match must be an error")
	}
}

func TestVerify(t *testing.T) {
	ms, _ := ParseMatches([]byte(sampleMatches))
	a, _ := Normalize("111", ms[0])
	b, _ := Normalize("222", ms[0])

	if v, _ := Verify(a, &b); v != VerifiedBoth {
		t.Fatalf("want verified, got %s", v)
	}
	if v, _ := Verify(a, nil); v != SingleSource {
		t.Fatalf("want single_source, got %s", v)
	}
	b.GoalsFor = 2 // the other club recorded a different score
	if v, why := Verify(a, &b); v != Mismatch || why == "" {
		t.Fatalf("want mismatch with a reason, got %s %q", v, why)
	}
}

func TestObservedFields(t *testing.T) {
	ms, _ := ParseMatches([]byte(sampleMatches))
	m, c, p := ObservedFields(ms)
	if m["matchId"] != 1 || c["goals"] != 2 || p["playername"] != 2 || p["match_event_aggregate_0"] != 1 {
		t.Fatalf("counts: %v %v %v", m, c, p)
	}
}

func TestClientStopsOnBlock(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "Access Denied", http.StatusForbidden)
	}))
	defer srv.Close()
	c := New()
	c.BaseURL, c.MinGap = srv.URL, 0
	_, _, err := c.Matches(context.Background(), PlatformPS5, "111", MatchTypeFriendly, 10)
	var blocked *BlockedError
	if !errors.As(err, &blocked) || blocked.Status != 403 {
		t.Fatalf("want BlockedError 403, got %v", err)
	}
}

func TestClientRequestShape(t *testing.T) {
	var got string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.URL.Path + "?" + r.URL.RawQuery
		_, _ = w.Write([]byte(sampleMatches))
	}))
	defer srv.Close()
	c := New()
	c.BaseURL, c.MinGap = srv.URL, 0
	_, ms, err := c.Matches(context.Background(), PlatformPS5, "111", MatchTypeFriendly, 50)
	if err != nil || len(ms) != 1 {
		t.Fatalf("matches: %v", err)
	}
	want := "/clubs/matches?clubIds=111&matchType=friendlyMatch&maxResultCount=10&platform=common-gen5"
	if got != want {
		t.Fatalf("request:\n got  %s\n want %s", got, want)
	}
	if _, _, err := c.Matches(context.Background(), PlatformPS5, "111", "bogus", 10); err == nil {
		t.Fatal("unknown match type must be rejected")
	}
}
