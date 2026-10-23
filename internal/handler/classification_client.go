package handler

import "github.com/uvini-wso2/plg-activity-service/internal/classification"

// classificationClient is the interface the Validate and GenerateEmail
// handlers use to classify an email (the real client is in
// internal/classification); tests replace it with a mock.
type classificationClient interface {
	Classify(email string) (classification.Response, error)
}
