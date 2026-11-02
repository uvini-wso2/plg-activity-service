package moesif

import "testing"

func TestCountUserActions(t *testing.T) {
	hits := []RawHit{
		{Source: RawSource{EventType: EventTypeUserAction}},
		{Source: RawSource{EventType: "api_call"}},
		{Source: RawSource{EventType: EventTypeUserAction}},
		{Source: RawSource{}},
	}
	if got := CountUserActions(hits); got != 2 {
		t.Errorf("CountUserActions = %d, want 2 (only user actions)", got)
	}
}
