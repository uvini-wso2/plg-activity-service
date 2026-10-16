package email

import (
	"github.com/uvini-wso2/plg-activity-service/internal/apim"
	"github.com/uvini-wso2/plg-activity-service/internal/moesif"
)

// Progress describes the last step the prospect completed and the natural
// next step. It feeds the stage tip (Claude words it, or a fixed sentence
// is used without Claude).
//
// ADDED (2026-10-15), mentor feedback: "include what they have done based
// on the events data to inform them about the next steps or whether they
// need help". EXTENDED (2026-10-16): the stage tip should say the last step,
// the next step and how we can help. Built from confirmed event signals
// only, so it can never claim something that didn't happen.
type Progress struct {
	Done string
	Next string
}

// APIMProgress maps API Platform activity to the furthest step reached.
// Checked from the most advanced step down; the first match wins.
func APIMProgress(pa apim.ProductActivity) Progress {
	switch {
	case pa.ComponentPromoted:
		return Progress{
			Done: "created, deployed and promoted an API to production",
			Next: "publishing it to the Developer Portal so other developers can discover and subscribe to it",
		}
	case pa.ComponentTested:
		return Progress{
			Done: "created, deployed and tested an API",
			Next: "adding security policies and promoting it to production",
		}
	case pa.ComponentDeployed:
		return Progress{
			Done: "created and deployed an API",
			Next: "testing it with a test key to make sure it responds as expected",
		}
	case pa.APICreated:
		return Progress{
			Done: "created an API proxy",
			Next: "deploying it to a gateway and testing it",
		}
	default:
		// e.g. reached the deploy step of the quick start but did not
		// create the API (Gateway-Activated only).
		return Progress{
			Done: "started setting up your first API",
			Next: "creating and deploying your first API proxy",
		}
	}
}

// AsgardeoProgress maps Asgardeo onboarding activity to the furthest step
// reached. Asgardeo's data has no events after onboarding, so the steps
// stop there; next steps follow Asgardeo's getting-started docs.
func AsgardeoProgress(pa moesif.ProductActivity) Progress {
	switch {
	case pa.HasCompletedOnboarding:
		return Progress{
			Done: "completed the onboarding guide",
			Next: "creating a test user and trying a sign-in with the test application, then connecting Asgardeo to your own app",
		}
	case pa.ApplicationCreated:
		return Progress{
			Done: "completed a few steps of the onboarding guide",
			Next: "finishing the onboarding guide to get a working sign-in for your application",
		}
	default:
		return Progress{
			Done: "started setting up Asgardeo",
			Next: "registering your first application with the onboarding guide",
		}
	}
}
