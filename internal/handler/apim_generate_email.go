package handler

import (
	"encoding/json"
	"log/slog"
	"net/http"

	"github.com/uvini-wso2/plg-activity-service/internal/apim"
	"github.com/uvini-wso2/plg-activity-service/internal/email"
	"github.com/uvini-wso2/plg-activity-service/internal/validation"
)

// APIMGenerateEmail handles GET /apim/generate-email?company_id=...&user_id=...&email=...
//
// UPDATED (2026-10-05): same flow as APIMValidate(). The email is
// optional; if omitted, the earliest-seen user's email is used (APIM has no
// account-owner field). The email is classified by the real classification
// API, replacing the old temporary domain/category query params.
//
// UPDATED (2026-10-14): the email now comes from a fixed template chosen
// by the prospect's quick-start progress and activity (see email.Select).
// Claude only writes the stage tip, where the template has one.
//
// UPDATED (2026-10-15): optional first_email_date=YYYY-MM-DD. When given,
// a follow-up template is chosen instead, based on activity since that date.
func APIMGenerateEmail(client apimClient, classifier classificationClient, generator email.Generator) http.HandlerFunc {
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

		criteria := apim.FilterCriteria{
			CompanyID: companyID,
			UserID:    userID,
			From:      "-30d",
			To:        "now",
		}

		result, err := client.Search(criteria)
		if err != nil {
			slog.Error("apim moesif search failed", "error", err)
			http.Error(w, `{"error":"failed to fetch activity data"}`, http.StatusBadGateway)
			return
		}

		summary := apim.Normalize(result.Result.Hits, result.Result.Total)

		if emailAddr == "" {
			emailAddr = summary.FirstSeenUserEmail
		}
		if emailAddr == "" {
			http.Error(w, `{"error":"email query parameter is required (no user email was found for this company)"}`, http.StatusBadRequest)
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
		validationResult := apim.Classify(ec, summary)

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

		pa := summary.ProductActivity
		var templateID email.TemplateID
		var progress email.Progress
		if isFollowUp {
			sinceHits := apim.HitsSince(result.Result.Hits, firstEmailDate)
			since := apim.Normalize(sinceHits, len(sinceHits)).ProductActivity
			templateID = email.SelectFollowUp(since.HasMeaningfulActivity)
			progress = email.APIMProgress(since)
		} else {
			templateID = email.Select(email.ProductAPIM, email.Signals{
				Completed:   pa.QuickStartCompleted,
				Skipped:     pa.QuickStartSkipped,
				HasActivity: pa.HasMeaningfulActivity,
			})
			progress = email.APIMProgress(pa)
		}
		writeGeneratedEmail(w, email.ProductAPIM, templateID, progress, validationResult.Outcome, validationResult.Tags, generator)
	}
}
