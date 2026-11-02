package handler

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/uvini-wso2/plg-activity-service/internal/apim"
	"github.com/uvini-wso2/plg-activity-service/internal/classification"
	"github.com/uvini-wso2/plg-activity-service/internal/email"
	"github.com/uvini-wso2/plg-activity-service/internal/moesif"
)

// Tests for the merged /validate and /generate-email routes (2026-10-23).
// They use their own small mocks that count calls, so they can check that
// Moesif is NOT called for prospects excluded by email alone.

type routeAsgardeoClient struct {
	resp  moesif.SearchResponse
	err   error
	calls int
}

func (c *routeAsgardeoClient) Search(moesif.FilterCriteria) (moesif.SearchResponse, error) {
	c.calls++
	return c.resp, c.err
}

type routeAPIMClient struct {
	resp     apim.SearchResponse
	err      error
	calls    int
	criteria apim.FilterCriteria
}

func (c *routeAPIMClient) Search(criteria apim.FilterCriteria) (apim.SearchResponse, error) {
	c.calls++
	c.criteria = criteria
	return c.resp, c.err
}

type routeClassifier struct {
	resp  classification.Response
	err   error
	calls int
}

func (c *routeClassifier) Classify(string) (classification.Response, error) {
	c.calls++
	return c.resp, c.err
}

type routeGenerator struct{}

func (routeGenerator) Generate(email.Prompt) (string, error) {
	return "A good next step for many teams is reviewing rate limits.", nil
}

type routeFixture struct {
	asg        *routeAsgardeoClient
	apimClient *routeAPIMClient
	classifier *routeClassifier
	products   Products
}

func newRouteFixture(category, domain string) *routeFixture {
	f := &routeFixture{
		asg:        &routeAsgardeoClient{},
		apimClient: &routeAPIMClient{},
		classifier: &routeClassifier{resp: classification.Response{Domain: domain, Category: category}},
	}
	f.products = Products{"asgardeo": AsgardeoSource(f.asg, DefaultOnboardingWindow), "apim": APIMSource(f.apimClient, DefaultOnboardingWindow)}
	return f
}

func (f *routeFixture) moesifCalls() int { return f.asg.calls + f.apimClient.calls }

func (f *routeFixture) validate(t *testing.T, query string) (*httptest.ResponseRecorder, map[string]any) {
	t.Helper()
	rec := httptest.NewRecorder()
	Validate(f.products, f.classifier)(rec, httptest.NewRequest(http.MethodGet, "/validate?"+query, nil))
	var body map[string]any
	json.Unmarshal(rec.Body.Bytes(), &body)
	return rec, body
}

func (f *routeFixture) generate(t *testing.T, query string) (*httptest.ResponseRecorder, map[string]any) {
	t.Helper()
	rec := httptest.NewRecorder()
	GenerateEmail(f.products, f.classifier, routeGenerator{})(rec, httptest.NewRequest(http.MethodGet, "/generate-email?"+query, nil))
	var body map[string]any
	json.Unmarshal(rec.Body.Bytes(), &body)
	return rec, body
}

func TestValidate_ProductRequired(t *testing.T) {
	f := newRouteFixture(classification.CategoryCorporate, "acme.com")
	for _, q := range []string{"company_id=c1", "product=agent&company_id=c1"} {
		rec, _ := f.validate(t, q)
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "apim, asgardeo") {
			t.Errorf("%s: expected 400 listing the products, got %d %s", q, rec.Code, rec.Body.String())
		}
	}
	if f.moesifCalls() != 0 || f.classifier.calls != 0 {
		t.Error("no upstream call expected for a bad product")
	}
}

func TestValidate_ProductPicksTheRightMoesifKey(t *testing.T) {
	f := newRouteFixture(classification.CategoryCorporate, "acme.com")
	f.validate(t, "product=APIM&company_id=c1&email=jane@acme.com")
	if f.apimClient.calls != 1 || f.asg.calls != 0 {
		t.Errorf("product=APIM should use only the API Platform client (apim=%d, asgardeo=%d)", f.apimClient.calls, f.asg.calls)
	}
	f.validate(t, "product=asgardeo&company_id=c1&email=jane@acme.com")
	if f.asg.calls != 1 {
		t.Errorf("product=asgardeo should use the Asgardeo client (asgardeo=%d)", f.asg.calls)
	}
}

// Milestone 01: disposable, WSO2 and provider_testing emails stop before Moesif.
func TestValidate_ExcludedByEmailSkipsMoesif(t *testing.T) {
	cases := []struct {
		name, category, domain, tag string
	}{
		{"disposable", classification.CategoryDisposable, "temp.io", "Disposable Domain"},
		{"wso2", classification.CategoryCorporate, "wso2.com", "WSO2 Domain"},
		{"test address counts as disposable", "provider_testing", "gmail.com", "Disposable Domain"},
		{"invalid address counts as disposable", "invalid", "bad", "Disposable Domain"},
	}
	for _, c := range cases {
		for _, product := range []string{"asgardeo", "apim"} {
			t.Run(c.name+"/"+product, func(t *testing.T) {
				f := newRouteFixture(c.category, c.domain)
				rec, body := f.validate(t, "product="+product+"&company_id=c1&email=x@"+c.domain)
				if rec.Code != http.StatusOK {
					t.Fatalf("expected 200, got %d", rec.Code)
				}
				pf := portalFields(body)
				tags, _ := pf["Tags"].([]any)
				if pf["Outcome"] != "PLG CS Excluded" || len(tags) != 1 || tags[0] != c.tag {
					t.Errorf("got Outcome=%v Tags=%v, want Excluded / %s", pf["Outcome"], tags, c.tag)
				}
				if f.moesifCalls() != 0 {
					t.Error("Moesif must not be called for a prospect excluded by email")
				}
				if _, present := pf["Initial Activity Level"]; present {
					t.Error("no onboarding fields expected when Moesif was not called")
				}
				want := "Disposable"
				if c.tag == "WSO2 Domain" {
					want = "Corporate"
				}
				if pf["Email Classification"] != want {
					t.Errorf("Email Classification = %v, want %s (always returned)", pf["Email Classification"], want)
				}
			})
		}
	}
}

// Milestone 02: a corporate email is classified first, then activity is read.
func TestValidate_CorporateReadsActivity(t *testing.T) {
	f := newRouteFixture(classification.CategoryCorporate, "acme.com")
	rec, body := f.validate(t, "product=apim&company_id=c1&email=jane@acme.com")
	if rec.Code != http.StatusOK || portalFields(body)["Outcome"] != "PLG CS Eligible" || body["product"] != "apim" {
		t.Fatalf("got %d %v", rec.Code, body)
	}
	if portalFields(body)["Email Classification"] != "Corporate" {
		t.Errorf("Email Classification = %v, want Corporate", portalFields(body)["Email Classification"])
	}
	for _, field := range []string{"email", "domain", "lastActivity", "outcome", "tags", "emailClassification"} {
		if _, present := body[field]; present {
			t.Errorf("%s was removed from /validate (2026-11-02)", field)
		}
	}
	if f.apimClient.calls != 1 || f.classifier.calls != 1 {
		t.Errorf("expected one Moesif call and one classification (moesif=%d, classify=%d)", f.apimClient.calls, f.classifier.calls)
	}
	if _, present := body["activity"]; present {
		t.Error("the full activity list belongs to /activity, not /validate")
	}
	fields := portalFields(body)
	if fields["Initial Activity Level"] != "Unknown" || fields["Onboarding Status"] != "Unknown" {
		t.Errorf("expected portalFields for an account with no events (Unknown), got %v", body["portalFields"])
	}
}

// product, company_id and email are all required (mentor decision,
// 2026-10-26); a missing one returns 400 before any upstream call.
func TestValidate_RequiredParams(t *testing.T) {
	for _, q := range []string{
		"product=apim&email=jane@acme.com",
		"product=apim&company_id=c1",
		"product=apim&user_id=u1&email=jane@acme.com",
	} {
		f := newRouteFixture(classification.CategoryCorporate, "acme.com")
		rec, _ := f.validate(t, q)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("%s: expected 400, got %d", q, rec.Code)
		}
		if f.moesifCalls() != 0 || f.classifier.calls != 0 {
			t.Errorf("%s: no upstream call expected", q)
		}
	}
}

func TestValidate_UpstreamErrors(t *testing.T) {
	f := newRouteFixture(classification.CategoryCorporate, "acme.com")
	f.classifier.err = errors.New("boom")
	if rec, _ := f.validate(t, "product=apim&company_id=c1&email=jane@acme.com"); rec.Code != http.StatusBadGateway {
		t.Errorf("classification failure: expected 502, got %d", rec.Code)
	}
	if f.moesifCalls() != 0 {
		t.Error("Moesif should not be called when classification fails first")
	}

	f = newRouteFixture(classification.CategoryCorporate, "acme.com")
	f.apimClient.err = errors.New("boom")
	if rec, _ := f.validate(t, "product=apim&company_id=c1&email=jane@acme.com"); rec.Code != http.StatusBadGateway {
		t.Errorf("Moesif failure: expected 502, got %d", rec.Code)
	}
}

func TestGenerateEmail_ExcludedSkipsMoesifAndDraft(t *testing.T) {
	f := newRouteFixture(classification.CategoryDisposable, "temp.io")
	rec, body := f.generate(t, "product=apim&company_id=c1&email=x@temp.io")
	if rec.Code != http.StatusOK || body["note"] != "email generation skipped for Excluded prospects" {
		t.Fatalf("got %d %v", rec.Code, body)
	}
	for _, field := range []string{"outcome", "tags"} {
		if _, present := body[field]; present {
			t.Errorf("%s belongs to /validate, not /generate-email (2026-11-02)", field)
		}
	}
	if _, present := body["template"]; present {
		t.Error("no draft expected for an Excluded prospect")
	}
	if f.moesifCalls() != 0 {
		t.Error("Moesif must not be called for a prospect excluded by email")
	}
}

func TestGenerateEmail_FirstEmailDraft(t *testing.T) {
	f := newRouteFixture(classification.CategoryCorporate, "acme.com")
	rec, body := f.generate(t, "product=asgardeo&company_id=c1&email=jane@acme.com")
	if rec.Code != http.StatusOK {
		t.Fatalf("got %d %v", rec.Code, body)
	}
	if _, present := body["product"]; present {
		t.Error("product was removed from /generate-email (2026-11-02)")
	}
	if body["template"] != "No activity" || body["subject"] == "" || body["body"] == "" {
		t.Errorf("expected a did_nothing draft for an account with no activity, got %v", body)
	}
}

func TestGenerateEmail_FollowUpUsesActivitySinceFirstEmail(t *testing.T) {
	cases := []struct {
		name, eventTime, want string
	}{
		{"activity after the first email", "2026-10-12T05:00:00.000", "Follow-up, new activity"},
		{"activity only before the first email", "2026-10-05T05:00:00.000", "Follow-up, no new activity"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newRouteFixture(classification.CategoryCorporate, "acme.com")
			f.apimClient.resp = apim.SearchResponse{Result: apim.HitsResult{
				Hits:  []apim.RawHit{{Source: apim.RawSource{ActionName: apim.ActionNameComponentDeployed, Request: apim.RawRequest{Time: c.eventTime}}}},
				Total: 1,
			}}
			rec, body := f.generate(t, "product=apim&company_id=c1&email=jane@acme.com&first_email_date=2026-10-10")
			if rec.Code != http.StatusOK || body["template"] != c.want {
				t.Errorf("expected template %s, got %d %v", c.want, rec.Code, body)
			}
		})
	}
}

func TestGenerateEmail_BadFirstEmailDate(t *testing.T) {
	for _, date := range []string{"10-10-2026", "2026-13-01", "2999-01-01"} {
		f := newRouteFixture(classification.CategoryCorporate, "acme.com")
		rec, _ := f.generate(t, "product=apim&company_id=c1&email=jane@acme.com&first_email_date="+date)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("first_email_date=%s: expected 400, got %d", date, rec.Code)
		}
		if f.moesifCalls() != 0 || f.classifier.calls != 0 {
			t.Errorf("first_email_date=%s: no upstream call expected", date)
		}
	}
}

func TestActivity_ReturnsFullListWithoutClassifying(t *testing.T) {
	f := newRouteFixture(classification.CategoryCorporate, "acme.com")
	rec := httptest.NewRecorder()
	Activity(f.products)(rec, httptest.NewRequest(http.MethodGet, "/activity?product=apim&company_id=c1", nil))
	var body map[string]any
	json.Unmarshal(rec.Body.Bytes(), &body)
	if rec.Code != http.StatusOK || body["product"] != "apim" {
		t.Fatalf("got %d %v", rec.Code, body)
	}
	if _, present := body["activity"]; !present {
		t.Error("expected the activity list")
	}
	if f.apimClient.calls != 1 || f.classifier.calls != 0 {
		t.Errorf("expected one Moesif call and no classification (moesif=%d, classify=%d)", f.apimClient.calls, f.classifier.calls)
	}

	rec = httptest.NewRecorder()
	Activity(f.products)(rec, httptest.NewRequest(http.MethodGet, "/activity?company_id=c1", nil))
	if rec.Code != http.StatusBadRequest {
		t.Errorf("missing product: expected 400, got %d", rec.Code)
	}
}

// Validation looks only at the first days after sign-up: building in the
// console a week later must not change the portal fields (2026-10-23).
func TestValidate_UsesOnlyTheOnboardingWindow(t *testing.T) {
	f := newRouteFixture(classification.CategoryCorporate, "acme.com")
	f.apimClient.resp = apim.SearchResponse{Result: apim.HitsResult{Hits: []apim.RawHit{
		{Source: apim.RawSource{ActionName: apim.ActionNameLandingSignInSucceeded, Request: apim.RawRequest{Time: "2026-10-13T05:00:00.000"}}},
		{Source: apim.RawSource{ActionName: apim.ActionNameComponentDeployed, Metadata: apim.RawMetadata{Location: "component-form"}, Request: apim.RawRequest{Time: "2026-10-20T05:00:00.000"}}},
	}, Total: 2}}
	_, body := f.validate(t, "product=apim&company_id=c1&email=jane@acme.com")
	fields := portalFields(body)
	if fields["Initial Activity Level"] != "None" {
		t.Errorf("activity 7 days after sign-up should be ignored (want None), got %v", body["portalFields"])
	}
}

// Follow-ups still see activity after the onboarding window.
func TestGenerateEmail_FollowUpSeesActivityAfterTheWindow(t *testing.T) {
	f := newRouteFixture(classification.CategoryCorporate, "acme.com")
	f.apimClient.resp = apim.SearchResponse{Result: apim.HitsResult{Hits: []apim.RawHit{
		{Source: apim.RawSource{ActionName: apim.ActionNameLandingSignInSucceeded, Request: apim.RawRequest{Time: "2026-10-01T05:00:00.000"}}},
		{Source: apim.RawSource{ActionName: apim.ActionNameComponentDeployed, Request: apim.RawRequest{Time: "2026-10-12T05:00:00.000"}}},
	}, Total: 2}}
	_, body := f.generate(t, "product=apim&company_id=c1&email=jane@acme.com&first_email_date=2026-10-10")
	if body["template"] != "Follow-up, new activity" {
		t.Errorf("follow-up should see activity after the onboarding window, got %v", body["template"])
	}
}

// An unknown classification is not excluded: activity decides (Monitored
// here, with no meaningful activity), and it is returned as "unknown".
func TestValidate_UnknownEmailIsMonitored(t *testing.T) {
	f := newRouteFixture("unknown", "odd.io")
	_, body := f.validate(t, "product=apim&company_id=c1&email=x@odd.io")
	if pf := portalFields(body); pf["Outcome"] != "PLG CS Monitored" || pf["Email Classification"] != "Unknown" {
		t.Errorf("got Outcome=%v Email Classification=%v, want Monitored / Unknown", pf["Outcome"], pf["Email Classification"])
	}
	if f.apimClient.calls != 1 {
		t.Error("an unknown email should still be looked up in Moesif")
	}
}

// portalFields returns the /validate response's portalFields block, keyed by
// the CSM PLG portal's field names (2026-11-02).
func portalFields(body map[string]any) map[string]any {
	pf, _ := body["portalFields"].(map[string]any)
	if pf == nil {
		return map[string]any{}
	}
	return pf
}

// Validation and first emails read only the onboarding window; a follow-up
// reads the full history from sign-up (2026-11-02).
func TestSearchWindowPerRequest(t *testing.T) {
	f := newRouteFixture(classification.CategoryCorporate, "acme.com")
	f.validate(t, "product=apim&company_id=c1&email=jane@acme.com")
	if f.apimClient.criteria.Window != DefaultOnboardingWindow || f.apimClient.criteria.From != "-90d" {
		t.Errorf("validate: want the onboarding window over a -90d lookback, got %+v", f.apimClient.criteria)
	}
	f.generate(t, "product=apim&company_id=c1&email=jane@acme.com")
	if f.apimClient.criteria.Window != DefaultOnboardingWindow {
		t.Errorf("first email: want the onboarding window, got %v", f.apimClient.criteria.Window)
	}
	f.generate(t, "product=apim&company_id=c1&email=jane@acme.com&first_email_date=2026-10-10")
	if f.apimClient.criteria.Window != 0 {
		t.Errorf("follow-up: want the full history (no window), got %v", f.apimClient.criteria.Window)
	}
}
