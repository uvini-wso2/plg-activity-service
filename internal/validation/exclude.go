package validation

// ExcludeEarly applies the exclusion rules that depend only on the email
// (milestone 01), so a prospect can be excluded before any Moesif lookup
// (team decision 2026-10-22: classify first, then retrieve activity).
//
// Order: disposable, then WSO2 domain, then provider_testing. WSO2 must be
// checked before the corporate rule (a @wso2.com email is also
// "corporate"), which is why both Classify functions call this first.
func ExcludeEarly(ec EmailClassification) (Result, bool) {
	switch {
	case ec.Category == CategoryDisposable:
		return Result{Outcome: OutcomeExcluded, Tags: []string{TagDisposableDomain}}, true
	case IsWSO2Domain(ec.Domain):
		return Result{Outcome: OutcomeExcluded, Tags: []string{TagWSO2Domain}}, true
	case ec.Category == CategoryProviderTesting:
		// provider_testing (e.g. test@gmail.com, role-based mailboxes) is
		// confirmed invalid and excluded outright (team, 2026-09-13).
		return Result{Outcome: OutcomeExcluded, Tags: []string{TagInvalidEmail}}, true
	}
	return Result{}, false
}
