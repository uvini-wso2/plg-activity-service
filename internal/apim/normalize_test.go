package apim

import "testing"

func TestNormalize_BasicFields(t *testing.T) {
	hits := []RawHit{
		{
			Source: RawSource{
				CompanyID:  "company_789",
				ActionName: ActionNameLandingSignInSucceeded,
				Request: RawRequest{
					Time:  "2026-09-14T08:30:00.000",
					GeoIP: RawGeoIP{Timezone: "Asia/Colombo", CountryName: "Sri Lanka"},
				},
				Company: RawCompany{Metadata: RawCompanyMetadata{Name: "shopwaveorg"}},
			},
		},
	}

	summary := Normalize(hits, 3)

	if summary.OrganizationName != "shopwaveorg" {
		t.Errorf("expected OrganizationName = shopwaveorg, got %q", summary.OrganizationName)
	}
	if summary.EventsFound != 3 {
		t.Errorf("expected EventsFound = 3 (the real Moesif total, not len(hits)), got %d", summary.EventsFound)
	}
	// 08:30 UTC -> 2:00 PM Sri Lanka time.
	if summary.LastActivity != "September 14, 2026 2:00 PM" {
		t.Errorf("expected LastActivity = September 14, 2026 2:00 PM, got %q", summary.LastActivity)
	}
}

// TestNormalize_MeaningfulActivity_NoLongerBasedOnSelfHosted confirms the
// 2026-09-29 redefinition: a huge SelfHostedAPIInvokedCount alone does NOT
// make HasMeaningfulActivity true anymore — confirmed with the team that
// self-hosted usage should be excluded from this decision entirely, since
// 100% of real accounts checked use SaaS deployment.
func TestNormalize_MeaningfulActivity_NoLongerBasedOnSelfHosted(t *testing.T) {
	var hits []RawHit
	for i := 0; i < 400; i++ {
		hits = append(hits, RawHit{Source: RawSource{ActionName: ActionNameAPIInvoked, Request: RawRequest{Time: "2026-09-14T08:30:00.000"}}})
	}

	summary := Normalize(hits, 400)

	if summary.ProductActivity.SelfHostedAPIInvokedCount != 400 {
		t.Errorf("expected SelfHostedAPIInvokedCount = 400, got %d", summary.ProductActivity.SelfHostedAPIInvokedCount)
	}
	if summary.ProductActivity.HasMeaningfulActivity {
		t.Error("expected HasMeaningfulActivity = false — a high self-hosted count alone should NOT trigger this anymore")
	}
}

// TestNormalize_MeaningfulActivity_RealLifecycleSignal confirms the new
// basis: any one of the other confirmed real lifecycle signals now
// triggers HasMeaningfulActivity.
func TestNormalize_MeaningfulActivity_RealLifecycleSignal(t *testing.T) {
	hits := []RawHit{
		{Source: RawSource{ActionName: ActionNameGatewayActivated, Request: RawRequest{Time: "2026-09-14T08:30:00.000"}}},
	}

	summary := Normalize(hits, 1)

	if !summary.ProductActivity.HasMeaningfulActivity {
		t.Error("expected HasMeaningfulActivity = true when GatewayActivated is true")
	}
}

func TestNormalize_MeaningfulActivity_BelowThreshold(t *testing.T) {
	var hits []RawHit
	for i := 0; i < 399; i++ {
		hits = append(hits, RawHit{Source: RawSource{ActionName: ActionNameAPIInvoked, Request: RawRequest{Time: "2026-09-14T08:30:00.000"}}})
	}

	summary := Normalize(hits, 399)

	if summary.ProductActivity.HasMeaningfulActivity {
		t.Error("expected HasMeaningfulActivity = false at 399 API-Invoked events (below threshold)")
	}
}

// TestNormalize_MeaningfulActivity_IgnoresNoise confirms the whole point
// of the redefinition (2026-09-24): a huge raw eventsFound total does NOT
// trigger HasMeaningfulActivity if none of those events are actually
// API-Invoked — directly addressing the confirmed duplicate/bot-traffic
// noise found in raw counts.
func TestNormalize_MeaningfulActivity_IgnoresNoise(t *testing.T) {
	hits := []RawHit{
		{Source: RawSource{ActionName: ActionNameLandingSignInSucceeded, Request: RawRequest{Time: "2026-09-14T08:30:00.000"}}},
	}

	summary := Normalize(hits, 5000) // huge raw total, but zero real API-Invoked events

	if summary.ProductActivity.SelfHostedAPIInvokedCount != 0 {
		t.Errorf("expected SelfHostedAPIInvokedCount = 0, got %d", summary.ProductActivity.SelfHostedAPIInvokedCount)
	}
	if summary.ProductActivity.HasMeaningfulActivity {
		t.Error("expected HasMeaningfulActivity = false despite a huge eventsFound total, since none were real API-Invoked events")
	}
}

func TestNormalize_NoOrganizationName(t *testing.T) {
	hits := []RawHit{
		{
			Source: RawSource{
				CompanyID:  "company_789",
				ActionName: ActionNameLandingSignInSucceeded,
				Request:    RawRequest{Time: "2026-09-14T08:30:00.000"},
			},
		},
	}

	summary := Normalize(hits, 1)

	if summary.OrganizationName != "" {
		t.Errorf("expected OrganizationName = \"\" (no event carried it), got %q", summary.OrganizationName)
	}
}

func TestNormalize_NoEvents(t *testing.T) {
	summary := Normalize([]RawHit{}, 0)

	if summary.FirstSeen != "" || summary.LastActivity != "" {
		t.Error("expected empty FirstSeen/LastActivity when there are no events at all")
	}
	if summary.EventsFound != 0 {
		t.Errorf("expected EventsFound = 0, got %d", summary.EventsFound)
	}
}

func TestNormalize_QuickStartSelectedProduct(t *testing.T) {
	hits := []RawHit{
		{
			Source: RawSource{
				CompanyID:  "company_789",
				ActionName: ActionNameQuickStartSelectedProduct,
				Request:    RawRequest{Time: "2026-09-14T08:30:00.000"},
				Metadata:   RawMetadata{DeploymentModel: "saas", Context: "trial"},
			},
		},
	}

	summary := Normalize(hits, 1)

	if !summary.ProductActivity.QuickStartSelectedProduct {
		t.Error("expected ProductActivity.QuickStartSelectedProduct = true")
	}
	if summary.ProductActivity.DeploymentModel != "saas" {
		t.Errorf("expected DeploymentModel = saas, got %q", summary.ProductActivity.DeploymentModel)
	}
	if summary.ProductActivity.Context != "trial" {
		t.Errorf("expected Context = trial, got %q", summary.ProductActivity.Context)
	}
}

func TestNormalize_QuickStartCompleted_WithSkip(t *testing.T) {
	hits := []RawHit{
		{Source: RawSource{ActionName: ActionNameQuickStartSkipped, Request: RawRequest{Time: "2026-09-14T08:30:00.000"}}},
	}

	summary := Normalize(hits, 1)

	if summary.ProductActivity.QuickStartCompleted {
		t.Error("expected QuickStartCompleted = false when a skip event is present")
	}
}

func TestNormalize_APICreated_BothEventsPresent(t *testing.T) {
	hits := []RawHit{
		{Source: RawSource{ActionName: ActionNameComponentCreatedStart, Request: RawRequest{Time: "2026-09-14T08:30:00.000"}}},
		{Source: RawSource{ActionName: ActionNameComponentCreatedEnd, Request: RawRequest{Time: "2026-09-14T08:31:00.000"}}},
	}

	summary := Normalize(hits, 2)

	if !summary.ProductActivity.APICreated {
		t.Error("expected APICreated = true when BOTH start and end events are present")
	}
}

func TestNormalize_APICreated_OnlyStartPresent(t *testing.T) {
	hits := []RawHit{
		{Source: RawSource{ActionName: ActionNameComponentCreatedStart, Request: RawRequest{Time: "2026-09-14T08:30:00.000"}}},
	}

	summary := Normalize(hits, 1)

	if summary.ProductActivity.APICreated {
		t.Error("expected APICreated = false when only Component-Created-Start is present, without End")
	}
}

func TestNormalize_ComponentLifecycleFlags(t *testing.T) {
	hits := []RawHit{
		{Source: RawSource{ActionName: ActionNameGatewayActivated, Request: RawRequest{Time: "2026-09-14T08:30:00.000"}}},
		{Source: RawSource{ActionName: ActionNameComponentDeployed, Request: RawRequest{Time: "2026-09-14T08:31:00.000"}}},
		{Source: RawSource{ActionName: ActionNameComponentTested, Request: RawRequest{Time: "2026-09-14T08:32:00.000"}}},
		{Source: RawSource{ActionName: ActionNameComponentPromoted, Request: RawRequest{Time: "2026-09-14T08:33:00.000"}}},
		{Source: RawSource{ActionName: ActionNameComponentGeneratedKey, Request: RawRequest{Time: "2026-09-14T08:34:00.000"}}},
	}

	summary := Normalize(hits, 5)

	if !summary.ProductActivity.GatewayActivated {
		t.Error("expected GatewayActivated = true")
	}
	if !summary.ProductActivity.ComponentDeployed {
		t.Error("expected ComponentDeployed = true")
	}
	if !summary.ProductActivity.ComponentTested {
		t.Error("expected ComponentTested = true")
	}
	if !summary.ProductActivity.ComponentPromoted {
		t.Error("expected ComponentPromoted = true")
	}
	if !summary.ProductActivity.ComponentKeyGenerated {
		t.Error("expected ComponentKeyGenerated = true")
	}
}

// An account with no quick-start activity must NOT read as completed or skipped.
func TestNormalize_QuickStart_NoQuickStartActivity(t *testing.T) {
	hits := []RawHit{
		{Source: RawSource{ActionName: ActionNameLandingSignInSucceeded, Request: RawRequest{Time: "2026-09-14T08:30:00.000"}}},
	}

	summary := Normalize(hits, 1)

	if summary.ProductActivity.QuickStartCompleted {
		t.Error("expected QuickStartCompleted = false when there is no quick-start activity (a sign-in alone is not progress)")
	}
	if summary.ProductActivity.QuickStartSkipped {
		t.Error("expected QuickStartSkipped = false when the quick start was never started or skipped")
	}
}

func TestNormalize_QuickStart_NoEvents(t *testing.T) {
	summary := Normalize([]RawHit{}, 0)

	if summary.ProductActivity.QuickStartCompleted || summary.ProductActivity.QuickStartSkipped {
		t.Error("expected QuickStartCompleted and QuickStartSkipped = false when there are no events at all")
	}
}

// Any single progress event means the user STARTED the quick start. Without
// the completion events, that is "left halfway", which counts as skipped.
func TestNormalize_QuickStart_ProgressOnlyIsSkippedNotCompleted(t *testing.T) {
	progressActions := []string{
		ActionNameQuickStartSelectedProduct,
		ActionNameQuickStartAttemptedSource,
		ActionNameQuickStartSelectedSource,
		ActionNameQuickStartValidatedSource,
		ActionNameQuickStartSelectedGateway,
	}

	for _, action := range progressActions {
		t.Run(action, func(t *testing.T) {
			hits := []RawHit{
				{Source: RawSource{ActionName: action, Request: RawRequest{Time: "2026-09-14T08:30:00.000"}}},
			}

			summary := Normalize(hits, 1)

			if summary.ProductActivity.QuickStartCompleted {
				t.Errorf("expected QuickStartCompleted = false for progress (%s) without create/deploy/test", action)
			}
			if !summary.ProductActivity.QuickStartSkipped {
				t.Errorf("expected QuickStartSkipped = true for progress (%s) without completing", action)
			}
		})
	}
}

// A FAILED validation attempt still counts as starting the quick start.
func TestNormalize_QuickStart_FailedValidationCountsAsStarted(t *testing.T) {
	hits := []RawHit{
		{
			Source: RawSource{
				ActionName: ActionNameQuickStartValidatedSource,
				Request:    RawRequest{Time: "2026-09-14T08:30:00.000"},
				Metadata:   RawMetadata{Outcome: "malformed-url"},
			},
		},
	}

	summary := Normalize(hits, 1)

	if !summary.ProductActivity.QuickStartSkipped {
		t.Error("expected QuickStartSkipped = true: a failed validation still means the user started, then left")
	}
}

// A skip overrides progress.
func TestNormalize_QuickStartCompleted_ProgressButSkipped(t *testing.T) {
	hits := []RawHit{
		{Source: RawSource{ActionName: ActionNameQuickStartSelectedProduct, Request: RawRequest{Time: "2026-09-14T08:30:00.000"}}},
		{Source: RawSource{ActionName: ActionNameQuickStartSkipped, Request: RawRequest{Time: "2026-09-14T08:31:00.000"}}},
	}

	summary := Normalize(hits, 2)

	if summary.ProductActivity.QuickStartCompleted {
		t.Error("expected QuickStartCompleted = false when a skip event is present, even alongside real progress")
	}
	if !summary.ProductActivity.QuickStartSkipped {
		t.Error("expected QuickStartSkipped = true when a skip event is present")
	}
}

// --- Scenario tests modelled on the real test accounts (2026-10-12/13) ---

// ev builds one event with an action name, an optional metadata.location and
// a timestamp offset in minutes.
func ev(action, location string, minute int) RawHit {
	return RawHit{Source: RawSource{
		ActionName: action,
		Request:    RawRequest{Time: "2026-10-13T05:" + twoDigits(minute) + ":00.000"},
		Metadata:   RawMetadata{Location: location},
	}}
}

func twoDigits(n int) string {
	return string(rune('0'+n/10)) + string(rune('0'+n%10))
}

// The quick-start steps every quick-start user goes through before
// "Create & Deploy", as captured in the browser.
func quickStartUpToDeployPage() []RawHit {
	return []RawHit{
		ev(ActionNameQuickStartSelectedProduct, locationQuickStart, 0),
		ev(ActionNameComponentCreatedStart, locationQuickStart, 0),
		ev(ActionNameQuickStartAttemptedSource, locationQuickStart, 1),
		ev(ActionNameQuickStartValidatedSource, locationQuickStart, 1),
		ev(ActionNameQuickStartSelectedSource, locationQuickStart, 2),
		ev(ActionNameGatewayActivated, "", 2), // fires automatically on the deploy page
	}
}

// orgimalna: went through the whole quick start and tested the API.
func TestScenario_CompletedQuickStart(t *testing.T) {
	hits := append(quickStartUpToDeployPage(),
		ev(ActionNameComponentCreatedEnd, locationQuickStart, 3),
		ev(ActionNameComponentDeployed, locationQuickStart, 3),
		ev(ActionNameComponentTested, locationQuickStart, 4),
	)

	pa := Normalize(hits, len(hits)).ProductActivity

	if !pa.QuickStartCompleted {
		t.Error("expected QuickStartCompleted = true")
	}
	if pa.QuickStartSkipped {
		t.Error("expected QuickStartSkipped = false")
	}
	if !pa.APICreated || !pa.HasMeaningfulActivity {
		t.Error("expected APICreated and HasMeaningfulActivity = true")
	}
}

// Created and deployed in the quick start, but left before testing:
// not completed, so treated as skipped (left halfway).
func TestScenario_DeployedButNotTestedInQuickStart(t *testing.T) {
	hits := append(quickStartUpToDeployPage(),
		ev(ActionNameComponentCreatedEnd, locationQuickStart, 3),
		ev(ActionNameComponentDeployed, locationQuickStart, 3),
	)

	pa := Normalize(hits, len(hits)).ProductActivity

	if pa.QuickStartCompleted {
		t.Error("expected QuickStartCompleted = false without Component-Tested in the quick start")
	}
	if !pa.QuickStartSkipped {
		t.Error("expected QuickStartSkipped = true (left before finishing)")
	}
	if !pa.HasMeaningfulActivity {
		t.Error("expected HasMeaningfulActivity = true (an API was created and deployed)")
	}
}

// org11ui: reached the deploy page, then left without Create & Deploy.
// Gateway-Activated fired automatically and is still counted as activity
// (team decision).
func TestScenario_AbandonedAtDeployPage(t *testing.T) {
	hits := quickStartUpToDeployPage()

	pa := Normalize(hits, len(hits)).ProductActivity

	if pa.QuickStartCompleted {
		t.Error("expected QuickStartCompleted = false")
	}
	if !pa.QuickStartSkipped {
		t.Error("expected QuickStartSkipped = true (left halfway counts as skipped)")
	}
	if pa.APICreated {
		t.Error("expected APICreated = false (no Component-Created-End)")
	}
	if !pa.HasMeaningfulActivity {
		t.Error("expected HasMeaningfulActivity = true via GatewayActivated (team decision)")
	}
}

// org23wa: pressed Skip on the first screen and did nothing else.
func TestScenario_SkippedDidNothing(t *testing.T) {
	hits := []RawHit{
		ev(ActionNameLandingSignInSucceeded, "", 0),
		ev(ActionNameQuickStartSkipped, locationQuickStart, 1),
	}

	pa := Normalize(hits, len(hits)).ProductActivity

	if pa.QuickStartCompleted || !pa.QuickStartSkipped || pa.HasMeaningfulActivity {
		t.Errorf("expected completed=false, skipped=true, meaningful=false; got %+v", pa)
	}
}

// orgui: pressed Skip, then built, deployed, keyed and tested from the
// console. Console events carry other locations (or none), so they must
// NOT count towards quick-start completion.
func TestScenario_SkippedThenBuiltInConsole(t *testing.T) {
	hits := []RawHit{
		ev(ActionNameQuickStartSkipped, locationQuickStart, 0),
		ev(ActionNameComponentCreatedStart, "project-grid", 1),
		ev(ActionNameComponentCreatedEnd, "component-form", 2),
		ev(ActionNameComponentDeployed, "", 2),
		ev(ActionNameComponentGeneratedKey, "", 3),
		ev(ActionNameComponentTested, "", 4),
	}

	pa := Normalize(hits, len(hits)).ProductActivity

	if pa.QuickStartCompleted {
		t.Error("expected QuickStartCompleted = false (built in the console, not the quick start)")
	}
	if !pa.QuickStartSkipped {
		t.Error("expected QuickStartSkipped = true")
	}
	if !pa.APICreated || !pa.HasMeaningfulActivity {
		t.Error("expected APICreated and HasMeaningfulActivity = true")
	}
}

// Console-built API with no quick-start events at all (not started, not
// skipped): must not be treated as a quick-start completion.
func TestScenario_ConsoleOnlyNoQuickStart(t *testing.T) {
	hits := []RawHit{
		ev(ActionNameComponentCreatedEnd, "component-form", 0),
		ev(ActionNameComponentDeployed, "", 1),
		ev(ActionNameComponentTested, "", 2),
	}

	pa := Normalize(hits, len(hits)).ProductActivity

	if pa.QuickStartCompleted || pa.QuickStartSkipped {
		t.Errorf("expected completed=false and skipped=false; got completed=%v skipped=%v", pa.QuickStartCompleted, pa.QuickStartSkipped)
	}
}
