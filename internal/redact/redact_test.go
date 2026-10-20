package redact

import (
	"strings"
	"testing"
)

func TestBody_ShortIsKept(t *testing.T) {
	if got := Body([]byte("  bad\n request ")); got != "bad request" {
		t.Errorf("got %q", got)
	}
}

func TestBody_LongIsTruncated(t *testing.T) {
	got := Body([]byte(strings.Repeat("a", 500)))
	if !strings.HasSuffix(got, "…(truncated)") || len(got) > MaxBodyChars+len("…(truncated)") {
		t.Errorf("not truncated correctly: %d chars", len(got))
	}
}
