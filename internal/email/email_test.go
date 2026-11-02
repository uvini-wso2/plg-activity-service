package email

import (
	"errors"
	"strings"
	"testing"
)

var testProgress = Progress{Done: "created and deployed an API", Next: "testing it with a test key"}

type fakeGen struct {
	tip      string
	err      error
	calls    int
	lastCall Prompt
}

func (f *fakeGen) Generate(p Prompt) (string, error) {
	f.calls++
	f.lastCall = p
	return f.tip, f.err
}

func TestSelect(t *testing.T) {
	cases := []struct {
		name    string
		product Product
		s       Signals
		want    TemplateID
	}{
		{"apim completed", ProductAPIM, Signals{Completed: true, HasActivity: true}, TemplateCompleted},
		{"apim skipped + activity", ProductAPIM, Signals{Skipped: true, HasActivity: true}, TemplateSkippedDidSomething},
		{"apim skipped, no activity", ProductAPIM, Signals{Skipped: true}, TemplateSkippedDidNothing},
		{"apim console-only fallback", ProductAPIM, Signals{HasActivity: true}, TemplateSkippedDidSomething},
		{"apim did nothing", ProductAPIM, Signals{}, TemplateDidNothing},
		{"asgardeo completed", ProductAsgardeo, Signals{Completed: true}, TemplateCompleted},
		{"asgardeo skipped never gets did-something", ProductAsgardeo, Signals{Skipped: true, HasActivity: true}, TemplateSkippedDidNothing},
		{"asgardeo did nothing", ProductAsgardeo, Signals{}, TemplateDidNothing},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := Select(c.product, c.s); got != c.want {
				t.Errorf("Select = %q, want %q", got, c.want)
			}
		})
	}
}

// Every template file loads, has a subject, and renders with no leftover
// placeholders for both products.
func TestAllTemplatesRender(t *testing.T) {
	ids := []TemplateID{TemplateCompleted, TemplateSkippedDidSomething, TemplateSkippedDidNothing, TemplateDidNothing, TemplateFollowUpDidSomething, TemplateFollowUpDidNothing}
	for _, product := range []Product{ProductAPIM, ProductAsgardeo} {
		for _, id := range ids {
			out, _, err := Render(product, id, testProgress, &fakeGen{tip: "A good next step for many teams is reviewing security policies."})
			if err != nil {
				t.Fatalf("%s/%s: %v", product, id, err)
			}
			if out.Subject == "" || out.Body == "" {
				t.Errorf("%s/%s: empty subject or body", product, id)
			}
			if strings.Contains(out.Subject+out.Body, "{{") {
				t.Errorf("%s/%s: leftover placeholder:\n%s", product, id, out.Body)
			}
		}
	}
}

func TestRender_DidNothing_Asgardeo(t *testing.T) {
	gen := &fakeGen{}
	out, note, err := Render(ProductAsgardeo, TemplateDidNothing, Progress{}, gen)
	if err != nil {
		t.Fatal(err)
	}
	want := "Hi there,\n\n" +
		"I wanted to follow up on your recent sign-up for Asgardeo and see how your setup is progressing.\n\n" +
		"If you are currently configuring the platform or testing an integration, I can assist with the technical aspects, including authentication flows, application configuration, identity providers, APIs, or any requirements specific to your use case.\n\n" +
		"If you have any questions or encounter anything unexpected, please reply to this email with the details and I will be happy to help.\n\n" +
		"Best regards,"
	if out.Body != want {
		t.Errorf("body mismatch:\n got: %q\nwant: %q", out.Body, want)
	}
	if out.Subject != "Checking in on your Asgardeo setup" {
		t.Errorf("subject = %q", out.Subject)
	}
	if gen.calls != 0 || note != "" {
		t.Errorf("fixed templates must not call Claude (calls=%d, note=%q)", gen.calls, note)
	}
}

func TestRender_TipInserted(t *testing.T) {
	gen := &fakeGen{tip: "  \"A good next step for many teams is adding security policies.\"\n"}
	out, note, err := Render(ProductAPIM, TemplateCompleted, testProgress, gen)
	if err != nil {
		t.Fatal(err)
	}
	if note != "" {
		t.Errorf("unexpected note %q", note)
	}
	if !strings.Contains(out.Body, "\n\nA good next step for many teams is adding security policies.\n\n") {
		t.Errorf("tip not inserted cleanly:\n%s", out.Body)
	}
	if gen.lastCall.Product != "WSO2 API Platform" || gen.lastCall.Stage == "" ||
		gen.lastCall.LastStep != testProgress.Done || gen.lastCall.NextStep != testProgress.Next {
		t.Errorf("unexpected prompt: %+v", gen.lastCall)
	}
}

func TestRender_NoKeyUsesFixedStageTip(t *testing.T) {
	out, note, err := Render(ProductAPIM, TemplateCompleted, testProgress, &fakeGen{err: ErrNoAPIKey})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(note, "ANTHROPIC_API_KEY") {
		t.Errorf("expected a clear note about the missing key, got %q", note)
	}
	want := "It appears you have already created and deployed an API. A natural next step would be testing it with a test key, and I would be happy to help you with that."
	if !strings.Contains(out.Body, want) {
		t.Errorf("expected the fixed stage tip:\n%s", out.Body)
	}
}

// Mentioning steps is allowed, but surveillance wording is replaced by the
// fixed sentence.
func TestRender_SurveillanceWordingReplaced(t *testing.T) {
	out, note, err := Render(ProductAPIM, TemplateSkippedDidSomething, testProgress, &fakeGen{tip: "I noticed you deployed your API, so try rate limits."})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.Body, "noticed") || !strings.Contains(out.Body, "It appears you have already") {
		t.Errorf("expected the fixed stage tip instead of surveillance wording:\n%s", out.Body)
	}
	if note == "" {
		t.Error("expected a note explaining the replaced tip")
	}
}

// Claude's tip may mention the user's steps (mentor feedback, 2026-10-16).
func TestRender_TipMayMentionSteps(t *testing.T) {
	tip := "It appears you have already created and deployed an API. Testing it with a test key is a good next step, and I would be glad to help."
	out, note, _ := Render(ProductAPIM, TemplateCompleted, testProgress, &fakeGen{tip: tip})
	if !strings.Contains(out.Body, tip) || note != "" {
		t.Errorf("expected Claude's tip to be used:\nbody=%s\nnote=%q", out.Body, note)
	}
}

func TestRender_GeneratorErrorStillReturnsEmail(t *testing.T) {
	out, note, err := Render(ProductAsgardeo, TemplateCompleted, testProgress, &fakeGen{err: errors.New("boom")})
	if err != nil || out.Body == "" || note == "" {
		t.Errorf("expected email with note, got err=%v note=%q", err, note)
	}
}

func TestClient_NoAPIKey(t *testing.T) {
	_, err := NewClient(Config{}).Generate(Prompt{})
	if !errors.Is(err, ErrNoAPIKey) {
		t.Errorf("expected ErrNoAPIKey, got %v", err)
	}
}

func TestRender_SkippedDidSomething_UsesProgress(t *testing.T) {
	out, _, err := Render(ProductAPIM, TemplateSkippedDidSomething, testProgress, &fakeGen{})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.Body, "It appears you have already created and deployed an API. A natural next step would be testing it with a test key") {
		t.Errorf("progress not filled in:\n%s", out.Body)
	}
	if !strings.Contains(out.Body, "convenient time tomorrow") {
		t.Errorf("expected the call request in the closing line:\n%s", out.Body)
	}
}

func TestRender_MissingProgressFails(t *testing.T) {
	if _, _, err := Render(ProductAPIM, TemplateSkippedDidSomething, Progress{}, &fakeGen{}); err == nil {
		t.Error("expected an error when a progress template gets no progress details")
	}
}

// Without Claude, the follow-up still gets the fixed stage tip.
func TestRender_FollowUpFixedTip(t *testing.T) {
	out, _, err := Render(ProductAsgardeo, TemplateFollowUpDidSomething, testProgress, &fakeGen{err: ErrNoAPIKey})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.Body, "{{") || !strings.Contains(out.Body, "It appears you have already") {
		t.Errorf("expected the fixed stage tip in the follow-up:\n%q", out.Body)
	}
}

// Select (first emails) never returns a follow-up template.
func TestSelect_NeverPicksFollowUps(t *testing.T) {
	for _, s := range []Signals{{}, {Completed: true}, {Skipped: true}, {Skipped: true, HasActivity: true}, {HasActivity: true}} {
		id := Select(ProductAPIM, s)
		if id == TemplateFollowUpDidSomething || id == TemplateFollowUpDidNothing {
			t.Errorf("Select picked a follow-up template for %+v", s)
		}
	}
}

func TestSelectFollowUp(t *testing.T) {
	if SelectFollowUp(true) != TemplateFollowUpDidSomething || SelectFollowUp(false) != TemplateFollowUpDidNothing {
		t.Error("SelectFollowUp picked the wrong template")
	}
}

// Every email is written as one person: no "our team", "we" or "us".
func TestTemplates_FirstPersonOnly(t *testing.T) {
	ids := []TemplateID{TemplateCompleted, TemplateSkippedDidSomething, TemplateSkippedDidNothing, TemplateDidNothing, TemplateFollowUpDidSomething, TemplateFollowUpDidNothing}
	for _, id := range ids {
		raw, err := loadTemplate(id)
		if err != nil {
			t.Fatal(err)
		}
		lower := " " + strings.ToLower(raw.Body) + " "
		for _, word := range []string{"our team", " we ", " we'll", " us ", " us."} {
			if strings.Contains(lower, word) {
				t.Errorf("%s uses %q; templates should use \"I\"", id, strings.TrimSpace(word))
			}
		}
	}
}

// Each template has its own technical-help subject (2026-10-16).
func TestSubjects(t *testing.T) {
	want := map[TemplateID]string{
		TemplateCompleted:            "Recommended next steps for your WSO2 API Platform setup",
		TemplateSkippedDidSomething:  "Assistance with your WSO2 API Platform trial",
		TemplateSkippedDidNothing:    "Support with configuring WSO2 API Platform",
		TemplateDidNothing:           "Checking in on your WSO2 API Platform setup",
		TemplateFollowUpDidSomething: "Follow-up on your WSO2 API Platform progress",
		TemplateFollowUpDidNothing:   "Follow-up regarding your WSO2 API Platform setup",
	}
	for id, subject := range want {
		out, _, err := Render(ProductAPIM, id, testProgress, &fakeGen{})
		if err != nil {
			t.Fatal(err)
		}
		if out.Subject != subject {
			t.Errorf("%s: subject = %q, want %q", id, out.Subject, subject)
		}
	}
}

// Template 3 suits both users who only pressed Skip and users who stopped
// halfway, and tells each product's users how to go through the setup.
func TestRender_SkippedDidNothing_ResumeHint(t *testing.T) {
	asg, _, _ := Render(ProductAsgardeo, TemplateSkippedDidNothing, Progress{}, &fakeGen{})
	if !strings.Contains(asg.Body, "reopen the onboarding guide") {
		t.Errorf("Asgardeo hint missing:\n%s", asg.Body)
	}
	apimOut, _, _ := Render(ProductAPIM, TemplateSkippedDidNothing, Progress{}, &fakeGen{})
	if !strings.Contains(apimOut.Body, "follow the same steps from the console") {
		t.Errorf("API Platform hint missing:\n%s", apimOut.Body)
	}
	if strings.Contains(asg.Body+apimOut.Body, "left off") {
		t.Error("template 3 must not assume the user started the guided setup")
	}
}

// Upstream error details stay in the logs; the note returned to the caller
// is a fixed message (threat model, 2026-10-20).
func TestRender_NoteHidesUpstreamError(t *testing.T) {
	_, note, _ := Render(ProductAPIM, TemplateCompleted, testProgress, &fakeGen{err: errors.New("anthropic returned status 401: {secret detail}")})
	if strings.Contains(note, "secret detail") || strings.Contains(note, "401") {
		t.Errorf("note leaks upstream error: %q", note)
	}
}
