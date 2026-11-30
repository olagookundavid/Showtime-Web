package transport

import (
	"showtime-backend/internal/arena/service"

	"github.com/gin-gonic/gin"
)

// ---- players and managers: report a result ------------------------------------

// MyResults lists the signed-in user's club's matches that still need a result.
func (h *Handler) MyResults(c *gin.Context) {
	uid, ok := userID(c)
	if !ok {
		return
	}
	v, err := h.svc.ReportOverview(c.Request.Context(), uid)
	reply(c, v, err)
}

// MyReportForm opens the report screen for one match.
func (h *Handler) MyReportForm(c *gin.Context) {
	uid, ok := userID(c)
	if !ok {
		return
	}
	v, err := h.svc.ReportForm(c.Request.Context(), uid, c.Param("matchId"))
	reply(c, v, err)
}

// SubmitMyReport sends in (or replaces) the club's report for a match.
func (h *Handler) SubmitMyReport(c *gin.Context) {
	uid, ok := userID(c)
	if !ok {
		return
	}
	var in service.ReportInput
	if !bind(c, &in) {
		return
	}
	v, err := h.svc.SubmitReport(c.Request.Context(), uid, c.Param("matchId"), in)
	reply(c, v, err)
}

// WithdrawMyReport takes the club's pending report back.
func (h *Handler) WithdrawMyReport(c *gin.Context) {
	uid, ok := userID(c)
	if !ok {
		return
	}
	err := h.svc.WithdrawReport(c.Request.Context(), uid, c.Param("id"))
	reply(c, gin.H{"ok": true}, err)
}

// ---- organisers: confirm or turn down reports -----------------------------------

func (h *Handler) AdminReports(c *gin.Context) {
	v, err := h.svc.AdminReports(c.Request.Context())
	reply(c, v, err)
}

func (h *Handler) AdminAcceptReport(c *gin.Context) {
	uid, ok := userID(c)
	if !ok {
		return
	}
	v, err := h.svc.AcceptReport(c.Request.Context(), uid, c.Param("id"))
	reply(c, v, err)
}

func (h *Handler) AdminRejectReport(c *gin.Context) {
	uid, ok := userID(c)
	if !ok {
		return
	}
	var in struct {
		Reason string `json:"reason"`
	}
	if !bind(c, &in) {
		return
	}
	v, err := h.svc.RejectReport(c.Request.Context(), uid, c.Param("id"), in.Reason)
	reply(c, v, err)
}
