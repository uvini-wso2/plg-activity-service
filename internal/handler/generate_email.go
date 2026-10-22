package handler

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/uvini-wso2/plg-activity-service/internal/email"
	"github.com/uvini-wso2/plg-activity-service/internal/moesif"
	"github.com/uvini-wso2/plg-activity-service/internal/validation"
)

// generateEmailResponse is the shared response shape for both the
// generated and skipped-generation cases, so the JSON contract stays
// consistent either way.
//
// CHANGED (2026-10-14): the single generatedEmail string is replaced by
// template + subject + body. "template" says which outreach template was
// chosen from the prospect's activity. "note" explains anything left out
// (e.g. the stage tip when no Anthropic key is configured) or why
// generation was skipped.
type generateEmailResponse struct {
	Outcome  validation.Outcome `json:"outcome"`
	Tags     []string           `json:"tags"`
	Template email.TemplateID   `json:"template,omitempty"`
	Subject  string             `json:"subject,omitempty"`
	Body     string             `json:"body,omitempty"`
	Note     string             `json:"note,omitempty"`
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

// writeGeneratedEmail renders the chosen template and writes the response.
// Shared by the Asgardeo and APIM handlers.
func writeGeneratedEmail(w http.ResponseWriter, product email.Product, templateID email.TemplateID, progress email.Progress, outcome validation.Outcome, tags []string, generator email.Generator) {
	rendered, note, err := email.Render(product, templateID, progress, generator)
	if err != nil {
		slog.Error("email rendering failed", "product", product, "template", templateID, "error", err)
		http.Error(w, `{"error":"failed to generate email"}`, http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(generateEmailResponse{
		Outcome:  outcome,
		Tags:     tags,
		Template: rendered.Template,
		Subject:  rendered.Subject,
		Body:     rendered.Body,
		Note:     note,
	}); err != nil {
		slog.Warn("writing response failed", "error", err)
	}
}

// GenerateEmail handles GET /asgardeo/generate-email?company_id=...&user_id=...&email=...
//
// UPDATED (2026-10-05): now uses the same flow as Validate(). The email is
// optional; if omitted, the account's real owner email
// (company.metadata.account_owner_email) is used. The email is then
// classified by the real classification API, replacing the old temporary
// domain/category query params.
//
// DECISION (2026-10-05): generation is skipped only for Excluded
// prospects. Eligible and Monitored prospects both get a draft.
//
// UPDATED (2026-10-14): the email now comes from a fixed template chosen
// by the prospect's onboarding progress (see email.Select). Claude only
// writes the stage tip, where the template has one.
//
// UPDATED (2026-10-15): optional first_email_date=YYYY-MM-DD. When given,
// a follow-up template is chosen instead, based on activity since that date.
func GenerateEmail(client eventsClient, classifier classificationClient, generator email.Generator) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		companyID, errMsg := validateParam("company_id", r.URL.Query().Get("company_id"))
		if errMsg != "" {
			http.Error(w, `{"error":"invalid company_id"}`, http.StatusBadRequest)
			return
		}
		userID, errMsg := validateParam("user_id", r.URL.Query().Get("user_id"))
		if errMsg != "" {
			http.Error(w, `{"error":"invalid user_id"}`, http.StatusBadRequest)
			return
		}
		if companyID == "" && userID == "" {
			http.Error(w, `{"error":"at least one of company_id or user_id query parameters is required"}`, http.StatusBadRequest)
			return
		}

		firstEmailDate, isFollowUp, errMsg := parseFirstEmailDate(r)
		if errMsg != "" {
			http.Error(w, errMsg, http.StatusBadRequest)
			return
		}

		emailAddr, errMsg := validateEmailParam(r.URL.Query().Get("email"))
		if errMsg != "" {
			http.Error(w, `{"error":"invalid email"}`, http.StatusBadRequest)
			return
		}

		criteria := moesif.FilterCriteria{
			CompanyID: companyID,
			UserID:    userID,
			From:      "-30d",
			To:        "now",
		}

		result, err := client.Search(criteria)
		if err != nil {
			slog.Error("moesif search failed", "error", err)
			http.Error(w, `{"error":"failed to fetch activity data"}`, http.StatusBadGateway)
			return
		}

		summary := moesif.Normalize(result.Result.Hits)

		if emailAddr == "" {
			emailAddr = summary.AccountOwnerEmail
		}
		if emailAddr == "" {
			http.Error(w, `{"error":"email query parameter is required (and no account owner email was found for this company)"}`, http.StatusBadRequest)
			return
		}

		classified, err := classifier.Classify(emailAddr)
		if err != nil {
			slog.Error("email classification failed", "error", err)
			http.Error(w, `{"error":"failed to classify email"}`, http.StatusBadGateway)
			return
		}

		ec := validation.EmailClassification{
			Email:    emailAddr,
			Domain:   classified.Domain,
			Category: classified.Category,
		}
		validationResult := validation.Classify(ec, summary)

		if validationResult.Outcome == validation.OutcomeExcluded {
			w.Header().Set("Content-Type", "application/json")
			if err := json.NewEncoder(w).Encode(generateEmailResponse{
				Outcome: validationResult.Outcome,
				Tags:    validationResult.Tags,
				Note:    "email generation skipped for Excluded prospects",
			}); err != nil {
				slog.Warn("writing response failed", "error", err)
			}
			return
		}

		var templateID email.TemplateID
		var progress email.Progress
		if isFollowUp {
			// Asgardeo activity since the first email = onboarding progress
			// (its data has no events after onboarding).
			since := moesif.Normalize(moesif.HitsSince(result.Result.Hits, firstEmailDate)).ProductActivity
			templateID = email.SelectFollowUp(since.ApplicationCreated || since.HasCompletedOnboarding)
			progress = email.AsgardeoProgress(since)
		} else {
			// Asgardeo has no events after onboarding, so HasActivity stays
			// false: "skipped, did something" is API Platform only.
			templateID = email.Select(email.ProductAsgardeo, email.Signals{
				Completed: summary.ProductActivity.HasCompletedOnboarding,
				Skipped:   summary.ProductActivity.OnboardingSkipped,
			})
			progress = email.AsgardeoProgress(summary.ProductActivity)
		}
		writeGeneratedEmail(w, email.ProductAsgardeo, templateID, progress, validationResult.Outcome, validationResult.Tags, generator)
	}
}
