package email

// Signals are the product-neutral facts the selector needs, built by the
// handler from each product's normalized activity.
type Signals struct {
	// Completed: APIM quickStartCompleted / Asgardeo hasCompletedOnboarding.
	Completed bool
	// Skipped: APIM quickStartSkipped / Asgardeo onboardingSkipped
	// (pressing Skip OR leaving halfway).
	Skipped bool
	// HasActivity: real activity beyond the guided setup. APIM
	// hasMeaningfulActivity; always false for Asgardeo, whose data has no
	// events after onboarding.
	HasActivity bool
}

// Select picks the outreach template. Rules (team decisions, 2026-10-13),
// first match wins:
//
//  1. Completed                         -> completed
//  2. Skipped AND real activity (APIM)  -> skipped_did_something
//  3. Skipped                           -> skipped_did_nothing
//  4. Not skipped but active (APIM)     -> skipped_did_something
//     Fallback for building in the console with no quick-start events
//     at all; the closest fit.
//  5. Otherwise                         -> did_nothing
//
// "Skipped, did something" is API Platform only for now, so Asgardeo never
// gets it.
func Select(product Product, s Signals) TemplateID {
	allowsDidSomething := product == ProductAPIM

	switch {
	case s.Completed:
		return TemplateCompleted
	case s.Skipped && s.HasActivity && allowsDidSomething:
		return TemplateSkippedDidSomething
	case s.Skipped:
		return TemplateSkippedDidNothing
	case s.HasActivity && allowsDidSomething:
		return TemplateSkippedDidSomething
	default:
		return TemplateDidNothing
	}
}

// SelectFollowUp picks the follow-up template (2026-10-15). It is used when
// the caller gives the date the first email was sent: activitySince says
// whether the prospect did anything real after that date.
func SelectFollowUp(activitySince bool) TemplateID {
	if activitySince {
		return TemplateFollowUpDidSomething
	}
	return TemplateFollowUpDidNothing
}
