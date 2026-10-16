package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/uvini-wso2/plg-activity-service/internal/apim"
	"github.com/uvini-wso2/plg-activity-service/internal/classification"
)

func apimHit(action, location, minute string) apim.RawHit {
	return apim.RawHit{Source: apim.RawSource{
		ActionName: action,
		Request:    apim.RawRequest{Time: "2026-10-13T05:" + minute + ":00.000"},
		Metadata:   apim.RawMetadata{Location: location},
	}}
}

func TestAPIMGenerateEmail_MissingIdentifiers(t *testing.T) {
	mock := &mockAPIMClient{}
	classifier := &mockClassificationClient{}
	gen := &mockGenerator{}
	req := httptest.NewRequest(http.MethodGet, "/apim/generate-email?email=a@b.com", nil)
	rec := httptest.NewRecorder()

	APIMGenerateEmail(mock, classifier, gen)(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected status 400, got %d", rec.Code)
	}
}

func TestAPIMGenerateEmail_NoEmailAndNoUserEmailFound(t *testing.T) {
	mock := &mockAPIMClient{
		Response: apim.SearchResponse{Result: apim.HitsResult{Hits: []apim.RawHit{}, Total: 0}},
	}
	classifier := &mockClassificationClient{}
	gen := &mockGenerator{}
	req := httptest.NewRequest(http.MethodGet, "/apim/generate-email?company_id=company_456", nil)
	rec := httptest.NewRecorder()

	APIMGenerateEmail(mock, classifier, gen)(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected status 400, got %d", rec.Code)
	}
}

func TestAPIMGenerateEmail_ExcludedSkipsGeneration(t *testing.T) {
	mock := &mockAPIMClient{
		Response: apim.SearchResponse{Result: apim.HitsResult{Hits: []apim.RawHit{}, Total: 0}},
	}
	classifier := &mockClassificationClient{
		Response: classification.Response{Domain: "wso2.com", Category: classification.CategoryCorporate},
	}
	gen := &mockGenerator{Response: "should not be used"}
	req := httptest.NewRequest(http.MethodGet, "/apim/generate-email?company_id=company_456&email=a@wso2.com", nil)
	rec := httptest.NewRecorder()

	APIMGenerateEmail(mock, classifier, gen)(rec, req)

	var body map[string]interface{}
	json.Unmarshal(rec.Body.Bytes(), &body)

	if body["outcome"] != "PLG CS Excluded" {
		t.Errorf("expected outcome = PLG CS Excluded, got %v", body["outcome"])
	}
	for _, field := range []string{"template", "subject", "body"} {
		if _, exists := body[field]; exists {
			t.Errorf("expected NO %s field for an Excluded prospect", field)
		}
	}
}

// One test per template, using event sequences from the real test accounts.
func TestAPIMGenerateEmail_TemplateSelection(t *testing.T) {
	upToDeployPage := []apim.RawHit{
		apimHit(apim.ActionNameQuickStartSelectedProduct, "QS", "00"),
		apimHit(apim.ActionNameComponentCreatedStart, "QS", "00"),
		apimHit(apim.ActionNameQuickStartSelectedSource, "QS", "01"),
		apimHit(apim.ActionNameGatewayActivated, "", "02"),
	}
	completed := append(append([]apim.RawHit{}, upToDeployPage...),
		apimHit(apim.ActionNameComponentCreatedEnd, "QS", "03"),
		apimHit(apim.ActionNameComponentDeployed, "QS", "03"),
		apimHit(apim.ActionNameComponentTested, "QS", "04"),
	)

	cases := []struct {
		name         string
		hits         []apim.RawHit
		wantTemplate string
		wantClaude   bool
	}{
		{"completed (orgimalna)", completed, "completed", true},
		{"left at deploy page (org11ui)", upToDeployPage, "skipped_did_something", true},
		{"skipped, did nothing (org23wa)", []apim.RawHit{apimHit(apim.ActionNameQuickStartSkipped, "QS", "00")}, "skipped_did_nothing", false},
		{"skipped, built in console (orgui)", []apim.RawHit{
			apimHit(apim.ActionNameQuickStartSkipped, "QS", "00"),
			apimHit(apim.ActionNameComponentCreatedStart, "project-grid", "01"),
			apimHit(apim.ActionNameComponentCreatedEnd, "component-form", "02"),
			apimHit(apim.ActionNameComponentDeployed, "", "02"),
		}, "skipped_did_something", true},
		{"did nothing", []apim.RawHit{apimHit(apim.ActionNameLandingSignInSucceeded, "", "00")}, "did_nothing", false},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			mock := &mockAPIMClient{Response: apim.SearchResponse{Result: apim.HitsResult{Hits: c.hits, Total: len(c.hits)}}}
			classifier := &mockClassificationClient{
				Response: classification.Response{Domain: "acme.com", Category: classification.CategoryCorporate},
			}
			gen := &mockGenerator{Response: "A good next step for many teams is reviewing rate limits."}
			req := httptest.NewRequest(http.MethodGet, "/apim/generate-email?company_id=company_456&email=jane@acme.com", nil)
			rec := httptest.NewRecorder()

			APIMGenerateEmail(mock, classifier, gen)(rec, req)

			if rec.Code != http.StatusOK {
				t.Fatalf("expected status 200, got %d, body=%s", rec.Code, rec.Body.String())
			}
			var body map[string]interface{}
			json.Unmarshal(rec.Body.Bytes(), &body)

			if body["template"] != c.wantTemplate {
				t.Errorf("expected template = %s, got %v", c.wantTemplate, body["template"])
			}
			if subject, _ := body["subject"].(string); !strings.Contains(subject, "WSO2 API Platform") {
				t.Errorf("unexpected subject %v", body["subject"])
			}
			text, _ := body["body"].(string)
			if strings.Contains(text, "{{") {
				t.Errorf("leftover placeholder in body: %q", text)
			}
			if c.wantTemplate == "skipped_did_something" && !strings.Contains(text, "It appears you have already") {
				t.Errorf("expected the progress line in template 2: %q", text)
			}
			calledClaude := gen.LastCall.Template != ""
			if calledClaude != c.wantClaude {
				t.Errorf("generator called = %v, want %v", calledClaude, c.wantClaude)
			}
		})
	}
}

// With no email param, the earliest-seen user's email is used.
func TestAPIMGenerateEmail_UsesFirstSeenUserEmailWhenNoEmailGiven(t *testing.T) {
	mock := &mockAPIMClient{
		Response: apim.SearchResponse{
			Result: apim.HitsResult{
				Hits: []apim.RawHit{
					{
						Source: apim.RawSource{
							ActionName: apim.ActionNameGatewayActivated,
							Request:    apim.RawRequest{Time: "2026-09-14T08:30:00.000"},
							User:       apim.RawUser{Email: "jane@acme.com"},
						},
					},
				},
				Total: 1,
			},
		},
	}
	classifier := &mockClassificationClient{
		Response: classification.Response{Domain: "acme.com", Category: classification.CategoryCorporate},
	}
	gen := &mockGenerator{Response: "Hi"}
	req := httptest.NewRequest(http.MethodGet, "/apim/generate-email?company_id=company_456", nil)
	rec := httptest.NewRecorder()

	APIMGenerateEmail(mock, classifier, gen)(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d, body=%s", rec.Code, rec.Body.String())
	}
	if classifier.LastCall != "jane@acme.com" {
		t.Errorf("expected classifier called with the first-seen user's email, got %q", classifier.LastCall)
	}
}

func TestAPIMGenerateEmail_ClassificationError(t *testing.T) {
	mock := &mockAPIMClient{
		Response: apim.SearchResponse{Result: apim.HitsResult{Hits: []apim.RawHit{}, Total: 0}},
	}
	classifier := &mockClassificationClient{Err: errFake}
	gen := &mockGenerator{}
	req := httptest.NewRequest(http.MethodGet, "/apim/generate-email?company_id=company_456&email=a@b.com", nil)
	rec := httptest.NewRecorder()

	APIMGenerateEmail(mock, classifier, gen)(rec, req)

	if rec.Code != http.StatusBadGateway {
		t.Errorf("expected status 502, got %d", rec.Code)
	}
}

// CHANGED (2026-10-14): a generator failure no longer fails the request.
func TestAPIMGenerateEmail_GeneratorErrorStillReturnsEmail(t *testing.T) {
	hits := []apim.RawHit{
		apimHit(apim.ActionNameQuickStartSkipped, "QS", "00"),
		apimHit(apim.ActionNameComponentCreatedStart, "project-grid", "01"),
		apimHit(apim.ActionNameComponentCreatedEnd, "component-form", "02"),
	}
	mock := &mockAPIMClient{Response: apim.SearchResponse{Result: apim.HitsResult{Hits: hits, Total: len(hits)}}}
	classifier := &mockClassificationClient{
		Response: classification.Response{Domain: "acme.com", Category: classification.CategoryCorporate},
	}
	gen := &mockGenerator{Err: errFake}
	req := httptest.NewRequest(http.MethodGet, "/apim/generate-email?company_id=company_456&email=a@acme.com", nil)
	rec := httptest.NewRecorder()

	APIMGenerateEmail(mock, classifier, gen)(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", rec.Code)
	}
	var body map[string]interface{}
	json.Unmarshal(rec.Body.Bytes(), &body)
	if body["body"] == nil || body["note"] == nil {
		t.Errorf("expected a body and a note, got %v", body)
	}
}

// Follow-ups (2026-10-15): first_email_date switches to the follow-up
// templates, based only on activity after that date.
func TestAPIMGenerateEmail_FollowUp(t *testing.T) {
	cases := []struct {
		name         string
		hits         []apim.RawHit
		wantTemplate string
	}{
		{"activity after the first email", []apim.RawHit{
			apimHit(apim.ActionNameQuickStartSkipped, "QS", "00"),
			{Source: apim.RawSource{ActionName: apim.ActionNameComponentDeployed, Request: apim.RawRequest{Time: "2026-10-12T05:00:00.000"}}},
		}, "followup_did_something"},
		{"activity only before the first email", []apim.RawHit{
			{Source: apim.RawSource{ActionName: apim.ActionNameComponentDeployed, Request: apim.RawRequest{Time: "2026-10-05T05:00:00.000"}}},
		}, "followup_did_nothing"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			mock := &mockAPIMClient{Response: apim.SearchResponse{Result: apim.HitsResult{Hits: c.hits, Total: len(c.hits)}}}
			classifier := &mockClassificationClient{
				Response: classification.Response{Domain: "acme.com", Category: classification.CategoryCorporate},
			}
			gen := &mockGenerator{Response: "A good next step for many teams is reviewing rate limits."}
			req := httptest.NewRequest(http.MethodGet, "/apim/generate-email?company_id=company_456&email=jane@acme.com&first_email_date=2026-10-10", nil)
			rec := httptest.NewRecorder()

			APIMGenerateEmail(mock, classifier, gen)(rec, req)

			if rec.Code != http.StatusOK {
				t.Fatalf("expected status 200, got %d, body=%s", rec.Code, rec.Body.String())
			}
			var body map[string]interface{}
			json.Unmarshal(rec.Body.Bytes(), &body)
			if body["template"] != c.wantTemplate {
				t.Errorf("expected template = %s, got %v", c.wantTemplate, body["template"])
			}
		})
	}
}

func TestAPIMGenerateEmail_FollowUpBadDate(t *testing.T) {
	for _, date := range []string{"10-10-2026", "2026-13-01", "2999-01-01"} {
		mock := &mockAPIMClient{}
		classifier := &mockClassificationClient{}
		gen := &mockGenerator{}
		req := httptest.NewRequest(http.MethodGet, "/apim/generate-email?company_id=company_456&first_email_date="+date, nil)
		rec := httptest.NewRecorder()

		APIMGenerateEmail(mock, classifier, gen)(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Errorf("first_email_date=%s: expected status 400, got %d", date, rec.Code)
		}
	}
}
