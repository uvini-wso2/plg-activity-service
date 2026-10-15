package email

import (
	"fmt"
	"log/slog"
	"strings"
)

// stageDescriptions tell Claude what kind of tip fits each template,
// without any details of the prospect's actual activity.
var stageDescriptions = map[TemplateID]string{
	TemplateCompleted:            "finished the guided setup and is moving on to their own use case",
	TemplateSkippedDidSomething:  "is setting things up on their own, outside the guided setup",
	TemplateFollowUpDidSomething: "has kept working since an earlier email and their setup is growing",
}

// bannedTipPhrases: a tip containing any of these could reveal that we
// track activity, so it is dropped (tone rule, 2026-10-13).
var bannedTipPhrases = []string{
	"i saw", "i see", "i noticed", "i can see", "we noticed", "we saw", "we can see",
	"you already", "you created", "you deployed",
	"you tested", "you skipped", "you started", "you completed", "you set up",
	"your api", "your proxy", "your component",
}

// Render builds the email for a template. {{progress_done}} and
// {{progress_next}} come from the prospect's confirmed events (see
// Progress). Templates with {{stage_tip}} ask the generator for one tip; if
// the tip cannot be generated (e.g. no API key) or breaks the tone rule, it
// is left out and a note explains why, so the fixed email is still returned.
func Render(product Product, id TemplateID, progress Progress, gen Generator) (Email, string, error) {
	fill, ok := productFillIns[product]
	if !ok {
		return Email{}, "", fmt.Errorf("unknown product %q", product)
	}
	raw, err := loadTemplate(id)
	if err != nil {
		return Email{}, "", err
	}

	if strings.Contains(raw.Body, "{{progress_") && (progress.Done == "" || progress.Next == "") {
		return Email{}, "", fmt.Errorf("template %q needs progress details, but none were given", id)
	}

	subject := fillFixed(raw.Subject, fill)
	body := fillFixed(raw.Body, fill)
	body = strings.NewReplacer(
		"{{progress_done}}", progress.Done,
		"{{progress_next}}", progress.Next,
	).Replace(body)

	var note string
	if strings.Contains(body, stagePlaceholder) {
		tip, tipNote := stageTip(id, fill, gen)
		note = tipNote
		body = insertTip(body, tip)
	}

	if strings.Contains(subject+body, "{{") {
		return Email{}, "", fmt.Errorf("template %q has an unfilled placeholder", id)
	}

	return Email{Template: id, Subject: subject, Body: body}, note, nil
}

func stageTip(id TemplateID, fill FillIns, gen Generator) (string, string) {
	if gen == nil {
		return "", "stage tip not generated: no generator configured"
	}
	tip, err := gen.Generate(Prompt{
		Template:   id,
		Product:    fill.ProductName,
		Stage:      stageDescriptions[id],
		HelpTopics: fill.HelpTopics,
		NextSteps:  fill.NextSteps,
	})
	if err != nil {
		slog.Warn("stage tip generation failed; sending email without it", "template", id, "error", err)
		return "", "stage tip not generated: " + err.Error()
	}
	tip = cleanTip(tip)
	if tip == "" {
		return "", "stage tip not generated: empty response"
	}
	if phrase, bad := breaksToneRule(tip); bad {
		slog.Warn("stage tip dropped: it could reveal tracked activity", "template", id, "phrase", phrase)
		return "", "stage tip dropped: it referred to the prospect's activity"
	}
	return tip, ""
}

// cleanTip keeps only the first non-empty line and strips wrapping quotes.
func cleanTip(tip string) string {
	for _, line := range strings.Split(tip, "\n") {
		line = strings.TrimSpace(line)
		if line != "" {
			return strings.Trim(line, "\"'“”")
		}
	}
	return ""
}

func breaksToneRule(tip string) (string, bool) {
	lower := strings.ToLower(strings.ReplaceAll(tip, "’", "'"))
	for _, phrase := range bannedTipPhrases {
		if strings.Contains(lower, phrase) {
			return phrase, true
		}
	}
	return "", false
}

// insertTip puts the tip in place of {{stage_tip}}, or removes the
// placeholder (and its paragraph break) when there is no tip.
func insertTip(body, tip string) string {
	if tip != "" {
		return strings.Replace(body, stagePlaceholder, tip, 1)
	}
	body = strings.Replace(body, stagePlaceholder+"\n\n", "", 1)
	body = strings.Replace(body, "\n\n"+stagePlaceholder, "", 1)
	body = strings.Replace(body, " "+stagePlaceholder, "", 1) // tip inline after a sentence
	body = strings.Replace(body, stagePlaceholder, "", 1)
	return strings.TrimSpace(body)
}
