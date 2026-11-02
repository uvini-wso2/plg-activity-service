package moesif

import (
	"fmt"
	"sort"
	"time"

	"github.com/uvini-wso2/plg-activity-service/internal/portal"
)

// ActionNameOnboardingStarted: CONFIRMED real (README action list). Used
// only as a start marker for the onboarding completion time.
const ActionNameOnboardingStarted = "Onboarding-Started"

// PortalFields works out the CSM portal's onboarding fields from Asgardeo
// events (definitions agreed with the mentor, 2026-10-23):
//
//   - Initial session: Asgardeo's Moesif data has no login events, so it
//     runs from the first event until 30 minutes of inactivity (agreed).
//   - Onboarding status: Completed (wizard finished), Skipped (Skip
//     pressed), Dropped Off (completed a step, left without skipping),
//     Unknown.
//   - Activity level, first match wins: Moderate (completed), Unknown
//     (no events, or the onboarding was skipped at ANY step: Asgardeo has
//     no events after onboarding, so a skip leaves nothing to judge;
//     mentor decision 2026-10-29), Low (started and left without
//     skipping), None (no onboarding activity). No High for now.
//   - Exit point: "Completed", "Skipped" for a first-step skip, otherwise the
//     step name where they skipped or the last step they completed.
//   - Completion time: first onboarding event to Onboarding-Completed.
func PortalFields(hits []RawHit) portal.Fields {
	type timedEvent struct {
		at  time.Time
		src RawSource
	}
	events := make([]timedEvent, 0, len(hits))
	for _, hit := range hits {
		if t, err := parseMoesifTime(hit.Source.Request.Time); err == nil {
			events = append(events, timedEvent{t, hit.Source})
		}
	}
	if len(events) == 0 {
		return portal.NoActivity()
	}
	sort.Slice(events, func(i, j int) bool { return events[i].at.Before(events[j].at) })

	times := make([]time.Time, len(events))
	for i, e := range events {
		times[i] = e.at
	}
	start := events[0].at
	sessionEnd := portal.Session(times, start, time.Time{})

	var firstOnboarding, completedAt time.Time
	lastStepName := ""
	for _, e := range events {
		switch e.src.ActionName {
		case ActionNameOnboardingStarted, ActionNameOnboardingStepCompleted, ActionNameOnboardingSkipped, ActionNameOnboardingCompleted:
			if firstOnboarding.IsZero() {
				firstOnboarding = e.at
			}
		}
		switch e.src.ActionName {
		case ActionNameOnboardingStepCompleted:
			if e.src.Metadata.StepName != "" {
				lastStepName = e.src.Metadata.StepName
			}
		case ActionNameOnboardingCompleted:
			if completedAt.IsZero() {
				completedAt = e.at
			}
		}
	}

	pa := Normalize(hits).ProductActivity
	completed := pa.HasCompletedOnboarding
	skipped := pa.SkippedStepNumber != nil || pa.SkippedStepName != ""
	started := pa.ApplicationCreated
	skippedFirstStep := skipped && ((pa.SkippedStepNumber != nil && *pa.SkippedStepNumber == 0) || (pa.SkippedStepNumber == nil && !started))

	f := portal.Fields{InitialSessionDurationMinutes: portal.Minutes(sessionEnd.Sub(start))}

	switch {
	case completed:
		f.OnboardingStatus = portal.StatusCompleted
		f.OnboardingExitPoint = portal.ExitCompleted
		if !completedAt.IsZero() {
			f.OnboardingCompletionTimeMinutes = portal.Minutes(completedAt.Sub(firstOnboarding))
		}
	case skipped:
		f.OnboardingStatus = portal.StatusSkipped
		switch {
		case skippedFirstStep:
			f.OnboardingExitPoint = portal.ExitSkipped
		case pa.SkippedStepName != "":
			f.OnboardingExitPoint = pa.SkippedStepName
		default:
			f.OnboardingExitPoint = fmt.Sprintf("Step %d", *pa.SkippedStepNumber)
		}
	case started:
		f.OnboardingStatus = portal.StatusDroppedOff
		f.OnboardingExitPoint = lastStepName
	default:
		f.OnboardingStatus = portal.StatusUnknown
	}

	switch {
	case completed:
		f.InitialActivityLevel = portal.ActivityModerate
	case skipped:
		f.InitialActivityLevel = portal.ActivityUnknown
	case started:
		f.InitialActivityLevel = portal.ActivityLow
	default:
		f.InitialActivityLevel = portal.ActivityNone
	}
	return f
}
