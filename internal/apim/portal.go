package apim

import (
	"sort"
	"time"

	"github.com/uvini-wso2/plg-activity-service/internal/portal"
)

// quickStartStepLabels names the quick-start step each event belongs to,
// for the portal's Onboarding Exit Point (the last step reached).
var quickStartStepLabels = map[string]string{
	ActionNameQuickStartSelectedProduct: "Select product",
	ActionNameQuickStartAttemptedSource: "Add API source",
	ActionNameQuickStartSelectedSource:  "Add API source",
	ActionNameQuickStartValidatedSource: "Add API source",
	ActionNameQuickStartSelectedGateway: "Select gateway",
	ActionNameComponentCreatedStart:     "Create API",
	ActionNameComponentCreatedEnd:       "Create API",
	ActionNameGatewayActivated:          "Deploy",
	ActionNameComponentDeployed:         "Deploy",
	ActionNameComponentTested:           "Test",
}

// beyondSetupActions count as activity beyond the guided setup when they
// happen OUTSIDE the quick start. Gateway-Activated is left out because it
// fires automatically when a deploy page loads.
var beyondSetupActions = map[string]bool{
	ActionNameComponentCreatedEnd:   true,
	ActionNameComponentDeployed:     true,
	ActionNameComponentTested:       true,
	ActionNameComponentPromoted:     true,
	ActionNameComponentGeneratedKey: true,
	ActionNameAPIInvoked:            true,
}

type timedEvent struct {
	at  time.Time
	src RawSource
}

// PortalFields works out the CSM portal's onboarding fields from API
// Platform events (definitions agreed with the mentor, 2026-10-23):
//
//   - Initial session: from the first sign-in to the last event before the
//     next sign-in or 30 minutes of inactivity.
//   - Onboarding status: Completed (quick start finished), Skipped (Skip
//     pressed), Dropped Off (started, left without skipping), Unknown.
//   - Activity level, first match wins: High (building outside the quick
//     start, or signing in again later), Moderate (quick start completed),
//     Unknown (skipped on the first screen), Low (started and left), None
//     (signed in but never used the quick start).
//   - Exit point: "Completed", "Skipped" for a first-screen skip, otherwise
//     the last quick-start step reached.
//   - Completion time: first quick-start event to the last completion event.
func PortalFields(hits []RawHit) portal.Fields {
	events := make([]timedEvent, 0, len(hits))
	for _, hit := range hits {
		if t, err := parseAPIMTime(hit.Source.Request.Time); err == nil {
			events = append(events, timedEvent{t, hit.Source})
		}
	}
	if len(events) == 0 {
		return portal.NoActivity()
	}
	sort.Slice(events, func(i, j int) bool { return events[i].at.Before(events[j].at) })

	// Initial session: the first sign-in (or first event) until the next
	// sign-in or 30 minutes of inactivity.
	var times, signIns []time.Time
	for _, e := range events {
		times = append(times, e.at)
		if e.src.ActionName == ActionNameLandingSignInSucceeded {
			signIns = append(signIns, e.at)
		}
	}
	start := events[0].at
	if len(signIns) > 0 {
		start = signIns[0]
	}
	var nextSignIn time.Time
	for _, t := range signIns {
		if t.After(start) {
			nextSignIn = t
			break
		}
	}
	sessionEnd := portal.Session(times, start, nextSignIn)

	// Quick-start progress, skips and activity beyond the guided setup.
	var firstQS time.Time
	lastStep := ""
	var skipped, beyondSetup bool
	var skipStep *int
	for _, e := range events {
		name := e.src.ActionName
		inQuickStart := e.src.Metadata.Location == locationQuickStart || isQuickStartProgressAction(name)
		if name == ActionNameQuickStartSkipped {
			skipped = true
			skipStep = e.src.Metadata.Step.Value
			continue
		}
		if inQuickStart {
			if firstQS.IsZero() {
				firstQS = e.at
			}
			if label, ok := quickStartStepLabels[name]; ok {
				lastStep = label
			}
		}
		if beyondSetupActions[name] && e.src.Metadata.Location != locationQuickStart {
			beyondSetup = true
		}
	}
	for _, t := range signIns {
		if t.After(sessionEnd) {
			beyondSetup = true // signed in again after the first session
			break
		}
	}

	completed := Normalize(hits, len(hits)).ProductActivity.QuickStartCompleted
	started := !firstQS.IsZero()
	// A skip counts as first-screen when its step is 0, or when it has no
	// step and nothing was done in the quick start before it.
	skippedFirstScreen := skipped && ((skipStep != nil && *skipStep == 0) || (skipStep == nil && !started))

	f := portal.Fields{InitialSessionDurationMinutes: portal.Minutes(sessionEnd.Sub(start))}

	switch {
	case completed:
		f.OnboardingStatus = portal.StatusCompleted
		f.OnboardingExitPoint = portal.ExitCompleted
		var done time.Time
		for _, e := range events {
			for _, action := range quickStartCompletionEvents {
				if e.src.ActionName == action && e.src.Metadata.Location == locationQuickStart && e.at.After(done) {
					done = e.at
				}
			}
		}
		f.OnboardingCompletionTimeMinutes = portal.Minutes(done.Sub(firstQS))
	case skipped:
		f.OnboardingStatus = portal.StatusSkipped
		f.OnboardingExitPoint = portal.ExitSkipped
		if !skippedFirstScreen && lastStep != "" {
			f.OnboardingExitPoint = lastStep
		}
	case started:
		f.OnboardingStatus = portal.StatusDroppedOff
		f.OnboardingExitPoint = lastStep
	default:
		f.OnboardingStatus = portal.StatusUnknown
	}

	switch {
	case beyondSetup:
		f.InitialActivityLevel = portal.ActivityHigh
	case completed:
		f.InitialActivityLevel = portal.ActivityModerate
	case skippedFirstScreen:
		f.InitialActivityLevel = portal.ActivityUnknown
	case started || skipped:
		f.InitialActivityLevel = portal.ActivityLow
	default:
		f.InitialActivityLevel = portal.ActivityNone
	}
	return f
}
