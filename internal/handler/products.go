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

// ADDED (2026-10-23): one /validate, /generate-email and /activity route for
// every product (team decision: "merge it and select the product key based
// on a param"). The `product` query parameter picks a ProductSource, which
// holds that product's Moesif client and its own activity rules. Adding a
// product means adding one ProductSource here and one entry in main.go.

// Products maps a `product` query value (e.g. "apim") to its source.
type Products map[string]ProductSource

// ProductSource is everything product-specific about a request.
type ProductSource struct {
	emailProduct email.Product
	// load reads a company's activity from Moesif (see lookUpActivity).
	// fullHistory reads sign-up to today (follow-up emails); otherwise only
	// the onboarding window is read.
	load func(companyID string, fullHistory bool) (*activity, error)
}

// activity is one product's view of a prospect, built from its Moesif events.
type activity struct {
	// summary is the full activity list, returned by /activity.
	summary any
	// Short facts returned by /validate.
	organizationName, firstSeen string
	// portalFields are the CSM PLG portal's onboarding fields (2026-10-23).
	portalFields portal.Fields
	// classify applies the product's outcome rules.
	classify func(validation.EmailClassification) validation.Result
	// draft picks the email template and progress (last and next step).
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

// lookbackFrom is how far back Moesif is searched for the company's first
// event (its sign-up). Events are read oldest first, and for validation the
// search stops at the end of the onboarding window, so a long lookback
// does not mean reading more events (CHANGED from -30d, 2026-11-02, so the
// real sign-up is found for accounts older than 30 days).
const lookbackFrom = "-90d"

// windowFor is the Moesif search window: the onboarding window, or none
// (read everything up to the 1000-event cap) for a follow-up's full history.
func windowFor(window time.Duration, fullHistory bool) time.Duration {
	if fullHistory {
		return 0
	}
	return window
}

// DefaultOnboardingWindow: validation, the portal fields and first emails
// look only at the first days after sign-up (team lead decision,
// 2026-10-23). Set with ONBOARDING_WINDOW_DAYS in main.go.
const DefaultOnboardingWindow = 3 * 24 * time.Hour

// AsgardeoSource reads Asgardeo activity with the Asgardeo Moesif key.
// `window` is the onboarding window after sign-up.
func AsgardeoSource(client eventsClient, window time.Duration) ProductSource {
	return ProductSource{
		emailProduct: email.ProductAsgardeo,
		load: func(companyID string, fullHistory bool) (*activity, error) {
			result, err := client.Search(moesif.FilterCriteria{CompanyID: companyID, From: lookbackFrom, To: "now", Window: windowFor(window, fullHistory)})
			if err != nil {
				return nil, err
			}
			hits := result.Result.Hits
			// Validation, portal fields and first emails use only the
			// onboarding window.
			onboarding := moesif.HitsInOnboardingWindow(hits, window)
			summary := moesif.Normalize(onboarding)
			return &activity{
				organizationName: summary.OrganizationName,
				firstSeen:        summary.FirstSeen,
				summary: struct {
					moesif.Summary
					EventsFound int `json:"eventsFound"`
				}{summary, moesif.CountUserActions(onboarding)},
				portalFields: moesif.PortalFields(onboarding),
				classify: func(ec validation.EmailClassification) validation.Result {
					return validation.Classify(ec, summary)
				},
				draft: func(since time.Time, isFollowUp bool) (email.TemplateID, email.Progress) {
					if isFollowUp {
						// Follow-ups (mentor, 2026-10-28): the template depends on
						// whether anything happened since the first email, but the
						// next-step message uses the full history from sign-up to
						// today, so the context is complete.
						sincePA := moesif.Normalize(moesif.HitsSince(hits, since)).ProductActivity
						fullPA := moesif.Normalize(hits).ProductActivity
						return email.SelectFollowUp(sincePA.ApplicationCreated || sincePA.HasCompletedOnboarding), email.AsgardeoProgress(fullPA)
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
		load: func(companyID string, fullHistory bool) (*activity, error) {
			result, err := client.Search(apim.FilterCriteria{CompanyID: companyID, From: lookbackFrom, To: "now", Window: windowFor(window, fullHistory)})
			if err != nil {
				return nil, err
			}
			hits := result.Result.Hits
			// Validation, portal fields and first emails use only the
			// onboarding window.
			onboarding := apim.HitsInOnboardingWindow(hits, window)
			// eventsFound counts only user-triggered actions (2026-11-02).
			summary := apim.Normalize(onboarding, apim.CountUserActions(onboarding))
			return &activity{
				organizationName: summary.OrganizationName,
				firstSeen:        summary.FirstSeen,
				summary:          summary,
				portalFields:     apim.PortalFields(onboarding),
				classify: func(ec validation.EmailClassification) validation.Result {
					return apim.Classify(ec, summary)
				},
				draft: func(since time.Time, isFollowUp bool) (email.TemplateID, email.Progress) {
					if isFollowUp {
						// Follow-ups (mentor, 2026-10-28): the template depends on
						// whether anything happened since the first email, but the
						// next-step message uses the full history from sign-up to
						// today, so the context is complete.
						sinceHits := apim.HitsSince(hits, since)
						sincePA := apim.Normalize(sinceHits, len(sinceHits)).ProductActivity
						fullPA := apim.Normalize(hits, len(hits)).ProductActivity
						return email.SelectFollowUp(sincePA.HasMeaningfulActivity), email.APIMProgress(fullPA)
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
