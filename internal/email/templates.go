package email

import (
	"embed"
	"fmt"
	"strings"
)

// Outreach email templates (2026-10-14), from the reviewed template doc
// (v3). Each file is "Subject: ..." on the first line, a blank line, then
// the body. Edit the wording in internal/email/templates/ — no Go change
// is needed unless a NEW placeholder is introduced.
//
//go:embed templates/*.txt
var templateFiles embed.FS

// TemplateID names one outreach template. The value is also the file name
// (without .txt) and is returned in the API response.
type TemplateID string

const (
	TemplateCompleted           TemplateID = "completed"
	TemplateSkippedDidSomething TemplateID = "skipped_did_something"
	TemplateSkippedDidNothing   TemplateID = "skipped_did_nothing"
	TemplateDidNothing          TemplateID = "did_nothing"

	// Follow-up templates (2026-10-15), chosen by SelectFollowUp when the
	// request includes the date the first email was sent.
	TemplateFollowUpDidSomething TemplateID = "followup_did_something"
	TemplateFollowUpDidNothing   TemplateID = "followup_did_nothing"
)

// Product identifies which product's fill-ins and rules apply.
type Product string

const (
	ProductAsgardeo Product = "asgardeo"
	ProductAPIM     Product = "apim"
)

// FillIns are the per-product values for the shared templates' placeholders.
type FillIns struct {
	ProductName    string
	QuickStartName string
	HelpTopics     string
	NextSteps      string
	// ResumeHint tells someone who skipped or left the guided setup how to
	// go through it (2026-10-16). Asgardeo's wizard can be reopened from
	// the Home page; API Platform's quick start cannot be reopened, so its
	// hint points to the same steps in the console.
	ResumeHint string
}

// productFillIns: from the reviewed template doc (2026-10-13). Asgardeo's
// help topics come from the mentor's sample, its next steps from Asgardeo's
// getting-started docs; API Platform's come from the console.
var productFillIns = map[Product]FillIns{
	ProductAsgardeo: {
		ProductName:    "Asgardeo",
		QuickStartName: "onboarding guide",
		HelpTopics:     "authentication flows, application configuration, identity providers, APIs",
		NextSteps:      "creating a test user, trying a sign-in with the test application, and connecting Asgardeo to your own app",
		ResumeHint:     "You can reopen the onboarding guide at any time from the Home page.",
	},
	ProductAPIM: {
		ProductName:    "WSO2 API Platform",
		QuickStartName: "quick start",
		HelpTopics:     "creating and deploying API proxies, gateway setup, security policies, testing and publishing to the Developer Portal",
		NextSteps:      "configuring policies, deploying to a gateway and testing, and publishing to the Developer Portal",
		ResumeHint:     "You can also follow the same steps from the console: create an API proxy, deploy it, and test it.",
	},
}

// stagePlaceholder is the only part Claude writes. Templates without it
// are fully fixed and never call Claude.
const stagePlaceholder = "{{stage_tip}}"

// rawTemplate is a parsed template file before placeholders are filled.
type rawTemplate struct {
	Subject string
	Body    string
}

func loadTemplate(id TemplateID) (rawTemplate, error) {
	data, err := templateFiles.ReadFile("templates/" + string(id) + ".txt")
	if err != nil {
		return rawTemplate{}, fmt.Errorf("template %q not found: %w", id, err)
	}
	text := strings.ReplaceAll(string(data), "\r\n", "\n")
	first, rest, found := strings.Cut(text, "\n")
	if !found || !strings.HasPrefix(first, "Subject:") {
		return rawTemplate{}, fmt.Errorf("template %q must start with a \"Subject:\" line", id)
	}
	return rawTemplate{
		Subject: strings.TrimSpace(strings.TrimPrefix(first, "Subject:")),
		Body:    strings.TrimSpace(rest),
	}, nil
}

// fillFixed replaces every product placeholder. {{stage_tip}} is left for
// Render to handle.
func fillFixed(text string, f FillIns) string {
	return strings.NewReplacer(
		"{{product_name}}", f.ProductName,
		"{{quick_start_name}}", f.QuickStartName,
		"{{help_topics}}", f.HelpTopics,
		"{{next_steps}}", f.NextSteps,
		"{{resume_hint}}", f.ResumeHint,
	).Replace(text)
}
