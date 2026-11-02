package validation

import "strings"

// The service works with three email categories, plus "unknown" when the
// classifier cannot decide (team decision, 2026-10-27). The classifier can
// also return provider_testing (e.g. test@gmail.com) and invalid (a badly
// formatted address); both count as disposable.
const (
	CategoryUnknown = "unknown"
	CategoryInvalid = "invalid"
)

// NormalizeCategory maps the classifier's category to corporate, personal,
// disposable or unknown. This is also the value returned as
// emailClassification, a required field in the CSM PLG portal.
func NormalizeCategory(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case CategoryCorporate:
		return CategoryCorporate
	case CategoryPersonal:
		return CategoryPersonal
	case CategoryDisposable, CategoryProviderTesting, CategoryInvalid:
		return CategoryDisposable
	default:
		return CategoryUnknown
	}
}
