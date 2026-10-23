package apim

import (
	"encoding/json"
	"strconv"
	"strings"
)

// OptionalInt reads a JSON value that may be a number, a numeric string or
// absent. QuickStart-Skipped carries the screen the user skipped from in
// metadata.step (0 = the first screen, seen in the 2026-10-13 sign-up
// tests). Anything unreadable is treated as absent rather than failing the
// whole Moesif response.
type OptionalInt struct {
	Value *int
}

// UnmarshalJSON accepts 2, "2" or null.
func (o *OptionalInt) UnmarshalJSON(b []byte) error {
	o.Value = nil
	raw := strings.Trim(strings.TrimSpace(string(b)), `"`)
	if raw == "" || raw == "null" {
		return nil
	}
	if n, err := strconv.Atoi(raw); err == nil {
		o.Value = &n
		return nil
	}
	var f float64
	if err := json.Unmarshal([]byte(raw), &f); err == nil {
		n := int(f)
		o.Value = &n
	}
	return nil
}
