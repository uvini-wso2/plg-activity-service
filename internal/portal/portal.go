// Package portal holds the CSM portal's onboarding fields, which the CS team
// used to fill in by hand for every new sign-up (added 2026-10-23). The
// service now works them out from Moesif events; each product computes them
// in its own package (apim.PortalFields, moesif.PortalFields).
package portal

import (
	"math"
	"sort"
	"time"
)

// Option labels exactly as the portal shows them.
const (
	ActivityNone     = "None"
	ActivityLow      = "Low"
	ActivityModerate = "Moderate"
	ActivityHigh     = "High"
	ActivityUnknown  = "Unknown"

	StatusSkipped    = "Skipped"
	StatusDroppedOff = "Dropped Off"
	StatusCompleted  = "Completed"
	StatusUnknown    = "Unknown"

	// ExitSkipped is the exit point for a skip on the first screen;
	// ExitCompleted for a finished guided setup.
	ExitSkipped   = "Skipped"
	ExitCompleted = "Completed"
)

// Fields are the onboarding portal fields, worked out from activity.
// The JSON names are the CSM PLG portal's field names, exactly as the
// portal shows them (mentor decision, 2026-11-02), so the portal can map
// them one to one. Minutes are null when they do not apply (no events, or
// onboarding not completed).
type Fields struct {
	InitialSessionDurationMinutes   *int   `json:"Initial Session Duration (Minutes)"`
	InitialActivityLevel            string `json:"Initial Activity Level"`
	OnboardingStatus                string `json:"Onboarding Status"`
	OnboardingExitPoint             string `json:"Onboarding Exit Point"`
	OnboardingCompletionTimeMinutes *int   `json:"Onboarding Completion Time (Minutes)"`
}

// NoActivity is the result when there are no events at all.
func NoActivity() Fields {
	return Fields{InitialActivityLevel: ActivityUnknown, OnboardingStatus: StatusUnknown}
}

// SessionInactivityGap ends a session when no event happens for this long
// (agreed with the mentor, 2026-10-23, for products without login events).
const SessionInactivityGap = 30 * time.Minute

// Session returns the end of the session that begins at start: the last
// event before a gap longer than SessionInactivityGap, or before `stopAt`
// (e.g. the next sign-in; zero means no such limit).
func Session(times []time.Time, start, stopAt time.Time) time.Time {
	sorted := append([]time.Time(nil), times...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].Before(sorted[j]) })
	end := start
	for _, t := range sorted {
		if t.Before(start) {
			continue
		}
		if !stopAt.IsZero() && !t.Before(stopAt) {
			break
		}
		if t.Sub(end) > SessionInactivityGap {
			break
		}
		end = t
	}
	return end
}

// Minutes rounds a duration to whole minutes, never below zero.
func Minutes(d time.Duration) *int {
	m := int(math.Round(d.Minutes()))
	if m < 0 {
		m = 0
	}
	return &m
}
