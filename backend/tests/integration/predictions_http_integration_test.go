package tests_integration

// End-to-end check of the predictions HTTP surface: the real route group, real
// tokens, real role resolution, real database. It proves the wiring that the
// service-level test can't: who may call what, status codes, and that the JSON
// the frontend reads has the shape the contract promises.
//
// Skipped automatically when TEST_DB_DSN is unset.

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"pkg-common/token"
	"showtime-backend/cmd/api"
	"showtime-backend/internal/domain"
	"showtime-backend/internal/dto"
	"showtime-backend/internal/handlers"
	"showtime-backend/internal/ports"
	"showtime-backend/internal/routes"
	"showtime-backend/internal/services"
	"showtime-backend/internal/transport"

	"github.com/gin-gonic/gin"
)

type httpFx struct {
	*predFx
	engine *gin.Engine
	maker  token.Maker
}

func newHTTPFx(t *testing.T) *httpFx {
	f := newPredFx(t)
	gin.SetMode(gin.TestMode)
	maker, err := token.NewPasetoMaker("0123456789abcdef0123456789abcdef")
	if err != nil {
		t.Fatalf("token maker: %v", err)
	}
	roleSvc := services.NewRoleService(ports.NewRoleRepository(f.pool), ports.NewAuthRepository(f.pool))
	app := &api.Application{
		Handlers:    handlers.Handlers{PredictionHandler: transport.NewPredictionHandler(f.svc)},
		TokenMaker:  maker,
		RoleService: roleSvc,
	}
	r := gin.New()
	routes.SetupPredictionRoutes(r.Group("/api/v1"), app)
	return &httpFx{predFx: f, engine: r, maker: maker}
}

// do sends a request as the given user ("" = signed out) and decodes the body.
func (h *httpFx) do(user, method, path string, body any, out any) int {
	h.t.Helper()
	var rd *bytes.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	} else {
		rd = bytes.NewReader(nil)
	}
	req := httptest.NewRequest(method, "/api/v1"+path, rd)
	req.Header.Set("Content-Type", "application/json")
	if user != "" {
		tok, _, err := h.maker.CreateToken(user, time.Hour)
		if err != nil {
			h.t.Fatalf("token: %v", err)
		}
		req.Header.Set("Authorization", "Bearer "+tok)
	}
	w := httptest.NewRecorder()
	h.engine.ServeHTTP(w, req)
	if out != nil && w.Body.Len() > 0 {
		if err := json.Unmarshal(w.Body.Bytes(), out); err != nil {
			h.t.Fatalf("%s %s: response isn't the expected JSON (%v): %s", method, path, err, w.Body.String())
		}
	}
	return w.Code
}

func TestPredictionsHTTP(t *testing.T) {
	h := newHTTPFx(t)
	admin := h.staff // role "admin" — gets 'predictions' from migration 147
	fan := h.u1      // role "user"
	// A staff role that has NOT been given the predictions feature.
	noAccess := h.one(`INSERT INTO users (full_name, email, role) VALUES ('No Access', 'zzpred-noaccess@example.com', 'referee') RETURNING id::text`)

	// ── Admin gate ─────────────────────────────────────────────────────────
	if code := h.do("", "GET", "/admin/predictions/rounds", nil, nil); code != http.StatusUnauthorized {
		t.Errorf("admin list with no token: %d, want 401", code)
	}
	if code := h.do(fan, "GET", "/admin/predictions/rounds", nil, nil); code != http.StatusForbidden {
		t.Errorf("admin list as a regular fan: %d, want 403", code)
	}
	if code := h.do(noAccess, "POST", "/admin/predictions/rounds", dto.CreatePredictionRoundRequest{Name: "ZZPRED x"}, nil); code != http.StatusForbidden {
		t.Errorf("create round as staff without the feature: %d, want 403", code)
	}

	// ── Build and publish a round over HTTP ────────────────────────────────
	var round dto.PredictionAdminRound
	if code := h.do(admin, "POST", "/admin/predictions/rounds", map[string]any{"name": "ZZPRED HTTP round", "tiebreaker_match_id": h.mDone}, &round); code != http.StatusCreated {
		t.Fatalf("create round: %d", code)
	}
	if code := h.do(admin, "POST", "/admin/predictions/rounds", map[string]any{"name": ""}, nil); code != http.StatusBadRequest {
		t.Errorf("a nameless round: %d, want 400", code)
	}
	rid := round.Round.ID
	if code := h.do(admin, "POST", "/admin/predictions/rounds/"+rid+"/generate", dto.GenerateMarketsRequest{MatchIDs: []string{h.mOpen, h.mDone}}, &round); code != http.StatusOK || len(round.Matches) != 2 {
		t.Fatalf("generate: %d, %d matches", code, len(round.Matches))
	}
	if code := h.do(admin, "POST", "/admin/predictions/rounds/"+rid+"/generate", dto.GenerateMarketsRequest{MatchIDs: []string{}}, nil); code != http.StatusBadRequest {
		t.Errorf("generate with no matches: %d, want 400", code)
	}
	if code := h.do(admin, "GET", "/admin/predictions/rounds/00000000-0000-0000-0000-000000000000", nil, nil); code != http.StatusNotFound {
		t.Errorf("unknown round: %d, want 404", code)
	}
	var players []dto.PredictionPlayerOption
	if code := h.do(admin, "GET", "/admin/predictions/matches/"+h.mOpen+"/players", nil, &players); code != http.StatusOK || len(players) != 4 {
		t.Fatalf("match players: %d (%d players)", code, len(players))
	}
	if players[0].TeamSide != "HOME" || players[0].JerseyNumber != 1 || players[3].TeamSide != "AWAY" || players[3].JerseyNumber != 12 {
		t.Errorf("match players should list home then away by jersey: %+v", players)
	}
	if code := h.do(fan, "GET", "/admin/predictions/matches/"+h.mOpen+"/players", nil, nil); code != http.StatusForbidden {
		t.Errorf("match players as a regular fan: %d, want 403", code)
	}
	var settings dto.PredictionSettings
	if code := h.do(admin, "GET", "/admin/predictions/settings", nil, &settings); code != http.StatusOK || settings.Points.Winner != 3 {
		t.Errorf("settings: %d %+v", code, settings)
	}

	// A draft is a 404 to fans; after publishing it is readable signed out.
	if code := h.do("", "GET", "/predictions/rounds/"+rid, nil, nil); code != http.StatusNotFound {
		t.Errorf("draft card: %d, want 404", code)
	}
	if code := h.do(admin, "POST", "/admin/predictions/rounds/"+rid+"/publish", nil, &round); code != http.StatusOK || round.Round.Status != "OPEN" {
		t.Fatalf("publish: %d status=%s", code, round.Round.Status)
	}
	var rounds []dto.PredictionRoundSummary
	if code := h.do("", "GET", "/predictions/rounds", nil, &rounds); code != http.StatusOK || len(rounds) == 0 {
		t.Errorf("rounds list: %d (%d rounds)", code, len(rounds))
	}
	var card dto.PredictionCard
	if code := h.do("", "GET", "/predictions/rounds/"+rid, nil, &card); code != http.StatusOK {
		t.Fatalf("card signed out: %d", code)
	}
	if card.Me != nil || len(card.Matches) != 2 || card.Points.Winner != 3 || card.BonusPicks != 3 {
		t.Errorf("signed-out card wrong: me=%v matches=%d points=%+v", card.Me, len(card.Matches), card.Points)
	}
	// The raw JSON must use the snake_case keys the frontend types read.
	var raw map[string]any
	h.do("", "GET", "/predictions/rounds/"+rid, nil, &raw)
	for _, key := range []string{"round", "bonus_picks", "bankers", "matches", "points", "generated_at", "tiebreaker"} {
		if _, ok := raw[key]; !ok {
			t.Errorf("card JSON is missing %q", key)
		}
	}

	// ── Fan: sign-in required to save; limits come back as 400 ─────────────
	resDone := findMarket(t, &card, h.mDone, domain.PredMatchResult, "").ID
	totalDone := findMarket(t, &card, h.mDone, domain.PredTotalOU, "").ID
	save := dto.SaveCardRequest{Picks: []dto.SavePickRequest{
		pick(resDone, domain.Pick{Side: domain.SideHome, Band: "7-12"}, true),
		pick(totalDone, domain.Pick{Choice: domain.ChoiceUnder}, false),
	}}
	if code := h.do("", "PUT", "/predictions/rounds/"+rid+"/card", save, nil); code != http.StatusUnauthorized {
		t.Errorf("save signed out: %d, want 401", code)
	}
	var mine dto.PredictionCard
	if code := h.do(fan, "PUT", "/predictions/rounds/"+rid+"/card", save, &mine); code != http.StatusOK {
		t.Fatalf("save: %d", code)
	}
	if mine.Me == nil || mine.Me.PicksMade != 2 || mine.Me.BankerUsed != 1 {
		t.Errorf("saved card standing wrong: %+v", mine.Me)
	}
	var errBody map[string]string
	tooMany := dto.SaveCardRequest{Picks: []dto.SavePickRequest{
		pick(resDone, domain.Pick{Side: domain.SideHome}, true),
		pick(totalDone, domain.Pick{Choice: domain.ChoiceUnder}, true), // second banker
	}}
	if code := h.do(fan, "PUT", "/predictions/rounds/"+rid+"/card", tooMany, &errBody); code != http.StatusBadRequest || !strings.Contains(errBody["error"], "banker") {
		t.Errorf("two bankers: %d %v, want 400 mentioning banker", code, errBody)
	}
	if code := h.do(fan, "PUT", "/predictions/rounds/"+rid+"/card", "not a card", nil); code != http.StatusBadRequest {
		t.Errorf("garbage body: %d, want 400", code)
	}
	// A pick is private to its fan: a different fan's view of the same card has none.
	var other dto.PredictionCard
	h.do(h.u2, "GET", "/predictions/rounds/"+rid, nil, &other)
	if findMarket(t, &other, h.mDone, domain.PredMatchResult, "").Mine != nil {
		t.Error("one fan can see another fan's pick")
	}

	// ── Admin: edits blocked once picked; confirm requires a finished match ─
	if code := h.do(admin, "PUT", "/admin/predictions/markets/"+totalDone, map[string]any{"line": 41.5}, &errBody); code != http.StatusConflict {
		t.Errorf("editing a picked question: %d, want 409", code)
	}
	if code := h.do(admin, "POST", "/admin/predictions/matches/"+h.mOpen+"/confirm", map[string]any{"confirmed": true}, &errBody); code != http.StatusBadRequest {
		t.Errorf("confirming an unfinished match: %d, want 400", code)
	}
	h.exec(`UPDATE matches SET date = '2001-01-01', status = 'FINISHED', home_score = 14, away_score = 7 WHERE id = $1`, h.mDone)
	var pending []dto.PredictionMatchAdmin
	if code := h.do(admin, "GET", "/admin/predictions/matches/pending", nil, &pending); code != http.StatusOK || len(pending) != 1 || pending[0].MatchID != h.mDone {
		t.Fatalf("pending: %d %+v", code, pending)
	}
	var confirmed dto.PredictionMatchAdmin
	if code := h.do(admin, "POST", "/admin/predictions/matches/"+h.mDone+"/confirm", map[string]any{"confirmed": true}, &confirmed); code != http.StatusOK || !confirmed.Facts.Confirmed {
		t.Fatalf("confirm: %d %+v", code, confirmed.Facts)
	}

	// ── Leaderboard over HTTP ──────────────────────────────────────────────
	var lb dto.PredictionLeaderboard
	if code := h.do(fan, "GET", "/predictions/rounds/"+rid+"/leaderboard?limit=10", nil, &lb); code != http.StatusOK {
		t.Fatalf("leaderboard: %d", code)
	}
	// Winner right with banker: (3, no band: match was HOME by 7 and the pick said 7-12 → +5) x2 = 16. Total 21 < line → UNDER wins 3.
	row := boardRow(t, &lb, fan)
	if row.SettledPoints != 19 || !row.IsMe || lb.Me == nil || lb.Me.UserID != fan || lb.Scope != "round" {
		t.Errorf("fan's row = %+v (me=%v), want 19 settled points", row, lb.Me)
	}
	var season dto.PredictionLeaderboard // fresh: decoding into a used struct keeps stale fields
	if code := h.do("", "GET", "/predictions/leaderboard?eligible_only=true", nil, &season); code != http.StatusOK || season.Scope != "season" || season.Me != nil {
		t.Errorf("season board signed out: %d scope=%s me=%v", code, season.Scope, season.Me)
	}
	if code := h.do("", "GET", "/predictions/rounds/00000000-0000-0000-0000-000000000000/leaderboard", nil, nil); code != http.StatusNotFound {
		t.Errorf("leaderboard for an unknown round: %d, want 404", code)
	}
	var points dto.PredictionPointsInfo
	if code := h.do("", "GET", "/predictions/points", nil, &points); code != http.StatusOK || points.BonusPicks != 3 || points.Bankers != 1 || points.Points.FirstTD != 8 {
		t.Errorf("points info: %d %+v", code, points)
	}
}
