package validation

import "github.com/uvini-wso2/plg-activity-service/internal/moesif"

// Classify combines an email classification result with Moesif product
// activity to produce a three-way PLG CS outcome, per rules given by the
// team (2026-09-11).
//
// Order matters: the email-only exclusion rules (ExcludeEarly: disposable,
// WSO2 domain, provider_testing) run BEFORE the corporate-eligibility
// check, so a @wso2.com email (also "corporate") is excluded, not Eligible.
func Classify(ec EmailClassification, summary moesif.Summary) Result {
	if r, excluded := ExcludeEarly(ec); excluded {
		return r
	}

	if ec.Category == CategoryCorporate {
		// Corporate is Eligible regardless of product activity, per team rule.
		return Result{Outcome: OutcomeEligible, Tags: []string{TagCorporateDomain}}
	}

	// A personal (free-provider) email qualifies as Eligible only with
	// meaningful product activity.
	if ec.Category == CategoryPersonal && hasMeaningfulActivity(summary) {
		return Result{Outcome: OutcomeEligible, Tags: []string{TagMeaningfulProductActivity}}
	}

	return Result{Outcome: OutcomeMonitored, Tags: []string{}}
}

// hasMeaningfulActivity defines "meaningful product activity" as the
// account having done enough that a CS engineer has something SPECIFIC to
// reference and offer help with — not just a bare signup with nothing to
// point to.
//
// Two situations both count, since both give CS a concrete talking point:
//   - ApplicationCreated: they completed onboarding and built something
//   - SkippedStepNumber set: they engaged with onboarding but stopped at an
//     identifiable point
//
// PROPOSAL, NOT YET CONFIRMED (2026-09-11) — this definition was not given
// explicitly by the team; it's our best interpretation using currently
// available Moesif fields. Confirm with Supeshala before relying on this
// for real classification decisions.
func hasMeaningfulActivity(summary moesif.Summary) bool {
	return summary.ProductActivity.ApplicationCreated || summary.ProductActivity.SkippedStepNumber != nil
}
