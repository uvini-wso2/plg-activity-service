package apim

import "time"

// Action name values for APIM's "action_name" field — CONFIRMED real
// values, expanded per team decisions (2026-09-22, 2026-09-24).
const (
	ActionNameLandingSignInSucceeded    = "Landing-SignIn-Succeeded"
	ActionNameQuickStartSkipped         = "QuickStart-Skipped"
	ActionNameQuickStartSelectedProduct = "QuickStart-Selected-Product"
	ActionNameComponentCreatedStart     = "Component-Created-Start"
	ActionNameComponentCreatedEnd       = "Component-Created-End"
	ActionNameQuickStartAttemptedSource = "QuickStart-Attempted-Source"
	ActionNameQuickStartSelectedSource  = "QuickStart-Selected-Source"
	ActionNameGatewayActivated          = "Gateway-Activated"
	ActionNameComponentDeployed         = "Component-Deployed"
	ActionNameComponentTested           = "Component-Tested"
	ActionNameComponentPromoted         = "Component-Promoted"
	ActionNameComponentGeneratedKey     = "Component-Generated-Key"

	// ActionNameAPIInvoked: CONFIRMED real (seen on the apimsaas company,
	// 2026-09-21). Now wired in per team decision (2026-09-24) — used to
	// redefine the meaningful-activity threshold, counting ONLY these
	// events instead of raw eventsFound.
	ActionNameAPIInvoked = "API-Invoked"

	// Confirmed real, but explicitly NOT tracked per team decision
	// (2026-09-22) — kept as reference only:
	//   ActionNameLandingSignUpSucceeded = "Landing-SignUp-Succeeded"
	//   ActionNamePortalViewedHome        = "Portal-Viewed-Home"
	//   ActionNameHomePageVisit           = "home-page-visit"
	//   ActionNameProjectCreatedStart     = "Project-Created-Start"
	//   ActionNameLandingSignInViewed     = "Landing-SignIn-Viewed"
	//   ActionNameLandingSignInFailed     = "Landing-SignIn-Failed"
	//   ActionNameLandingViewedPage       = "Landing-Viewed-Page"
)

// locationQuickStart is the metadata.location value on events fired inside
// the quick start. CONFIRMED in the 2026-10-13 signup exploration: the same
// events fired from the console carry "project-grid", "component-form" or
// no location at all.
const locationQuickStart = "QS"

// quickStartCompletionEvents: ALL of these must be seen with
// location == "QS" for the quick start to count as completed (agreed with
// the team, 2026-10-13). Kept as one list so the rule is a one-line change.
var quickStartCompletionEvents = []string{
	ActionNameComponentCreatedEnd,
	ActionNameComponentDeployed,
	ActionNameComponentTested,
}

var sriLankaLocation = func() *time.Location {
	loc, err := time.LoadLocation("Asia/Colombo")
	if err != nil {
		return time.UTC
	}
	return loc
}()

const timeOutputLayout = "January 2, 2006 3:04 PM"

// ProductActivity holds signals specific to APIM.
type ProductActivity struct {
	QuickStartCompleted bool `json:"quickStartCompleted"`
	// QuickStartSkipped: NEW (2026-10-13). True if the user pressed Skip, OR
	// started the quick start and left without completing it (team decision:
	// "left halfway" is treated as skipped).
	QuickStartSkipped bool `json:"quickStartSkipped"`

	QuickStartSelectedProduct bool   `json:"quickStartSelectedProduct"`
	DeploymentModel           string `json:"deploymentModel,omitempty"`
	// Context: NEW (2026-09-24) — a separate metadata value on
	// QuickStart-Selected-Product, alongside DeploymentModel.
	Context string `json:"context,omitempty"`

	APICreated bool `json:"apiCreated"`

	AttemptedSourceMethod string `json:"attemptedSourceMethod,omitempty"`
	SelectedSource        string `json:"selectedSource,omitempty"`

	GatewayActivated      bool `json:"gatewayActivated"`
	ComponentDeployed     bool `json:"componentDeployed"`
	ComponentTested       bool `json:"componentTested"`
	ComponentPromoted     bool `json:"componentPromoted"`
	ComponentKeyGenerated bool `json:"componentKeyGenerated"`

	// SelfHostedAPIInvokedCount: RENAMED (2026-09-28) — confirmed with the
	// team that API-Invoked only represents SELF-HOSTED API calls, not
	// all API invocations regardless of deployment model. The old name
	// (apiInvokedCount) implied broader coverage than it actually has.
	SelfHostedAPIInvokedCount int  `json:"selfHostedApiInvokedCount"`
	HasMeaningfulActivity     bool `json:"hasMeaningfulActivity"`
}

// Summary: IsWSO2User REMOVED (2026-09-24) — APIM now uses the same
// domain-based WSO2 check as every other product (see
// internal/validation.IsWSO2Domain), not its own direct signal.
type Summary struct {
	OrganizationName string `json:"organizationName,omitempty"`
	// FirstSeenUserEmail: APIM has no dedicated "account owner" field like
	// Asgardeo's account_owner_email (confirmed 2026-09-30 — checked the
	// real company record directly). Per team decision, company_id-only
	// lookups use the email tied to this company's chronologically
	// EARLIEST recorded event instead. Not exposed in the public JSON
	// response.
	FirstSeenUserEmail string          `json:"-"`
	FirstSeen          string          `json:"firstSeen"`
	LastActivity       string          `json:"lastActivity"`
	Timezone           string          `json:"timezone,omitempty"`
	CountryName        string          `json:"countryName,omitempty"`
	ProductActivity    ProductActivity `json:"productActivity"`
	EventsFound        int             `json:"eventsFound"`
}

// meaningfulActivityThreshold is no longer used for HasMeaningfulActivity
// (redefined 2026-09-29 — see Normalize()) but kept here as it may still
// be a useful reference threshold if selfHostedApiInvokedCount is used for
// something else later.
const meaningfulActivityThreshold = 400

// Normalize aggregates raw APIM hits (already filtered to a single
// company/user) into a Summary.
func Normalize(hits []RawHit, total int) Summary {
	var summary Summary
	var earliest, latest time.Time
	var quickStartSkipEvent, componentCreatedStart, componentCreatedEnd bool
	var selfHostedAPIInvokedCount int
	var quickStartProgressSeen bool
	// quickStartEventsSeen records which completion events were seen
	// INSIDE the quick start (location == "QS").
	quickStartEventsSeen := map[string]bool{}

	for _, hit := range hits {
		src := hit.Source

		if isQuickStartProgressAction(src.ActionName) {
			quickStartProgressSeen = true
		}
		if src.Metadata.Location == locationQuickStart {
			quickStartEventsSeen[src.ActionName] = true
		}

		if summary.OrganizationName == "" && src.Company.Metadata.Name != "" {
			summary.OrganizationName = src.Company.Metadata.Name
		}

		switch src.ActionName {
		case ActionNameQuickStartSkipped:
			quickStartSkipEvent = true
		case ActionNameQuickStartSelectedProduct:
			summary.ProductActivity.QuickStartSelectedProduct = true
			if src.Metadata.DeploymentModel != "" {
				summary.ProductActivity.DeploymentModel = src.Metadata.DeploymentModel
			}
			if src.Metadata.Context != "" {
				summary.ProductActivity.Context = src.Metadata.Context
			}
		case ActionNameComponentCreatedStart:
			componentCreatedStart = true
		case ActionNameComponentCreatedEnd:
			componentCreatedEnd = true
		case ActionNameQuickStartAttemptedSource:
			summary.ProductActivity.AttemptedSourceMethod = src.Metadata.Method
		case ActionNameQuickStartSelectedSource:
			summary.ProductActivity.SelectedSource = src.Metadata.Source
		case ActionNameGatewayActivated:
			summary.ProductActivity.GatewayActivated = true
		case ActionNameComponentDeployed:
			summary.ProductActivity.ComponentDeployed = true
		case ActionNameComponentTested:
			summary.ProductActivity.ComponentTested = true
		case ActionNameComponentPromoted:
			summary.ProductActivity.ComponentPromoted = true
		case ActionNameComponentGeneratedKey:
			summary.ProductActivity.ComponentKeyGenerated = true
		case ActionNameAPIInvoked:
			selfHostedAPIInvokedCount++
		}

		eventTime, timeErr := parseAPIMTime(src.Request.Time)
		if timeErr == nil {
			if eventTime.After(latest) {
				latest = eventTime
				summary.Timezone = src.Request.GeoIP.Timezone
				summary.CountryName = src.Request.GeoIP.CountryName
			}
			if earliest.IsZero() || eventTime.Before(earliest) {
				earliest = eventTime
				if src.User.Email != "" {
					summary.FirstSeenUserEmail = src.User.Email
				}
			}
		}
	}

	// QuickStartCompleted: REDEFINED (2026-10-13) after the signup
	// exploration showed the 2026-10-05 rule ("any progress and no skip")
	// marked users who LEFT HALFWAY as completed. There is no dedicated
	// "quick start completed" event (Finish only sends a page view), so
	// completion is inferred: every event in quickStartCompletionEvents
	// must be seen with location == "QS", and there must be no skip event.
	completed := !quickStartSkipEvent
	for _, action := range quickStartCompletionEvents {
		if !quickStartEventsSeen[action] {
			completed = false
			break
		}
	}
	summary.ProductActivity.QuickStartCompleted = completed

	// QuickStartSkipped: NEW (2026-10-13). Team decision: a user who started
	// the quick start but left before completing it is treated as skipped,
	// the same as pressing Skip. "Started" = any real quick-start progress
	// event (see isQuickStartProgressAction).
	summary.ProductActivity.QuickStartSkipped = quickStartSkipEvent ||
		(quickStartProgressSeen && !completed)

	summary.ProductActivity.APICreated = componentCreatedStart && componentCreatedEnd

	if !latest.IsZero() {
		summary.LastActivity = latest.In(sriLankaLocation).Format(timeOutputLayout)
	}
	if !earliest.IsZero() {
		summary.FirstSeen = earliest.In(sriLankaLocation).Format(timeOutputLayout)
	}

	summary.EventsFound = total
	summary.ProductActivity.SelfHostedAPIInvokedCount = selfHostedAPIInvokedCount

	// HasMeaningfulActivity: REDEFINED (2026-09-29) — confirmed with the
	// team that selfHostedApiInvokedCount should NOT be used for this,
	// since 100% of real accounts checked use SaaS deployment (which
	// structurally can never produce self-hosted API calls).
	//
	// Any one of the real lifecycle signals below counts. NOTE (2026-10-13):
	// the signup exploration showed Gateway-Activated fires automatically
	// when the quick start's deploy page loads (counts all "0"). The team
	// decided to keep it in this check anyway, so a user who left at that
	// step reads as having meaningful activity.
	summary.ProductActivity.HasMeaningfulActivity = summary.ProductActivity.APICreated ||
		summary.ProductActivity.GatewayActivated ||
		summary.ProductActivity.ComponentDeployed ||
		summary.ProductActivity.ComponentTested ||
		summary.ProductActivity.ComponentPromoted ||
		summary.ProductActivity.ComponentKeyGenerated

	return summary
}

func parseAPIMTime(raw string) (time.Time, error) {
	return time.Parse("2006-01-02T15:04:05.000", raw)
}

// Quick-start progress events that are not tracked as their own fields.
// The team confirmed (2026-10-05) that QuickStart-Validated-Source adds
// little beyond showing the user progressed, so validationSource and
// validationOutcome were dropped rather than fixed.
const (
	ActionNameQuickStartValidatedSource = "QuickStart-Validated-Source"
	ActionNameQuickStartSelectedGateway = "QuickStart-Selected-Gateway"
)

// isQuickStartProgressAction reports whether an action is real forward
// progress through the quick-start flow — i.e. the user STARTED it. Used
// for QuickStartSkipped (started but not completed). Sign-ins and page
// views don't count, and neither does QuickStart-Skipped, which is handled
// separately.
func isQuickStartProgressAction(name string) bool {
	switch name {
	case ActionNameQuickStartSelectedProduct,
		ActionNameQuickStartAttemptedSource,
		ActionNameQuickStartSelectedSource,
		ActionNameQuickStartValidatedSource,
		ActionNameQuickStartSelectedGateway:
		return true
	}
	return false
}
