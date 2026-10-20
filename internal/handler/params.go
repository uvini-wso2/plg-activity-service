package handler

import "strings"

// maxEmailLength is the longest valid email address (254 characters, the
// SMTP path limit). ADDED (2026-10-20, threat model): the email query
// parameter was previously only trimmed, so any length was forwarded to
// the classification API.
const maxEmailLength = 254

// validateEmailParam trims the optional email parameter and rejects values
// longer than maxEmailLength. An empty value is valid (the service then
// finds the email itself).
func validateEmailParam(value string) (trimmed string, errMsg string) {
	trimmed = strings.TrimSpace(value)
	if len(trimmed) > maxEmailLength {
		return trimmed, "email must be 254 characters or fewer"
	}
	return trimmed, ""
}
