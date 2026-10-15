package email

import "github.com/uvini-wso2/plg-activity-service/internal/apim"

// Progress describes what the prospect has done and the natural next step,
// for templates that mention it ({{progress_done}}, {{progress_next}}).
//
// ADDED (2026-10-15), mentor feedback on template 2: "include what they
// have done based on the events data to inform them about the next steps
// or whether they need help". Built from confirmed event signals only (not
// written by Claude), so it can never claim something that didn't happen.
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
