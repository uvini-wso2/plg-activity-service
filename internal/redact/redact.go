// Package redact shortens upstream response bodies before they go into
// error messages and logs (threat model, 2026-10-20). Upstream error bodies
// can echo request data (e.g. a prospect's email), so only a short,
// single-line prefix is kept: enough to diagnose, not a full copy.
package redact

import "strings"

// MaxBodyChars is how much of an upstream response body is kept.
const MaxBodyChars = 200

// Body returns at most MaxBodyChars of b on one line, with "…(truncated)"
// appended when it was cut.
func Body(b []byte) string {
	s := strings.Join(strings.Fields(string(b)), " ")
	if len(s) <= MaxBodyChars {
		return s
	}
	return s[:MaxBodyChars] + "…(truncated)"
}
