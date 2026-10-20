package handler

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// An over-long email is rejected with 400 before Moesif or the
// classification API is called (threat model, 2026-10-20).
func TestHandlers_RejectOverlongEmail(t *testing.T) {
	longEmail := strings.Repeat("a", 300) + "@example.com"
	cases := []struct {
		name string
		path string
		run  func(w http.ResponseWriter, r *http.Request, classifier *mockClassificationClient)
	}{
		{"asgardeo validate", "/asgardeo/validate", func(w http.ResponseWriter, r *http.Request, c *mockClassificationClient) {
			Validate(&mockMoesifClient{}, c)(w, r)
		}},
		{"apim validate", "/apim/validate", func(w http.ResponseWriter, r *http.Request, c *mockClassificationClient) {
			APIMValidate(&mockAPIMClient{}, c)(w, r)
		}},
		{"asgardeo generate-email", "/asgardeo/generate-email", func(w http.ResponseWriter, r *http.Request, c *mockClassificationClient) {
			GenerateEmail(&mockMoesifClient{}, c, &mockGenerator{})(w, r)
		}},
		{"apim generate-email", "/apim/generate-email", func(w http.ResponseWriter, r *http.Request, c *mockClassificationClient) {
			APIMGenerateEmail(&mockAPIMClient{}, c, &mockGenerator{})(w, r)
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			classifier := &mockClassificationClient{}
			req := httptest.NewRequest(http.MethodGet, c.path+"?company_id=company_1&email="+longEmail, nil)
			rec := httptest.NewRecorder()

			c.run(rec, req, classifier)

			if rec.Code != http.StatusBadRequest {
				t.Errorf("expected status 400, got %d", rec.Code)
			}
			if classifier.LastCall != "" {
				t.Errorf("classification API must not be called, got %q", classifier.LastCall)
			}
		})
	}
}
