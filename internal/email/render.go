package email

import (
	"errors"
	"fmt"
	"log/slog"
	"strings"
)

// stageDescriptions tell Claude which situation the email is for.
var stageDescriptions = map[TemplateID]string{
	TemplateCompleted:            "finished the guided setup and is moving on to their own use case",
	TemplateSkippedDidSomething:  "is setting things up on their own, outside the guided setup",
	TemplateFollowUpDidSomething: "has kept working since an earlier email",
}

// bannedTipPhrases: wording that sounds like surveillance. Mentioning the
// prospect's steps is allowed (mentor feedback, 2026-10-16), but saying
// how we know them is not. A tip with any of these is replaced by the
// fixed sentence.
var bannedTipPhrases = []string{
	"i saw", "i noticed", "i can see", "i could see",
	"we saw", "we noticed", "we can see", "we could see",
	"tracked", "tracking", "monitored", "monitoring",
}

// Render builds the email for a template. Templates with {{stage_tip}} need
// the prospect's progress (last step + next step); Claude words it, and if
// Claude is unavailable (e.g. no API key), fails, or uses banned wording, a
// fixed sentence built from the same progress is used instead, with a note.
func Render(product Product, id TemplateID, progress Progress, gen Generator) (Email, string, error) {
	fill, ok := productFillIns[product]
	if !ok {
		return Email{}, "", fmt.Errorf("unknown product %q", product)
	}
	raw, err := loadTemplate(id)
	if err != nil {
		return Email{}, "", err
	}

	subject := fillFixed(raw.Subject, fill)
	body := fillFixed(raw.Body, fill)

	var note string
	if strings.Contains(body, stagePlaceholder) {
		if progress.Done == "" || progress.Next == "" {
			return Email{}, "", fmt.Errorf("template %q needs progress details, but none were given", id)
		}
		tip, tipNote := stageTip(id, fill, progress, gen)
		note = tipNote
		body = strings.Replace(body, stagePlaceholder, tip, 1)
	}

	if strings.Contains(subject+body, "{{") {
		return Email{}, "", fmt.Errorf("template %q has an unfilled placeholder", id)
	}

	return Email{Template: id, Subject: subject, Body: body}, note, nil
}

// fixedStageTip is the stage tip without Claude: the same facts, fixed wording.
func fixedStageTip(p Progress) string {
	return fmt.Sprintf("It appears you have already %s. A natural next step would be %s, and I would be happy to help you with that.", p.Done, p.Next)
}

func stageTip(id TemplateID, fill FillIns, progress Progress, gen Generator) (string, string) {
	fallback := fixedStageTip(progress)
	if gen == nil {
		return fallback, "next-step message written without Claude: no generator configured"
	}
	tip, err := gen.Generate(Prompt{
		Template:   id,
		Product:    fill.ProductName,
		Stage:      stageDescriptions[id],
		LastStep:   progress.Done,
		NextStep:   progress.Next,
		HelpTopics: fill.HelpTopics,
	})
	if err != nil {
		// The full error goes to the logs only. The note in the API response
		// is a fixed message, so upstream error details never reach the
		// caller (threat model, 2026-10-20).
		slog.Warn("stage tip generation failed; using the fixed sentence", "template", id, "error", err)
		if errors.Is(err, ErrNoAPIKey) {
			return fallback, "next-step message written without Claude: ANTHROPIC_API_KEY is not configured"
		}
		return fallback, "next-step message written without Claude: generation is currently unavailable"
	}
	tip = cleanTip(tip)
	if tip == "" {
		return fallback, "next-step message written without Claude: empty response"
	}
	if phrase, bad := breaksToneRule(tip); bad {
		slog.Warn("Claude's stage tip used surveillance wording; using the fixed sentence", "template", id, "phrase", phrase)
		return fallback, "next-step message written without Claude: the generated tip used wording like \"" + phrase + "\""
	}
	return tip, ""
}

// cleanTip joins the tip into one paragraph and strips wrapping quotes.
func cleanTip(tip string) string {
	tip = strings.Join(strings.Fields(tip), " ")
	return strings.Trim(tip, "\"'“”")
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
