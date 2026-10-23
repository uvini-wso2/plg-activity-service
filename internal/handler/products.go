package handler

import (
	"sort"
	"strings"
	"time"

	"github.com/uvini-wso2/plg-activity-service/internal/apim"
	"github.com/uvini-wso2/plg-activity-service/internal/email"
	"github.com/uvini-wso2/plg-activity-service/internal/moesif"
	"github.com/uvini-wso2/plg-activity-service/internal/validation"
)

// ADDED (2026-10-23): one /validate and one /generate-email route for every
// product (team decision: "merge it and select the product key based on a
// param"). The `product` query parameter picks a ProductSource, which holds
// that product's Moesif client and its own activity rules. Adding a product
// means adding one ProductSource here and one entry in main.go.

// Products maps a `product` query value (e.g. "apim") to its source.
type Products map[string]ProductSource

// ProductSource is everything product-specific about a request.
type ProductSource struct {
	emailProduct email.Product
	// load reads the prospect's last 30 days of activity from Moesif.
	load func(companyID, userID string) (*activity, error)
}

// activity is one product's view of a prospect, built from its Moesif events.
type activity struct {
	// discoveredEmail is used when the caller gives no email: the account
	// owner for Asgardeo, the earliest-seen user for API Platform.
	discoveredEmail string
	// summary is returned as "activity" in the validate response.
	summary any
	// classify applies the product's outcome rules.
	classify func(validation.EmailClassification) validation.Result
	// draft picks the email template and progress (last and next step).
	// For a follow-up, only activity at or after `since` counts.
	draft func(since time.Time, isFollowUp bool) (email.TemplateID, email.Progress)
}

// names lists the accepted `product` values, for error messages.
func (p Products) names() string {
	names := make([]string, 0, len(p))
	for name := range p {
		names = append(names, name)
	}
	sort.Strings(names)
	return strings.Join(names, ", ")
}

// lookbackFrom is the fixed Moesif window: the service targets new sign-ups.
const lookbackFrom = "-30d"

// AsgardeoSource reads Asgardeo activity with the Asgardeo Moesif key.
func AsgardeoSource(client eventsClient) ProductSource {
	return ProductSource{
		emailProduct: email.ProductAsgardeo,
		load: func(companyID, userID string) (*activity, error) {
			result, err := client.Search(moesif.FilterCriteria{CompanyID: companyID, UserID: userID, From: lookbackFrom, To: "now"})
			if err != nil {
				return nil, err
			}
			hits := result.Result.Hits
			summary := moesif.Normalize(hits)
			return &activity{
				discoveredEmail: summary.AccountOwnerEmail,
				summary: struct {
					moesif.Summary
					EventsFound int `json:"eventsFound"`
				}{summary, result.Result.Total},
				classify: func(ec validation.EmailClassification) validation.Result {
					return validation.Classify(ec, summary)
				},
				draft: func(since time.Time, isFollowUp bool) (email.TemplateID, email.Progress) {
					if isFollowUp {
						// Asgardeo activity since the first email = onboarding
						// progress (its data has no events after onboarding).
						pa := moesif.Normalize(moesif.HitsSince(hits, since)).ProductActivity
						return email.SelectFollowUp(pa.ApplicationCreated || pa.HasCompletedOnboarding), email.AsgardeoProgress(pa)
					}
					// HasActivity stays false: "skipped, did something" is API
					// Platform only (Asgardeo has no events after onboarding).
					pa := summary.ProductActivity
					return email.Select(email.ProductAsgardeo, email.Signals{
						Completed: pa.HasCompletedOnboarding,
						Skipped:   pa.OnboardingSkipped,
					}), email.AsgardeoProgress(pa)
				},
			}, nil
		},
	}
}

// APIMSource reads API Platform activity with the API Platform Moesif key.
func APIMSource(client apimClient) ProductSource {
	return ProductSource{
		emailProduct: email.ProductAPIM,
		load: func(companyID, userID string) (*activity, error) {
			result, err := client.Search(apim.FilterCriteria{CompanyID: companyID, UserID: userID, From: lookbackFrom, To: "now"})
			if err != nil {
				return nil, err
			}
			hits := result.Result.Hits
			summary := apim.Normalize(hits, result.Result.Total)
			return &activity{
				discoveredEmail: summary.FirstSeenUserEmail,
				summary:         summary,
				classify: func(ec validation.EmailClassification) validation.Result {
					return apim.Classify(ec, summary)
				},
				draft: func(since time.Time, isFollowUp bool) (email.TemplateID, email.Progress) {
					if isFollowUp {
						sinceHits := apim.HitsSince(hits, since)
						pa := apim.Normalize(sinceHits, len(sinceHits)).ProductActivity
						return email.SelectFollowUp(pa.HasMeaningfulActivity), email.APIMProgress(pa)
					}
					pa := summary.ProductActivity
					return email.Select(email.ProductAPIM, email.Signals{
						Completed:   pa.QuickStartCompleted,
						Skipped:     pa.QuickStartSkipped,
						HasActivity: pa.HasMeaningfulActivity,
					}), email.APIMProgress(pa)
				},
			}, nil
		},
	}
}
