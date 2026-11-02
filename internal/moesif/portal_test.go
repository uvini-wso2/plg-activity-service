package moesif

import (
	"testing"
	"time"

	"github.com/uvini-wso2/plg-activity-service/internal/portal"
)

// asgEv builds an Asgardeo event `min` minutes after 13 Oct 2026 05:00 UTC.
// A non-negative step adds step metadata.
func portalAsgEv(action string, min int, step int, stepName string) RawHit {
	t := time.Date(2026, 10, 13, 5, 0, 0, 0, time.UTC).Add(time.Duration(min) * time.Minute)
	md := RawMetadata{StepName: stepName}
	if step >= 0 {
		s := step
		md.StepNumber = &s
	}
	return RawHit{Source: RawSource{ActionName: action, Metadata: md, Request: RawRequest{Time: t.Format("2006-01-02T15:04:05.000")}}}
}

func asgMinutes(p *int) any {
	if p == nil {
		return nil
	}
	return *p
}

func TestPortalFields_Asgardeo(t *testing.T) {
	cases := []struct {
		name       string
		hits       []RawHit
		status     string
		level      string
		exit       string
		session    any
		completion any
	}{
		{"completed the wizard", []RawHit{
			portalAsgEv(ActionNameOrganizationCreated, 0, -1, ""),
			portalAsgEv(ActionNameOnboardingStarted, 1, -1, ""),
			portalAsgEv(ActionNameOnboardingStepCompleted, 2, 1, "app_name_entered"),
			portalAsgEv(ActionNameOnboardingCompleted, 6, -1, ""),
		}, portal.StatusCompleted, portal.ActivityModerate, portal.ExitCompleted, 6, 5},
		{"completed a step and left", []RawHit{
			portalAsgEv(ActionNameOrganizationCreated, 0, -1, ""),
			portalAsgEv(ActionNameOnboardingStepCompleted, 2, 1, "app_name_entered"),
		}, portal.StatusDroppedOff, portal.ActivityLow, "app_name_entered", 2, nil},
		{"skipped on the first step", []RawHit{
			portalAsgEv(ActionNameOrganizationCreated, 0, -1, ""),
			portalAsgEv(ActionNameOnboardingSkipped, 1, 0, "welcome_option_selected"),
		}, portal.StatusSkipped, portal.ActivityUnknown, portal.ExitSkipped, 1, nil},
		{"skipped at a later step", []RawHit{
			portalAsgEv(ActionNameOrganizationCreated, 0, -1, ""),
			portalAsgEv(ActionNameOnboardingStepCompleted, 1, 1, "app_name_entered"),
			portalAsgEv(ActionNameOnboardingSkipped, 3, 2, "technology_selected"),
		}, portal.StatusSkipped, portal.ActivityUnknown, "technology_selected", 3, nil},
		{"signed up, never opened the wizard", []RawHit{
			portalAsgEv(ActionNameOrganizationCreated, 0, -1, ""),
			portalAsgEv(ActionNameUserCreated, 50, -1, ""),
		}, portal.StatusUnknown, portal.ActivityNone, "", 0, nil},
		{"no events", nil, portal.StatusUnknown, portal.ActivityUnknown, "", nil, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := PortalFields(c.hits)
			if f.OnboardingStatus != c.status || f.InitialActivityLevel != c.level || f.OnboardingExitPoint != c.exit {
				t.Errorf("got status=%q level=%q exit=%q, want %q %q %q", f.OnboardingStatus, f.InitialActivityLevel, f.OnboardingExitPoint, c.status, c.level, c.exit)
			}
			if got := asgMinutes(f.InitialSessionDurationMinutes); got != c.session {
				t.Errorf("session = %v, want %v", got, c.session)
			}
			if got := asgMinutes(f.OnboardingCompletionTimeMinutes); got != c.completion {
				t.Errorf("completion time = %v, want %v", got, c.completion)
			}
		})
	}
}
