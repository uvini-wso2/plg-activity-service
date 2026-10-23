package handler

import (
	"sort"
	"strings"
	"time"

	"github.com/uvini-wso2/plg-activity-service/internal/apim"
	"github.com/uvini-wso2/plg-activity-service/internal/email"
	"github.com/uvini-wso2/plg-activity-service/internal/moesif"
	"github.com/uvini-wso2/plg-activity-service/internal/portal"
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
	// summary is the full activity list, returned by /activity.
	summary any
	// Short facts returned by /validate.
	organizationName, firstSeen, lastActivity string
	// portalFields are the CSM portal's onboarding fields (2026-10-23).
	portalFields portal.Fields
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

// lookbackFrom is how far back Moesif is searched. It is wider than the
// onboarding window so the user's sign-up can be found, and so follow-ups
// can see activity since the first email.
const lookbackFrom = "-30d"

// DefaultOnboardingWindow: validation, the portal fields and first emails
// look only at the first days after sign-up (team lead decision,
// 2026-10-23: what the user did in the registration / quick-start /
// onboarding sessions). Set with ONBOARDING_WINDOW_DAYS in main.go.
const DefaultOnboardingWindow = 3 * 24 * time.Hour

// AsgardeoSource reads Asgardeo activity with the Asgardeo Moesif key.
// `window` is the onboarding window after sign-up.
func AsgardeoSource(client eventsClient, window time.Duration) ProductSource {
	return ProductSource{
		emailProduct: email.ProductAsgardeo,
		load: func(companyID, userID string) (*activity, error) {
			result, err := client.Search(moesif.FilterCriteria{CompanyID: companyID, UserID: userID, From: lookbackFrom, To: "now"})
			if err != nil {
				return nil, err
			}
			hits := result.Result.Hits
			// Everything except follow-ups uses only the onboarding window.
			onboarding := moesif.HitsInOnboardingWindow(hits, window)
			summary := moesif.Normalize(onboarding)
			return &activity{
				// The owner email can be on any event, so look at all of them.
				discoveredEmail:  moesif.Normalize(hits).AccountOwnerEmail,
				organizationName: summary.OrganizationName,
				firstSeen:        summary.FirstSeen,
				lastActivity:     summary.LastActivity,
				summary: struct {
					moesif.Summary
					EventsFound int `json:"eventsFound"`
				}{summary, len(onboarding)},
				portalFields: moesif.PortalFields(onboarding),
				classify: func(ec validation.EmailClassification) validation.Result {
					return validation.Classify(ec, summary)
				},
				draft: func(since time.Time, isFollowUp bool) (email.TemplateID, email.Progress) {
					if isFollowUp {
						// Follow-ups look at ALL activity since the first email,
						// not just the onboarding window (team lead, 2026-10-23).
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
// `window` is the onboarding window after sign-up.
func APIMSource(client apimClient, window time.Duration) ProductSource {
	return ProductSource{
		emailProduct: email.ProductAPIM,
		load: func(companyID, userID string) (*activity, error) {
			result, err := client.Search(apim.FilterCriteria{CompanyID: companyID, UserID: userID, From: lookbackFrom, To: "now"})
			if err != nil {
				return nil, err
			}
			hits := result.Result.Hits
			// Everything except follow-ups uses only the onboarding window.
			onboarding := apim.HitsInOnboardingWindow(hits, window)
			summary := apim.Normalize(onboarding, len(onboarding))
			return &activity{
				discoveredEmail:  summary.FirstSeenUserEmail,
				organizationName: summary.OrganizationName,
				firstSeen:        summary.FirstSeen,
				lastActivity:     summary.LastActivity,
				summary:          summary,
				portalFields:     apim.PortalFields(onboarding),
				classify: func(ec validation.EmailClassification) validation.Result {
					return apim.Classify(ec, summary)
				},
				draft: func(since time.Time, isFollowUp bool) (email.TemplateID, email.Progress) {
					if isFollowUp {
						// Follow-ups look at ALL activity since the first email,
						// not just the onboarding window (team lead, 2026-10-23).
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
