package moesif

import "time"

// HitsSince keeps only the events at or after since (2026-10-15). Used for
// follow-up emails, to check for activity after the first email was sent.
// Events whose time cannot be parsed are left out.
func HitsSince(hits []RawHit, since time.Time) []RawHit {
	var kept []RawHit
	for _, hit := range hits {
		t, err := parseMoesifTime(hit.Source.Request.Time)
		if err == nil && !t.Before(since) {
			kept = append(kept, hit)
		}
	}
	return kept
}
