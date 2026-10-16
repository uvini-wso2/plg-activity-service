package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/uvini-wso2/plg-activity-service/internal/classification"
	"github.com/uvini-wso2/plg-activity-service/internal/moesif"
)

func TestGenerateEmail_MissingIdentifiers(t *testing.T) {
	mock := &mockMoesifClient{}
	classifier := &mockClassificationClient{}
	gen := &mockGenerator{}
	req := httptest.NewRequest(http.MethodGet, "/asgardeo/generate-email?email=a@b.com", nil)
	rec := httptest.NewRecorder()

	GenerateEmail(mock, classifier, gen)(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected status 400, got %d", rec.Code)
	}
}

func TestGenerateEmail_NoEmailAndNoAccountOwnerEmail(t *testing.T) {
	mock := &mockMoesifClient{
		Response: moesif.SearchResponse{Result: moesif.HitsResult{Hits: []moesif.RawHit{}, Total: 0}},
	}
	classifier := &mockClassificationClient{}
	gen := &mockGenerator{}
	req := httptest.NewRequest(http.MethodGet, "/asgardeo/generate-email?company_id=company_456", nil)
	rec := httptest.NewRecorder()

	GenerateEmail(mock, classifier, gen)(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected status 400, got %d", rec.Code)
	}
}

func TestGenerateEmail_ExcludedSkipsGeneration(t *testing.T) {
	mock := &mockMoesifClient{
		Response: moesif.SearchResponse{Result: moesif.HitsResult{Hits: []moesif.RawHit{}, Total: 0}},
	}
	classifier := &mockClassificationClient{
		Response: classification.Response{Domain: "wso2.com", Category: classification.CategoryCorporate},
	}
	gen := &mockGenerator{Response: "should not be used"}
	req := httptest.NewRequest(http.MethodGet, "/asgardeo/generate-email?company_id=company_456&email=a@wso2.com", nil)
	rec := httptest.NewRecorder()

	GenerateEmail(mock, classifier, gen)(rec, req)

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
	if gen.LastCall.Template != "" {
		t.Error("expected the generator NOT to be called for an Excluded prospect")
	}
}

// One onboarding step done, then left: "left halfway" counts as skipped,
// so the fixed "skipped, did nothing" template is used and Claude is not
// called at all.
func TestGenerateEmail_LeftHalfwayUsesSkippedTemplate(t *testing.T) {
	mock := &mockMoesifClient{
		Response: moesif.SearchResponse{
			Result: moesif.HitsResult{
				Hits: []moesif.RawHit{
					{
						Source: moesif.RawSource{
							ActionName: moesif.ActionNameOnboardingStepCompleted,
							Request:    moesif.RawRequest{Time: "2026-09-07T08:30:21.000"},
						},
					},
				},
				Total: 1,
			},
		},
	}
	classifier := &mockClassificationClient{
		Response: classification.Response{Domain: "gmail.com", Category: classification.CategoryPersonal},
	}
	gen := &mockGenerator{Response: "should not be used"}
	req := httptest.NewRequest(http.MethodGet, "/asgardeo/generate-email?company_id=company_456&email=jane@gmail.com", nil)
	rec := httptest.NewRecorder()

	GenerateEmail(mock, classifier, gen)(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d, body=%s", rec.Code, rec.Body.String())
	}

	var body map[string]interface{}
	json.Unmarshal(rec.Body.Bytes(), &body)

	if body["template"] != "skipped_did_nothing" {
		t.Errorf("expected template = skipped_did_nothing, got %v", body["template"])
	}
	if body["subject"] != "Technical help getting started with Asgardeo" {
		t.Errorf("unexpected subject %v", body["subject"])
	}
	if text, _ := body["body"].(string); !strings.Contains(text, "Asgardeo") || strings.Contains(text, "{{") {
		t.Errorf("unexpected body %q", text)
	}
	if gen.LastCall.Template != "" {
		t.Error("expected the generator NOT to be called for a template without a stage tip")
	}
}

// Completed onboarding: the "completed" template, with Claude's stage tip.
func TestGenerateEmail_CompletedIncludesStageTip(t *testing.T) {
	mock := &mockMoesifClient{
		Response: moesif.SearchResponse{
			Result: moesif.HitsResult{
				Hits: []moesif.RawHit{
					{Source: moesif.RawSource{ActionName: moesif.ActionNameOnboardingStepCompleted, Request: moesif.RawRequest{Time: "2026-09-07T08:30:21.000"}}},
					{Source: moesif.RawSource{ActionName: moesif.ActionNameOnboardingCompleted, Request: moesif.RawRequest{Time: "2026-09-07T08:40:21.000"}}},
				},
				Total: 2,
			},
		},
	}
	classifier := &mockClassificationClient{
		Response: classification.Response{Domain: "acme.com", Category: classification.CategoryCorporate},
	}
	gen := &mockGenerator{Response: "A good next step for many teams is trying a sign-in with a test user."}
	req := httptest.NewRequest(http.MethodGet, "/asgardeo/generate-email?company_id=company_456&email=jane@acme.com", nil)
	rec := httptest.NewRecorder()

	GenerateEmail(mock, classifier, gen)(rec, req)

	var body map[string]interface{}
	json.Unmarshal(rec.Body.Bytes(), &body)

	if body["template"] != "completed" {
		t.Errorf("expected template = completed, got %v", body["template"])
	}
	if text, _ := body["body"].(string); !strings.Contains(text, gen.Response) {
		t.Errorf("expected the stage tip in the body, got %q", text)
	}
	if gen.LastCall.Product != "Asgardeo" {
		t.Errorf("expected the generator to be asked about Asgardeo, got %q", gen.LastCall.Product)
	}
}

// With no email param, the account's real owner email is used.
func TestGenerateEmail_UsesAccountOwnerEmailWhenNoEmailGiven(t *testing.T) {
	mock := &mockMoesifClient{
		Response: moesif.SearchResponse{
			Result: moesif.HitsResult{
				Hits: []moesif.RawHit{
					{
						Source: moesif.RawSource{
							ActionName: moesif.ActionNameOnboardingStepCompleted,
							Request:    moesif.RawRequest{Time: "2026-09-07T08:30:21.000"},
							Company: moesif.RawCompany{Metadata: moesif.RawCompanyMetadata{
								AccountName:       "acme-corp",
								AccountOwnerEmail: "owner@acme.com",
							}},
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
	req := httptest.NewRequest(http.MethodGet, "/asgardeo/generate-email?company_id=company_456", nil)
	rec := httptest.NewRecorder()

	GenerateEmail(mock, classifier, gen)(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d, body=%s", rec.Code, rec.Body.String())
	}
	if classifier.LastCall != "owner@acme.com" {
		t.Errorf("expected classifier called with the account owner email, got %q", classifier.LastCall)
	}
}

func TestGenerateEmail_ClassificationError(t *testing.T) {
	mock := &mockMoesifClient{
		Response: moesif.SearchResponse{Result: moesif.HitsResult{Hits: []moesif.RawHit{}, Total: 0}},
	}
	classifier := &mockClassificationClient{Err: errFake}
	gen := &mockGenerator{}
	req := httptest.NewRequest(http.MethodGet, "/asgardeo/generate-email?company_id=company_456&email=a@b.com", nil)
	rec := httptest.NewRecorder()

	GenerateEmail(mock, classifier, gen)(rec, req)

	if rec.Code != http.StatusBadGateway {
		t.Errorf("expected status 502, got %d", rec.Code)
	}
}

// CHANGED (2026-10-14): a generator failure no longer fails the request.
// The fixed email is still returned, without the stage tip, and a note
// says why.
func TestGenerateEmail_GeneratorErrorStillReturnsEmail(t *testing.T) {
	mock := &mockMoesifClient{
		Response: moesif.SearchResponse{
			Result: moesif.HitsResult{
				Hits: []moesif.RawHit{
					{Source: moesif.RawSource{ActionName: moesif.ActionNameOnboardingCompleted, Request: moesif.RawRequest{Time: "2026-09-07T08:40:21.000"}}},
				},
				Total: 1,
			},
		},
	}
	classifier := &mockClassificationClient{
		Response: classification.Response{Domain: "acme.com", Category: classification.CategoryCorporate},
	}
	gen := &mockGenerator{Err: errFake}
	req := httptest.NewRequest(http.MethodGet, "/asgardeo/generate-email?company_id=company_456&email=a@acme.com", nil)
	rec := httptest.NewRecorder()

	GenerateEmail(mock, classifier, gen)(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", rec.Code)
	}
	var body map[string]interface{}
	json.Unmarshal(rec.Body.Bytes(), &body)
	if body["body"] == nil || body["note"] == nil {
		t.Errorf("expected a body and a note, got %v", body)
	}
}

// Follow-up for Asgardeo: onboarding progress after the first email date
// means "did something".
func TestGenerateEmail_FollowUp(t *testing.T) {
	cases := []struct {
		name         string
		eventTime    string
		wantTemplate string
	}{
		{"onboarding step after the first email", "2026-10-12T05:00:00.000", "followup_did_something"},
		{"onboarding step before the first email", "2026-10-05T05:00:00.000", "followup_did_nothing"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			mock := &mockMoesifClient{
				Response: moesif.SearchResponse{
					Result: moesif.HitsResult{
						Hits: []moesif.RawHit{
							{Source: moesif.RawSource{ActionName: moesif.ActionNameOnboardingStepCompleted, Request: moesif.RawRequest{Time: c.eventTime}}},
						},
						Total: 1,
					},
				},
			}
			classifier := &mockClassificationClient{
				Response: classification.Response{Domain: "acme.com", Category: classification.CategoryCorporate},
			}
			gen := &mockGenerator{Response: "A good next step for many teams is trying a sign-in with a test user."}
			req := httptest.NewRequest(http.MethodGet, "/asgardeo/generate-email?company_id=company_456&email=jane@acme.com&first_email_date=2026-10-10", nil)
			rec := httptest.NewRecorder()

			GenerateEmail(mock, classifier, gen)(rec, req)

			var body map[string]interface{}
			json.Unmarshal(rec.Body.Bytes(), &body)
			if body["template"] != c.wantTemplate {
				t.Errorf("expected template = %s, got %v (status %d)", c.wantTemplate, body["template"], rec.Code)
			}
		})
	}
}
