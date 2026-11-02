package handler

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/uvini-wso2/plg-activity-service/internal/email"
	"github.com/uvini-wso2/plg-activity-service/internal/validation"
)

// generateEmailResponse is the /generate-email response, the same shape
// whether a draft was generated or skipped. "template" names the chosen
// outreach template in plain words; "note" explains anything left out (e.g.
// the next-step message written without Claude) or why no draft was
// generated.
//
// REMOVED (2026-11-02, mentor decisions): outcome and tags (validated by
// /validate) and product (the caller already sent it).
type generateEmailResponse struct {
	EmailClassification string `json:"emailClassification"`
	Template            string `json:"template,omitempty"`
	Subject             string `json:"subject,omitempty"`
	Body                string `json:"body,omitempty"`
	Note                string `json:"note,omitempty"`
}

// templateName is the plain-words name of an outreach template, returned
// as "template" instead of its internal ID (2026-11-02).
func templateName(id email.TemplateID) string {
	switch id {
	case email.TemplateCompleted:
		return "Setup completed"
	case email.TemplateSkippedDidSomething:
		return "Skipped setup, built later"
	case email.TemplateSkippedDidNothing:
		return "Skipped setup, no activity"
	case email.TemplateDidNothing:
		return "No activity"
	case email.TemplateFollowUpDidSomething:
		return "Follow-up, new activity"
	case email.TemplateFollowUpDidNothing:
		return "Follow-up, no new activity"
	}
	return string(id)
}

// firstEmailDateLocation: first_email_date is a calendar date as the CS team in
// Sri Lanka sees it, so the day starts at midnight Sri Lankan time.
var firstEmailDateLocation = func() *time.Location {
	loc, err := time.LoadLocation("Asia/Colombo")
	if err != nil {
		return time.UTC
	}
	return loc
}()

// parseFirstEmailDate reads the optional first_email_date query parameter
// (YYYY-MM-DD), ADDED 2026-10-15. When present, the request is for a
// FOLLOW-UP email and activity is checked from that date onwards. Returns
// an error message for an invalid or future date.
func parseFirstEmailDate(r *http.Request) (since time.Time, isFollowUp bool, errMsg string) {
	raw := strings.TrimSpace(r.URL.Query().Get("first_email_date"))
	if raw == "" {
		return time.Time{}, false, ""
	}
	date, err := time.ParseInLocation("2006-01-02", raw, firstEmailDateLocation)
	if err != nil {
		return time.Time{}, false, `{"error":"invalid first_email_date, expected YYYY-MM-DD"}`
	}
	if date.After(time.Now()) {
		return time.Time{}, false, `{"error":"first_email_date cannot be in the future"}`
	}
	return date.UTC(), true, ""
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(v); err != nil {
		slog.Warn("writing response failed", "error", err)
	}
}

// GenerateEmail handles GET /generate-email?product=asgardeo|apim&company_id=...&email=...&first_email_date=...
//
// Milestone 03 (an extra output): runs milestones 01 and 02 first, then
// drafts an email. No draft for Excluded prospects; Eligible and Monitored
// both get one. The template is chosen from the prospect's progress, and
// Claude only words the stage tip. With first_email_date, a follow-up
// template is chosen from activity since that date.
//
// MERGED (2026-10-23): replaces /asgardeo/generate-email and
// /apim/generate-email.
func GenerateEmail(products Products, classifier classificationClient, generator email.Generator) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		req, ok := parseProspectRequest(w, r, products)
		if !ok {
			return
		}
		since, isFollowUp, errMsg := parseFirstEmailDate(r)
		if errMsg != "" {
			http.Error(w, errMsg, http.StatusBadRequest)
			return
		}

		// A follow-up's next-step message uses the full history from sign-up
		// to today; a first email only needs the onboarding window.
		req.fullHistory = isFollowUp
		a, ok := assessProspect(w, req, classifier)
		if !ok {
			return
		}
		if a.result.Outcome == validation.OutcomeExcluded {
			writeJSON(w, generateEmailResponse{
				EmailClassification: validation.PortalCategoryLabel(a.category),
				Note:                "email generation skipped for Excluded prospects",
			})
			return
		}

		templateID, progress := a.act.draft(since, isFollowUp)
		rendered, note, err := email.Render(req.source.emailProduct, templateID, progress, generator)
		if err != nil {
			slog.Error("email rendering failed", "product", req.productName, "template", templateID, "error", err)
			http.Error(w, `{"error":"failed to generate email"}`, http.StatusInternalServerError)
			return
		}
		writeJSON(w, generateEmailResponse{
			EmailClassification: validation.PortalCategoryLabel(a.category),
			Template:            templateName(rendered.Template),
			Subject:             rendered.Subject,
			Body:                rendered.Body,
			Note:                note,
		})
	}
}
