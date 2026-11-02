package validation

// ExcludeEarly applies the exclusion rules that depend only on the email
// (milestone 01), so a prospect can be excluded before any Moesif lookup
// (team decision 2026-10-22: classify first, then retrieve activity).
//
// Disposable covers provider_testing and invalid too (NormalizeCategory,
// 2026-10-27). WSO2 must be checked before the corporate rule (a @wso2.com
// email is also "corporate"), which is why both Classify functions call
// this first.
func ExcludeEarly(ec EmailClassification) (Result, bool) {
	switch {
	case NormalizeCategory(ec.Category) == CategoryDisposable:
		return Result{Outcome: OutcomeExcluded, Tags: []string{TagDisposableDomain}}, true
	case IsWSO2Domain(ec.Domain):
		return Result{Outcome: OutcomeExcluded, Tags: []string{TagWSO2Domain}}, true
	}
	return Result{}, false
}
