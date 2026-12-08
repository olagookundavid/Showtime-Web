package transport

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"showtime-backend/internal/dto"
	"showtime-backend/internal/services"

	"github.com/gin-gonic/gin"
)

func TestPredictionFailMapsErrors(t *testing.T) {
	gin.SetMode(gin.TestMode)
	cases := []struct {
		name   string
		err    error
		status int
		body   string // substring the response must contain
		absent string // substring it must not contain
	}{
		{"not found", fmt.Errorf("round gone: %w", services.ErrPredictionNotFound), 404, "round gone", ""},
		{"conflict", fmt.Errorf("fans already picked: %w", services.ErrPredictionConflict), 409, "fans already picked", ""},
		{"invalid", fmt.Errorf("too many bonus picks: %w", services.ErrPredictionInvalid), 400, "too many bonus picks", ""},
		{"unexpected errors are hidden", errors.New(`pq: relation "predictions" does not exist (SQLSTATE 42P01)`), 500, "Something went wrong", "SQLSTATE"},
	}
	for _, c := range cases {
		w := httptest.NewRecorder()
		ctx, _ := gin.CreateTestContext(w)
		ctx.Request = httptest.NewRequest(http.MethodGet, "/x", nil)
		predictionFail(ctx, c.err)
		if w.Code != c.status {
			t.Errorf("%s: status %d, want %d", c.name, w.Code, c.status)
		}
		if !strings.Contains(w.Body.String(), c.body) {
			t.Errorf("%s: body %q should contain %q", c.name, w.Body.String(), c.body)
		}
		if c.absent != "" && strings.Contains(w.Body.String(), c.absent) {
			t.Errorf("%s: body %q leaks %q", c.name, w.Body.String(), c.absent)
		}
		var parsed map[string]string
		if err := json.Unmarshal(w.Body.Bytes(), &parsed); err != nil || parsed["error"] == "" {
			t.Errorf("%s: body should be {\"error\": ...}, got %q", c.name, w.Body.String())
		}
	}
}

func TestSaveCardRequiresSignIn(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewPredictionHandler(nil) // never reaches the service
	w := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(w)
	ctx.Request = httptest.NewRequest(http.MethodPut, "/predictions/rounds/r1/card", strings.NewReader(`{"picks":[]}`))
	h.SaveCard(ctx)
	if w.Code != http.StatusUnauthorized {
		t.Errorf("signed-out save: status %d, want 401", w.Code)
	}
}

// The round stream must deliver a regrade event to an open page, and clean up
// its subscription when the page goes away.
func TestStreamRoundDeliversEvents(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewPredictionHandler(nil)
	r := gin.New()
	r.GET("/rounds/:id/stream", h.StreamRound)
	srv := httptest.NewServer(r)
	defer srv.Close()

	const roundID = "round-sse-test"
	resp, err := http.Get(srv.URL + "/rounds/" + roundID + "/stream")
	if err != nil {
		t.Fatal(err)
	}
	if ct := resp.Header.Get("Content-Type"); ct != "text/event-stream" {
		t.Fatalf("content type %q, want text/event-stream", ct)
	}

	// The handler subscribes after sending headers; wait until it has, then broadcast.
	got := make(chan string, 4)
	go func() {
		sc := bufio.NewScanner(resp.Body)
		for sc.Scan() {
			got <- sc.Text()
		}
		close(got)
	}()
	deadline := time.Now().Add(3 * time.Second)
	var lines []string
	for time.Now().Before(deadline) && !(contains(lines, "event: predictions_updated") && hasPrefix(lines, "data: ")) {
		services.GlobalSSEBroker.Broadcast(services.PredictionRoundChannel(roundID), "predictions_updated",
			dto.PredictionUpdatedEvent{RoundID: roundID, MatchID: "m1", UpdatedAt: time.Now()})
		select {
		case l, ok := <-got:
			if !ok {
				t.Fatal("stream closed unexpectedly")
			}
			lines = append(lines, l)
		case <-time.After(100 * time.Millisecond):
		}
	}
	if !contains(lines, "event: predictions_updated") {
		t.Fatalf("no predictions_updated event arrived, saw %v", lines)
	}
	data := ""
	for _, l := range lines {
		if strings.HasPrefix(l, "data: ") {
			data = strings.TrimPrefix(l, "data: ")
		}
	}
	var evt dto.PredictionUpdatedEvent
	if err := json.Unmarshal([]byte(data), &evt); err != nil || evt.RoundID != roundID || evt.MatchID != "m1" {
		t.Errorf("event payload wrong: %q (%v)", data, err)
	}
	resp.Body.Close()
}

func hasPrefix(lines []string, prefix string) bool {
	for _, l := range lines {
		if strings.HasPrefix(l, prefix) {
			return true
		}
	}
	return false
}

func contains(lines []string, want string) bool {
	for _, l := range lines {
		if l == want {
			return true
		}
	}
	return false
}
