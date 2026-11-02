package apim

import "testing"

// Based on orgimalna's real onboarding window (2026-11-02): 22 events, of
// which 7 page views and 1 Gateway-Activated fire automatically.
func TestCountUserActions(t *testing.T) {
	ev := func(action string, n int) []RawHit {
		var hits []RawHit
		for i := 0; i < n; i++ {
			hits = append(hits, RawHit{Source: RawSource{EventType: EventTypeUserAction, ActionName: action}})
		}
		return hits
	}
	var hits []RawHit
	for _, a := range []string{"Component-Created-End", "Component-Created-Start", "Component-Deployed", "Component-Tested",
		"Landing-SignIn-Failed", "Landing-SignIn-Succeeded", "Landing-SignUp-Succeeded", "Navbar-Clicked-Logout",
		"Project-Created-End", "Project-Created-Start", "QuickStart-Attempted-Source", "QuickStart-Selected-Product",
		"QuickStart-Selected-Source", "QuickStart-Validated-Source"} {
		hits = append(hits, ev(a, 1)...)
	}
	hits = append(hits, ev("Component-Viewed-Page", 2)...)
	hits = append(hits, ev("Landing-SignIn-Viewed", 3)...)
	hits = append(hits, ev("Portal-Viewed-Home", 1)...)
	hits = append(hits, ev("QuickStart-Viewed", 1)...)
	hits = append(hits, ev(ActionNameGatewayActivated, 1)...)
	hits = append(hits, RawHit{Source: RawSource{EventType: "api_call", ActionName: "Something"}})

	if got := CountUserActions(hits); got != 14 {
		t.Errorf("CountUserActions = %d, want 14 (page views, Gateway-Activated and non-user events left out)", got)
	}
}
