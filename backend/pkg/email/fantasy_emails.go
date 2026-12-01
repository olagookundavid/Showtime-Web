package email

import (
	"fmt"
	"strings"
)

// FantasyLineupReminderEmailData is a manager's nudge to set/finish/publish
// their lineup before a gameweek's deadline.
type FantasyLineupReminderEmailData struct {
	ManagerName    string
	GameweekNumber int
	// Message is the same copy sent to the bell notification, reused here so
	// both channels always agree on what is wrong.
	Message     string
	PickTeamURL string
}

// FantasyLineupReminderEmailHTML mirrors TeamContractExpiryEmailHTML's shape:
// a greeting, the reminder itself, and one CTA back to Pick Team.
func FantasyLineupReminderEmailHTML(d FantasyLineupReminderEmailData) string {
	greeting := "Hi,"
	if strings.TrimSpace(d.ManagerName) != "" {
		greeting = "Hi " + esc(d.ManagerName) + ","
	}
	body := `<tr>
<td style="padding: 32px 40px 0;">
<p style="color: #334155; font-size: 16px; font-weight: 700; margin: 0 0 12px;">` + greeting + `</p>
<p style="color: #334155; font-size: 15px; line-height: 1.6; margin: 0;">` + esc(d.Message) + `</p>
</td>
</tr>
` + ctaButton(d.PickTeamURL, "Set Your Lineup")
	return emailShell("Set your fantasy lineup", "", fmt.Sprintf("Gameweek %d", d.GameweekNumber), body)
}
