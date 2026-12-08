package transport

import (
	"errors"
	"io"
	"log"
	"net/http"
	"strconv"
	"time"

	"showtime-backend/internal/dto"
	"showtime-backend/internal/services"

	"github.com/gin-gonic/gin"
	"pkg-common/helpers"
)

type IPredictionHandler interface {
	// Fans
	ListRounds(c *gin.Context)
	GetCard(c *gin.Context)
	SaveCard(c *gin.Context)
	RoundLeaderboard(c *gin.Context)
	SeasonLeaderboard(c *gin.Context)
	StreamRound(c *gin.Context)
	PointsInfo(c *gin.Context)

	// Admin
	AdminListRounds(c *gin.Context)
	AdminGetRound(c *gin.Context)
	AdminCreateRound(c *gin.Context)
	AdminUpdateRound(c *gin.Context)
	AdminDeleteRound(c *gin.Context)
	AdminGenerateMarkets(c *gin.Context)
	AdminCreateMarket(c *gin.Context)
	AdminUpdateMarket(c *gin.Context)
	AdminDeleteMarket(c *gin.Context)
	AdminSetMarketAnswer(c *gin.Context)
	AdminPublishRound(c *gin.Context)
	AdminCloseRound(c *gin.Context)
	AdminConfirmMatch(c *gin.Context)
	AdminVoidMatch(c *gin.Context)
	AdminPendingMatches(c *gin.Context)
	AdminEventDayMatches(c *gin.Context)
	AdminMatchPlayers(c *gin.Context)
	AdminGetSettings(c *gin.Context)
	AdminSaveSettings(c *gin.Context)
}

type PredictionHandler struct {
	service services.IPredictionService
}

func NewPredictionHandler(service services.IPredictionService) IPredictionHandler {
	return &PredictionHandler{service: service}
}

// predictionFail maps a service error to a response. Messages the service marked
// as user-facing are passed through; anything else is logged and hidden.
func predictionFail(c *gin.Context, err error) {
	switch {
	case errors.Is(err, services.ErrPredictionNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
	case errors.Is(err, services.ErrPredictionConflict):
		c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
	case errors.Is(err, services.ErrPredictionInvalid):
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	default:
		log.Printf("[ERROR] predictions %s %s: %v", c.Request.Method, c.FullPath(), err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Something went wrong. Please try again."})
	}
}

// viewerID is the signed-in user's id, or "" for a visitor (optional-auth routes).
func viewerID(c *gin.Context) string {
	if payload, err := helpers.GetTokenPayloadFromContext(c); err == nil && payload != nil {
		return payload.UserId
	}
	return ""
}

func limitParam(c *gin.Context, def int) int {
	if v, err := strconv.Atoi(c.Query("limit")); err == nil && v > 0 {
		return v
	}
	return def
}

// ── Fans ─────────────────────────────────────────────────────────────────────

func (h *PredictionHandler) ListRounds(c *gin.Context) {
	out, err := h.service.ListRounds(c.Request.Context())
	if err != nil {
		predictionFail(c, err)
		return
	}
	c.JSON(http.StatusOK, out)
}

func (h *PredictionHandler) GetCard(c *gin.Context) {
	card, err := h.service.GetCard(c.Request.Context(), c.Param("id"), viewerID(c))
	if err != nil {
		predictionFail(c, err)
		return
	}
	c.JSON(http.StatusOK, card)
}

func (h *PredictionHandler) SaveCard(c *gin.Context) {
	userID := viewerID(c)
	if userID == "" {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Sign in to make predictions."})
		return
	}
	var req dto.SaveCardRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "That card couldn't be read. Please try again."})
		return
	}
	card, err := h.service.SaveCard(c.Request.Context(), userID, c.Param("id"), req)
	if err != nil {
		predictionFail(c, err)
		return
	}
	c.JSON(http.StatusOK, card)
}

func (h *PredictionHandler) leaderboard(c *gin.Context, roundID string) {
	out, err := h.service.Leaderboard(c.Request.Context(), roundID, viewerID(c), limitParam(c, 50), c.Query("eligible_only") == "true")
	if err != nil {
		predictionFail(c, err)
		return
	}
	c.JSON(http.StatusOK, out)
}

func (h *PredictionHandler) RoundLeaderboard(c *gin.Context)  { h.leaderboard(c, c.Param("id")) }
func (h *PredictionHandler) SeasonLeaderboard(c *gin.Context) { h.leaderboard(c, "") }

func (h *PredictionHandler) PointsInfo(c *gin.Context) {
	out, err := h.service.PointsInfo(c.Request.Context())
	if err != nil {
		predictionFail(c, err)
		return
	}
	c.JSON(http.StatusOK, out)
}

// StreamRound is the SSE feed for a round: it only says "something changed",
// the page refetches the card. A keep-alive comment goes out every 25s so
// proxies don't close an idle stream (results can be hours apart).
func (h *PredictionHandler) StreamRound(c *gin.Context) {
	roundID := c.Param("id")
	if roundID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Round ID is required"})
		return
	}

	c.Writer.Header().Set("Content-Type", "text/event-stream")
	c.Writer.Header().Set("Cache-Control", "no-cache")
	c.Writer.Header().Set("Connection", "keep-alive")
	c.Writer.Header().Set("Transfer-Encoding", "chunked")
	c.Writer.Header().Set("X-Accel-Buffering", "no")
	c.Writer.Flush()

	key := services.PredictionRoundChannel(roundID)
	clientChan := services.GlobalSSEBroker.Subscribe(key)
	defer services.GlobalSSEBroker.Unsubscribe(key, clientChan)

	keepAlive := time.NewTicker(25 * time.Second)
	defer keepAlive.Stop()

	c.Stream(func(w io.Writer) bool {
		select {
		case <-c.Request.Context().Done():
			return false
		case <-keepAlive.C:
			if _, err := w.Write([]byte(": keep-alive\n\n")); err != nil {
				return false
			}
			c.Writer.Flush()
			return true
		case msg, ok := <-clientChan:
			if !ok {
				return false
			}
			if _, err := w.Write([]byte(msg)); err != nil {
				return false
			}
			c.Writer.Flush()
			return true
		}
	})
}

// ── Admin ────────────────────────────────────────────────────────────────────

func (h *PredictionHandler) AdminListRounds(c *gin.Context) {
	out, err := h.service.AdminListRounds(c.Request.Context())
	if err != nil {
		predictionFail(c, err)
		return
	}
	c.JSON(http.StatusOK, out)
}

func (h *PredictionHandler) AdminGetRound(c *gin.Context) {
	out, err := h.service.AdminGetRound(c.Request.Context(), c.Param("id"))
	if err != nil {
		predictionFail(c, err)
		return
	}
	c.JSON(http.StatusOK, out)
}

func (h *PredictionHandler) AdminCreateRound(c *gin.Context) {
	var req dto.CreatePredictionRoundRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Give the round a name."})
		return
	}
	out, err := h.service.CreateRound(c.Request.Context(), req)
	if err != nil {
		predictionFail(c, err)
		return
	}
	c.JSON(http.StatusCreated, out)
}

func (h *PredictionHandler) AdminUpdateRound(c *gin.Context) {
	var req dto.UpdatePredictionRoundRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "That request couldn't be read."})
		return
	}
	out, err := h.service.UpdateRound(c.Request.Context(), c.Param("id"), req)
	if err != nil {
		predictionFail(c, err)
		return
	}
	c.JSON(http.StatusOK, out)
}

func (h *PredictionHandler) AdminDeleteRound(c *gin.Context) {
	if err := h.service.DeleteRound(c.Request.Context(), c.Param("id")); err != nil {
		predictionFail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "Round deleted"})
}

func (h *PredictionHandler) AdminGenerateMarkets(c *gin.Context) {
	var req dto.GenerateMarketsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Choose at least one match."})
		return
	}
	out, err := h.service.GenerateMarkets(c.Request.Context(), c.Param("id"), req)
	if err != nil {
		predictionFail(c, err)
		return
	}
	c.JSON(http.StatusOK, out)
}

func (h *PredictionHandler) AdminCreateMarket(c *gin.Context) {
	var req dto.PredictionMarketRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "That request couldn't be read."})
		return
	}
	out, err := h.service.CreateMarket(c.Request.Context(), c.Param("id"), req)
	if err != nil {
		predictionFail(c, err)
		return
	}
	c.JSON(http.StatusCreated, out)
}

func (h *PredictionHandler) AdminUpdateMarket(c *gin.Context) {
	var req dto.PredictionMarketRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "That request couldn't be read."})
		return
	}
	out, err := h.service.UpdateMarket(c.Request.Context(), c.Param("id"), req)
	if err != nil {
		predictionFail(c, err)
		return
	}
	c.JSON(http.StatusOK, out)
}

func (h *PredictionHandler) AdminSetMarketAnswer(c *gin.Context) {
	var req dto.SetMarketAnswerRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "That request couldn't be read."})
		return
	}
	out, err := h.service.SetMarketAnswer(c.Request.Context(), c.Param("id"), req.Answer)
	if err != nil {
		predictionFail(c, err)
		return
	}
	c.JSON(http.StatusOK, out)
}

func (h *PredictionHandler) AdminDeleteMarket(c *gin.Context) {
	out, err := h.service.DeleteMarket(c.Request.Context(), c.Param("id"))
	if err != nil {
		predictionFail(c, err)
		return
	}
	c.JSON(http.StatusOK, out)
}

func (h *PredictionHandler) AdminPublishRound(c *gin.Context) {
	out, err := h.service.PublishRound(c.Request.Context(), c.Param("id"))
	if err != nil {
		predictionFail(c, err)
		return
	}
	c.JSON(http.StatusOK, out)
}

func (h *PredictionHandler) AdminCloseRound(c *gin.Context) {
	out, err := h.service.CloseRound(c.Request.Context(), c.Param("id"))
	if err != nil {
		predictionFail(c, err)
		return
	}
	c.JSON(http.StatusOK, out)
}

func (h *PredictionHandler) AdminConfirmMatch(c *gin.Context) {
	var req dto.ConfirmResultsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "That request couldn't be read."})
		return
	}
	out, err := h.service.ConfirmMatch(c.Request.Context(), c.Param("id"), viewerID(c), req.Confirmed)
	if err != nil {
		predictionFail(c, err)
		return
	}
	c.JSON(http.StatusOK, out)
}

func (h *PredictionHandler) AdminVoidMatch(c *gin.Context) {
	var req dto.VoidMatchRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "That request couldn't be read."})
		return
	}
	out, err := h.service.VoidMatch(c.Request.Context(), c.Param("id"), req.Voided, req.Reason)
	if err != nil {
		predictionFail(c, err)
		return
	}
	c.JSON(http.StatusOK, out)
}

func (h *PredictionHandler) AdminPendingMatches(c *gin.Context) {
	out, err := h.service.PendingMatches(c.Request.Context())
	if err != nil {
		predictionFail(c, err)
		return
	}
	c.JSON(http.StatusOK, out)
}

func (h *PredictionHandler) AdminEventDayMatches(c *gin.Context) {
	out, err := h.service.EventDayMatches(c.Request.Context(), c.Param("id"))
	if err != nil {
		predictionFail(c, err)
		return
	}
	c.JSON(http.StatusOK, out)
}

func (h *PredictionHandler) AdminMatchPlayers(c *gin.Context) {
	out, err := h.service.MatchPlayers(c.Request.Context(), c.Param("id"))
	if err != nil {
		predictionFail(c, err)
		return
	}
	c.JSON(http.StatusOK, out)
}

func (h *PredictionHandler) AdminGetSettings(c *gin.Context) {
	out, err := h.service.GetSettings(c.Request.Context())
	if err != nil {
		predictionFail(c, err)
		return
	}
	c.JSON(http.StatusOK, out)
}

func (h *PredictionHandler) AdminSaveSettings(c *gin.Context) {
	var req dto.PredictionSettings
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "That request couldn't be read."})
		return
	}
	out, err := h.service.SaveSettings(c.Request.Context(), req)
	if err != nil {
		predictionFail(c, err)
		return
	}
	c.JSON(http.StatusOK, out)
}
