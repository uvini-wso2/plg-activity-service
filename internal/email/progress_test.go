package email

import (
	"testing"

	"github.com/uvini-wso2/plg-activity-service/internal/apim"
	"github.com/uvini-wso2/plg-activity-service/internal/moesif"
)

func TestAPIMProgress_FurthestStepWins(t *testing.T) {
	cases := []struct {
		name string
		pa   apim.ProductActivity
		want string
	}{
		{"promoted", apim.ProductActivity{APICreated: true, ComponentDeployed: true, ComponentTested: true, ComponentPromoted: true}, "created, deployed and promoted an API to production"},
		{"tested", apim.ProductActivity{APICreated: true, ComponentDeployed: true, ComponentTested: true}, "created, deployed and tested an API"},
		{"deployed", apim.ProductActivity{APICreated: true, ComponentDeployed: true}, "created and deployed an API"},
		{"created", apim.ProductActivity{APICreated: true}, "created an API proxy"},
		{"only reached deploy page", apim.ProductActivity{GatewayActivated: true}, "started setting up your first API"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p := APIMProgress(c.pa)
			if p.Done != c.want || p.Next == "" {
				t.Errorf("got %+v, want Done=%q", p, c.want)
			}
		})
	}
}

func TestAsgardeoProgress(t *testing.T) {
	cases := []struct {
		pa   moesif.ProductActivity
		want string
	}{
		{moesif.ProductActivity{ApplicationCreated: true, HasCompletedOnboarding: true}, "completed the onboarding guide"},
		{moesif.ProductActivity{ApplicationCreated: true}, "completed a few steps of the onboarding guide"},
		{moesif.ProductActivity{}, "started setting up Asgardeo"},
	}
	for _, c := range cases {
		if p := AsgardeoProgress(c.pa); p.Done != c.want || p.Next == "" {
			t.Errorf("got %+v, want Done=%q", p, c.want)
		}
	}
}
