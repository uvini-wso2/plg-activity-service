package email

import (
	"errors"
	"strings"
	"testing"
)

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
	ids := []TemplateID{TemplateCompleted, TemplateSkippedDidSomething, TemplateSkippedDidNothing, TemplateDidNothing}
	for _, product := range []Product{ProductAPIM, ProductAsgardeo} {
		for _, id := range ids {
			out, _, err := Render(product, id, &fakeGen{tip: "A good next step for many teams is reviewing security policies."})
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

func TestRender_DidNothing_AsgardeoMatchesMentorSample(t *testing.T) {
	gen := &fakeGen{}
	out, note, err := Render(ProductAsgardeo, TemplateDidNothing, gen)
	if err != nil {
		t.Fatal(err)
	}
	want := "I wanted to reach out and see how your Asgardeo setup is going.\n\n" +
		"If you're currently working through the configuration or testing an integration, our team can help with the technical side of things, whether that's authentication flows, application configuration, identity providers, APIs, or something specific to your use case.\n\n" +
		"If you have a question or have run into something that doesn't look right, just reply to this email with the details. We'll be happy to take a look."
	if out.Body != want {
		t.Errorf("body mismatch:\n got: %q\nwant: %q", out.Body, want)
	}
	if out.Subject != "Getting started with Asgardeo" {
		t.Errorf("subject = %q", out.Subject)
	}
	if gen.calls != 0 || note != "" {
		t.Errorf("fixed templates must not call Claude (calls=%d, note=%q)", gen.calls, note)
	}
}

func TestRender_TipInserted(t *testing.T) {
	gen := &fakeGen{tip: "  \"A good next step for many teams is adding security policies.\"\n"}
	out, note, err := Render(ProductAPIM, TemplateCompleted, gen)
	if err != nil {
		t.Fatal(err)
	}
	if note != "" {
		t.Errorf("unexpected note %q", note)
	}
	if !strings.Contains(out.Body, "\n\nA good next step for many teams is adding security policies.\n\n") {
		t.Errorf("tip not inserted cleanly:\n%s", out.Body)
	}
	if gen.lastCall.Product != "WSO2 API Platform" || gen.lastCall.Stage == "" {
		t.Errorf("unexpected prompt: %+v", gen.lastCall)
	}
}

func TestRender_NoKeyStillReturnsEmail(t *testing.T) {
	out, note, err := Render(ProductAPIM, TemplateCompleted, &fakeGen{err: ErrNoAPIKey})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(note, "ANTHROPIC_API_KEY") {
		t.Errorf("expected a clear note about the missing key, got %q", note)
	}
	if strings.Contains(out.Body, "{{") || strings.Contains(out.Body, "\n\n\n") {
		t.Errorf("tip paragraph not removed cleanly:\n%q", out.Body)
	}
}

func TestRender_TipThatRevealsActivityIsDropped(t *testing.T) {
	out, note, err := Render(ProductAPIM, TemplateSkippedDidSomething, &fakeGen{tip: "I noticed you deployed your API, so try rate limits."})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.Body, "noticed") {
		t.Errorf("tip that reveals activity must be dropped:\n%s", out.Body)
	}
	if note == "" {
		t.Error("expected a note explaining the dropped tip")
	}
}

func TestRender_GeneratorErrorStillReturnsEmail(t *testing.T) {
	out, note, err := Render(ProductAsgardeo, TemplateCompleted, &fakeGen{err: errors.New("boom")})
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
