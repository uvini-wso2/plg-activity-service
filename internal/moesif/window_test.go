package moesif

import (
	"testing"
	"time"
)

func TestHitsInOnboardingWindow(t *testing.T) {
	at := func(name, ts string) RawHit {
		return RawHit{Source: RawSource{ActionName: name, Request: RawRequest{Time: ts}}}
	}
	hits := []RawHit{
		at("signup", "2026-10-13T05:00:00.000"),
		at("day1", "2026-10-14T05:00:00.000"),
		at("late", "2026-10-20T05:00:00.000"),
	}
	kept := HitsInOnboardingWindow(hits, 3*24*time.Hour)
	if len(kept) != 2 || kept[0].Source.ActionName != "signup" || kept[1].Source.ActionName != "day1" {
		t.Errorf("expected sign-up and day 1 only, got %+v", kept)
	}
}
