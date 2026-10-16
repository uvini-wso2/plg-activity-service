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
// CHANGED (2026-10-14): Claude no longer rewrites the whole email. The
// template text is fixed; Claude only writes the stage tip.
// CHANGED (2026-10-16), mentor feedback: the stage tip states the last step
// the prospect completed, the next step and how we can help. Claude gets
// those steps as fixed facts from the events (never the raw activity,
// emails or names), so it can only word them, not invent them.
type Prompt struct {
	Template   TemplateID
	Product    string // display name, e.g. "WSO2 API Platform"
	Stage      string // plain-language stage, from the chosen template
	LastStep   string // e.g. "created and deployed an API"
	NextStep   string // e.g. "testing it with a test key"
	HelpTopics string
}

// Email is a rendered outreach email.
type Email struct {
	Template TemplateID `json:"template"`
	Subject  string     `json:"subject"`
	Body     string     `json:"body"`
}
