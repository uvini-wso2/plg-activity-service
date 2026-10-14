package email

import "errors"

// Generator writes the one personalised part of an email: the stage tip.
// A real implementation calls the Anthropic API; a mock implementation is
// used in tests.
type Generator interface {
	Generate(prompt Prompt) (string, error)
}

// ErrNoAPIKey is returned when the Anthropic API key is not configured
// (it is added in Choreo as the ANTHROPIC_API_KEY secret).
var ErrNoAPIKey = errors.New("anthropic API key is not configured (ANTHROPIC_API_KEY)")

// Prompt holds everything Claude is given to write the stage tip.
//
// CHANGED (2026-10-14): Claude no longer rewrites the whole email or sees
// the prospect's activity. The template text is fixed; Claude only writes
// one general tip for the prospect's stage, so the email never reveals
// that we can see what the user did (team tone rule).
type Prompt struct {
	Template   TemplateID
	Product    string // display name, e.g. "WSO2 API Platform"
	Stage      string // plain-language stage, from the chosen template
	HelpTopics string
	NextSteps  string
}

// Email is a rendered outreach email.
type Email struct {
	Template TemplateID `json:"template"`
	Subject  string     `json:"subject"`
	Body     string     `json:"body"`
}
