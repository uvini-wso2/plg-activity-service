package apim

import (
	"testing"
	"time"
)

func TestHitsSince(t *testing.T) {
	hits := []RawHit{
		{Source: RawSource{ActionName: "before", Request: RawRequest{Time: "2026-10-10T08:00:00.000"}}},
		{Source: RawSource{ActionName: "after", Request: RawRequest{Time: "2026-10-20T08:00:00.000"}}},
		{Source: RawSource{ActionName: "bad-time", Request: RawRequest{Time: "not a time"}}},
	}
	kept := HitsSince(hits, time.Date(2026, 10, 15, 0, 0, 0, 0, time.UTC))
	if len(kept) != 1 || kept[0].Source.ActionName != "after" {
		t.Errorf("expected only the event after the date, got %+v", kept)
	}
}
