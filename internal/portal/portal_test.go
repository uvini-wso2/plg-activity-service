package portal

import (
	"testing"
	"time"
)

func at(min int) time.Time {
	return time.Date(2026, 10, 13, 10, 0, 0, 0, time.UTC).Add(time.Duration(min) * time.Minute)
}

func TestSession_EndsAtInactivityGap(t *testing.T) {
	times := []time.Time{at(0), at(5), at(20), at(55), at(60)}
	if end := Session(times, at(0), time.Time{}); !end.Equal(at(20)) {
		t.Errorf("session should end at the 35-minute gap, got %v", end.Sub(at(0)))
	}
}

func TestSession_EndsBeforeNextSignIn(t *testing.T) {
	times := []time.Time{at(0), at(5), at(10), at(12)}
	if end := Session(times, at(0), at(10)); !end.Equal(at(5)) {
		t.Errorf("session should stop before the next sign-in, got %v", end.Sub(at(0)))
	}
}

func TestMinutes(t *testing.T) {
	if m := Minutes(150 * time.Second); *m != 3 {
		t.Errorf("2.5 minutes should round to 3, got %d", *m)
	}
	if m := Minutes(-time.Minute); *m != 0 {
		t.Errorf("negative durations should be 0, got %d", *m)
	}
}
