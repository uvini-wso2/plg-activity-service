package apim

import "time"

// HitsInOnboardingWindow keeps only the events from the user's first event
// (their sign-up) up to `window` after it (team lead decision, 2026-10-23:
// look at what the user did in the registration / quick-start / onboarding
// sessions, i.e. the first 1-3 days, not the last 30). Events whose time
// cannot be read are left out.
func HitsInOnboardingWindow(hits []RawHit, window time.Duration) []RawHit {
	var signUp time.Time
	for _, hit := range hits {
		if t, err := parseAPIMTime(hit.Source.Request.Time); err == nil && (signUp.IsZero() || t.Before(signUp)) {
			signUp = t
		}
	}
	if signUp.IsZero() {
		return nil
	}
	end := signUp.Add(window)
	var kept []RawHit
	for _, hit := range hits {
		if t, err := parseAPIMTime(hit.Source.Request.Time); err == nil && !t.After(end) {
			kept = append(kept, hit)
		}
	}
	return kept
}
