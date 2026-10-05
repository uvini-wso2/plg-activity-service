package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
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
	if _, exists := body["generatedEmail"]; exists {
		t.Error("expected NO generatedEmail field for an Excluded prospect")
	}
}

func TestGenerateEmail_EligibleGeneratesEmail(t *testing.T) {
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
	gen := &mockGenerator{Response: "Hi there, saw you started setting up..."}
	req := httptest.NewRequest(http.MethodGet, "/asgardeo/generate-email?company_id=company_456&email=jane@gmail.com", nil)
	rec := httptest.NewRecorder()

	GenerateEmail(mock, classifier, gen)(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d, body=%s", rec.Code, rec.Body.String())
	}

	var body map[string]interface{}
	json.Unmarshal(rec.Body.Bytes(), &body)

	if body["outcome"] != "PLG CS Eligible" {
		t.Errorf("expected outcome = PLG CS Eligible, got %v", body["outcome"])
	}
	if body["generatedEmail"] != "Hi there, saw you started setting up..." {
		t.Errorf("expected generatedEmail to match the generator's response, got %v", body["generatedEmail"])
	}
	if gen.LastCall.ActivitySummary == "" {
		t.Error("expected the generator to receive a non-empty activity summary")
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

func TestGenerateEmail_GeneratorError(t *testing.T) {
	mock := &mockMoesifClient{
		Response: moesif.SearchResponse{Result: moesif.HitsResult{Hits: []moesif.RawHit{}, Total: 0}},
	}
	classifier := &mockClassificationClient{
		Response: classification.Response{Domain: "acme.com", Category: classification.CategoryCorporate},
	}
	gen := &mockGenerator{Err: errFake}
	req := httptest.NewRequest(http.MethodGet, "/asgardeo/generate-email?company_id=company_456&email=a@acme.com", nil)
	rec := httptest.NewRecorder()

	GenerateEmail(mock, classifier, gen)(rec, req)

	if rec.Code != http.StatusBadGateway {
		t.Errorf("expected status 502, got %d", rec.Code)
	}
}
