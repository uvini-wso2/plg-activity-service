package handler

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"

	"github.com/uvini-wso2/plg-activity-service/internal/email"
	"github.com/uvini-wso2/plg-activity-service/internal/moesif"
	"github.com/uvini-wso2/plg-activity-service/internal/validation"
)

// generateEmailResponse is the shared response shape for both the
// successful and skipped-generation cases, so the JSON contract stays
// consistent either way (GeneratedEmail/Note use omitempty so only the
// relevant one appears).
type generateEmailResponse struct {
	Outcome        validation.Outcome `json:"outcome"`
	Tags           []string           `json:"tags"`
	GeneratedEmail string             `json:"generatedEmail,omitempty"`
	Note           string             `json:"note,omitempty"`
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

		emailAddr := strings.TrimSpace(r.URL.Query().Get("email"))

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

		w.Header().Set("Content-Type", "application/json")

		if validationResult.Outcome == validation.OutcomeExcluded {
			json.NewEncoder(w).Encode(generateEmailResponse{
				Outcome: validationResult.Outcome,
				Tags:    validationResult.Tags,
				Note:    "email generation skipped for Excluded prospects",
			})
			return
		}

		prompt := email.Prompt{
			OrganizationName: summary.OrganizationName,
			Outcome:          string(validationResult.Outcome),
			Tags:             validationResult.Tags,
			ActivitySummary:  email.SummarizeActivity(summary),
			EmailTemplate:    email.DefaultTemplate,
		}

		generated, err := generator.Generate(prompt)
		if err != nil {
			slog.Error("email generation failed", "error", err)
			http.Error(w, `{"error":"failed to generate email"}`, http.StatusBadGateway)
			return
		}

		json.NewEncoder(w).Encode(generateEmailResponse{
			Outcome:        validationResult.Outcome,
			Tags:           validationResult.Tags,
			GeneratedEmail: generated,
		})
	}
}
