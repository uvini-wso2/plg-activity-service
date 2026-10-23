package apim

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/uvini-wso2/plg-activity-service/internal/portal"
)

// ev builds an event `min` minutes after 13 Oct 2026 05:00 UTC.
func portalEv(action, location string, min int, step ...int) RawHit {
	t := time.Date(2026, 10, 13, 5, 0, 0, 0, time.UTC).Add(time.Duration(min) * time.Minute)
	md := RawMetadata{Location: location}
	if len(step) > 0 {
		s := step[0]
		md.Step = OptionalInt{Value: &s}
	}
	return RawHit{Source: RawSource{ActionName: action, Metadata: md, Request: RawRequest{Time: t.Format("2006-01-02T15:04:05.000")}}}
}

func minutes(p *int) any {
	if p == nil {
		return nil
	}
	return *p
}

func TestPortalFields_TestAccountJourneys(t *testing.T) {
	cases := []struct {
		name       string
		hits       []RawHit
		status     string
		level      string
		exit       string
		session    any
		completion any
	}{
		{"completed the quick start (orgimalna)", []RawHit{
			portalEv(ActionNameLandingSignInSucceeded, "", 0),
			portalEv(ActionNameQuickStartSelectedProduct, "QS", 1),
			portalEv(ActionNameQuickStartSelectedSource, "QS", 2),
			portalEv(ActionNameComponentCreatedStart, "QS", 3),
			portalEv(ActionNameComponentCreatedEnd, "QS", 4),
			portalEv(ActionNameGatewayActivated, "QS", 5),
			portalEv(ActionNameComponentDeployed, "QS", 6),
			portalEv(ActionNameComponentTested, "QS", 8),
		}, portal.StatusCompleted, portal.ActivityModerate, portal.ExitCompleted, 8, 7},
		{"left at the deploy step (org11ui)", []RawHit{
			portalEv(ActionNameLandingSignInSucceeded, "", 0),
			portalEv(ActionNameQuickStartSelectedProduct, "QS", 1),
			portalEv(ActionNameComponentCreatedEnd, "QS", 3),
			portalEv(ActionNameGatewayActivated, "QS", 5),
		}, portal.StatusDroppedOff, portal.ActivityLow, "Deploy", 5, nil},
		{"skipped on the first screen (org23wa)", []RawHit{
			portalEv(ActionNameLandingSignInSucceeded, "", 0),
			portalEv(ActionNameQuickStartSkipped, "QS", 1, 0),
		}, portal.StatusSkipped, portal.ActivityUnknown, portal.ExitSkipped, 1, nil},
		{"skipped, then built in the console (orgui)", []RawHit{
			portalEv(ActionNameLandingSignInSucceeded, "", 0),
			portalEv(ActionNameQuickStartSkipped, "QS", 1, 0),
			portalEv(ActionNameComponentCreatedEnd, "project-grid", 10),
			portalEv(ActionNameComponentDeployed, "component-form", 12),
		}, portal.StatusSkipped, portal.ActivityHigh, portal.ExitSkipped, 12, nil},
		{"skipped after adding a source", []RawHit{
			portalEv(ActionNameLandingSignInSucceeded, "", 0),
			portalEv(ActionNameQuickStartSelectedProduct, "QS", 1),
			portalEv(ActionNameQuickStartSelectedSource, "QS", 2),
			portalEv(ActionNameQuickStartSkipped, "QS", 3, 2),
		}, portal.StatusSkipped, portal.ActivityLow, "Add API source", 3, nil},
		{"signed in, never used the quick start", []RawHit{
			portalEv(ActionNameLandingSignInSucceeded, "", 0),
		}, portal.StatusUnknown, portal.ActivityNone, "", 0, nil},
		{"came back and signed in again later", []RawHit{
			portalEv(ActionNameLandingSignInSucceeded, "", 0),
			portalEv(ActionNameQuickStartSelectedProduct, "QS", 1),
			portalEv(ActionNameLandingSignInSucceeded, "", 120),
		}, portal.StatusDroppedOff, portal.ActivityHigh, "Select product", 1, nil},
		{"no events", nil, portal.StatusUnknown, portal.ActivityUnknown, "", nil, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := PortalFields(c.hits)
			if f.OnboardingStatus != c.status || f.InitialActivityLevel != c.level || f.OnboardingExitPoint != c.exit {
				t.Errorf("got status=%q level=%q exit=%q, want %q %q %q", f.OnboardingStatus, f.InitialActivityLevel, f.OnboardingExitPoint, c.status, c.level, c.exit)
			}
			if got := minutes(f.InitialSessionDurationMinutes); got != c.session {
				t.Errorf("session = %v, want %v", got, c.session)
			}
			if got := minutes(f.OnboardingCompletionTimeMinutes); got != c.completion {
				t.Errorf("completion time = %v, want %v", got, c.completion)
			}
		})
	}
}

func TestOptionalInt_ReadsNumbersAndStrings(t *testing.T) {
	cases := map[string]any{`{"step":2}`: 2, `{"step":"0"}`: 0, `{"step":null}`: nil, `{}`: nil, `{"step":"abc"}`: nil}
	for in, want := range cases {
		var md RawMetadata
		if err := json.Unmarshal([]byte(in), &md); err != nil {
			t.Fatalf("%s: %v", in, err)
		}
		if got := minutes(md.Step.Value); got != want {
			t.Errorf("%s: got %v, want %v", in, got, want)
		}
	}
}
