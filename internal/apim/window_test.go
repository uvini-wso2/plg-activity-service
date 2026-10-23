package apim

import (
	"testing"
	"time"
)

func TestHitsInOnboardingWindow(t *testing.T) {
	at := func(name, ts string) RawHit {
		return RawHit{Source: RawSource{ActionName: name, Request: RawRequest{Time: ts}}}
	}
	hits := []RawHit{
		at("late", "2026-10-20T05:00:00.000"),
		at("signup", "2026-10-13T05:00:00.000"),
		at("day2", "2026-10-15T04:00:00.000"),
		at("edge", "2026-10-16T05:00:00.000"),
		at("bad", "not a time"),
	}
	kept := HitsInOnboardingWindow(hits, 3*24*time.Hour)
	names := map[string]bool{}
	for _, h := range kept {
		names[h.Source.ActionName] = true
	}
	if len(kept) != 3 || !names["signup"] || !names["day2"] || !names["edge"] {
		t.Errorf("expected sign-up, day 2 and the 3-day edge, got %v", names)
	}
	if HitsInOnboardingWindow(nil, time.Hour) != nil {
		t.Error("no events should give no events")
	}
}
