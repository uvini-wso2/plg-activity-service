package moesif

import "time"

// Action name values for Moesif's "action_name" field.
const (
	// CONFIRMED — observed in real Moesif responses for Asgardeo activity,
	// across Prod/Dev/Staging/Test environments (2026-09-08/15).
	ActionNameOrganizationCreated     = "organization_created"
	ActionNameOrganizationSubscribed  = "organization_subscribed"
	ActionNameUserCreated             = "user_created"
	ActionNameOnboardingStepCompleted = "Onboarding-Step-Completed"
	ActionNameOnboardingSkipped       = "Onboarding-Skipped"
	// ActionNameOnboardingCompleted marks genuine FULL completion of the
	// onboarding wizard — distinct from ApplicationCreated (which only
	// means at least one step was done). CONFIRMED real value, seen in
	// the Prod dashboard's action list (2026-09-08), not wired up until
	// now (2026-09-15).
	ActionNameOnboardingCompleted = "Onboarding-Completed"

	// CONFIRMED UNAVAILABLE for Asgardeo: authentication/login events are
	// NOT tracked for Asgardeo's own product analytics. Kept as reference
	// for another product's classification logic.
	ActionNameAuthenticationAttempt = "authentication_attempt"
	ActionNameAPICall               = "api_call"
)

// wizardPathPreview is the wizard_path value for the short "Preview the
// login experience" path, which creates nothing (a pre-built Try It app).
const wizardPathPreview = "preview"

// previewCountsAsCompleted decides whether finishing the PREVIEW path counts
// as completing onboarding. PENDING TEAM DECISION (2026-10-13): kept true so
// behaviour is unchanged until confirmed; flip to false if preview users
// should be treated as having skipped instead.
const previewCountsAsCompleted = true

// sriLankaLocation is used to format ALL output timestamps in Sri Lankan
// time, since the CS team operating this system is based in Sri Lanka
// (team decision, 2026-09-16). This is separate from the "timezone" and
// "countryName" fields below, which report the PROSPECT's own location —
// this only affects how firstSeen/lastActivity are DISPLAYED. Falls back
// to UTC if the timezone database is somehow unavailable.
var sriLankaLocation = func() *time.Location {
	loc, err := time.LoadLocation("Asia/Colombo")
	if err != nil {
		return time.UTC
	}
	return loc
}()

// timeOutputLayout: human-readable format per team decision (2026-09-16),
// e.g. "September 14, 2026 2:30 PM"
const timeOutputLayout = "January 2, 2006 3:04 PM"

// ProductActivity holds signals specific to THIS product (Asgardeo).
type ProductActivity struct {
	ApplicationCreated bool `json:"applicationCreated"`
	// HasCompletedOnboarding is true only when a genuine
	// Onboarding-Completed event occurred — the full wizard finished, not
	// just one step. Distinct from ApplicationCreated (any single step
	// done) and independent of SkippedStepNumber below (2026-09-15).
	// Whether a completed PREVIEW path counts is set by
	// previewCountsAsCompleted (2026-10-13).
	HasCompletedOnboarding bool `json:"hasCompletedOnboarding"`
	// OnboardingSkipped: NEW (2026-10-13), the Asgardeo counterpart of
	// APIM's quickStartSkipped. True if the user pressed Skip in the
	// wizard, OR completed at least one step and left without finishing
	// (team decision: "left halfway" is treated as skipped). Always false
	// when onboarding was completed.
	OnboardingSkipped bool `json:"onboardingSkipped"`
	// SkippedStepNumber / SkippedStepName still track the most recent
	// Onboarding-Skipped event, if any — used by validation logic to
	// detect "started but stopped at an identifiable point". nil means no
	// skip occurred; a real, valid step (e.g. 0) is a genuine skip.
	//
	// SkippedStepNumber: REMOVED from the public JSON response per team
	// feedback (2026-10-01) — kept internally (not json:"-") since
	// Classify() still needs the nil-vs-zero distinction to detect a
	// genuine skip. Only SkippedStepName is now exposed externally.
	SkippedStepNumber   *int   `json:"-"`
	SkippedStepName     string `json:"skippedStepName,omitempty"`
	OnboardingSetupType string `json:"onboardingSetupType,omitempty"`
}

// Summary is the normalized, per-customer signal set. Fields here stay
// consistent across all products; product-specific signals live in
// ProductActivity instead.
type Summary struct {
	OrganizationName string `json:"organizationName,omitempty"`
	// AccountOwnerEmail: NEW (2026-09-30) — used to automatically classify
	// a prospect from company_id alone, without requiring the caller to
	// supply an email. Not exposed in the public JSON response (that's
	// handled internally by the handler) — omitted here entirely.
	AccountOwnerEmail string          `json:"-"`
	FirstSeen         string          `json:"firstSeen"`
	LastActivity      string          `json:"lastActivity"`
	Timezone          string          `json:"timezone,omitempty"`
	CountryName       string          `json:"countryName,omitempty"`
	ProductActivity   ProductActivity `json:"productActivity"`
}

// Normalize aggregates a slice of raw Moesif hits (already filtered to a
// single company/user) into a Summary.
func Normalize(hits []RawHit) Summary {
	var summary Summary
	var earliest, latest time.Time
	var latestSkipTime time.Time
	var skipEventSeen, onboardingCompletedSeen bool

	for _, hit := range hits {
		src := hit.Source

		if summary.OrganizationName == "" && src.Company.Metadata.AccountName != "" {
			summary.OrganizationName = src.Company.Metadata.AccountName
		}
		if summary.AccountOwnerEmail == "" && src.Company.Metadata.AccountOwnerEmail != "" {
			summary.AccountOwnerEmail = src.Company.Metadata.AccountOwnerEmail
		}
		if summary.ProductActivity.OnboardingSetupType == "" && src.Metadata.WizardPath != "" {
			summary.ProductActivity.OnboardingSetupType = src.Metadata.WizardPath
		}

		eventTime, timeErr := parseMoesifTime(src.Request.Time)

		switch src.ActionName {
		case ActionNameOnboardingStepCompleted:
			summary.ProductActivity.ApplicationCreated = true
		case ActionNameOnboardingCompleted:
			onboardingCompletedSeen = true
		case ActionNameOnboardingSkipped:
			skipEventSeen = true
			if timeErr == nil && (latestSkipTime.IsZero() || eventTime.After(latestSkipTime)) {
				latestSkipTime = eventTime
				summary.ProductActivity.SkippedStepNumber = src.Metadata.StepNumber
				summary.ProductActivity.SkippedStepName = src.Metadata.StepName
			}
		}

		if timeErr == nil {
			if eventTime.After(latest) {
				latest = eventTime
				summary.Timezone = src.Request.GeoIP.Timezone
				summary.CountryName = src.Request.GeoIP.CountryName
			}
			if earliest.IsZero() || eventTime.Before(earliest) {
				earliest = eventTime
			}
		}
	}

	// HasCompletedOnboarding: a real Onboarding-Completed event. Unlike
	// APIM's quick start, the Asgardeo wizard can be reopened from the Home
	// page, so a completion after an earlier skip still counts as completed.
	completed := onboardingCompletedSeen
	if completed && !previewCountsAsCompleted &&
		summary.ProductActivity.OnboardingSetupType == wizardPathPreview {
		completed = false
	}
	summary.ProductActivity.HasCompletedOnboarding = completed

	// OnboardingSkipped (2026-10-13): pressed Skip, or completed at least one
	// step and did not finish. "Started" deliberately uses
	// Onboarding-Step-Completed (a real click), NOT Onboarding-Started, which
	// may fire automatically when the wizard opens (to be confirmed) and
	// would wrongly mark users who only saw the wizard as skipped.
	summary.ProductActivity.OnboardingSkipped = !completed &&
		(skipEventSeen || summary.ProductActivity.ApplicationCreated)

	if !latest.IsZero() {
		summary.LastActivity = latest.In(sriLankaLocation).Format(timeOutputLayout)
	}
	if !earliest.IsZero() {
		summary.FirstSeen = earliest.In(sriLankaLocation).Format(timeOutputLayout)
	}

	return summary
}

// parseMoesifTime parses the observed Moesif request.time format, e.g.
// "2026-09-07T02:00:58.646" — no timezone suffix, treated as UTC.
func parseMoesifTime(raw string) (time.Time, error) {
	return time.Parse("2006-01-02T15:04:05.000", raw)
}
