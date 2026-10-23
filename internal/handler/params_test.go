package handler

import (
	"net/http"
	"strings"
	"testing"

	"github.com/uvini-wso2/plg-activity-service/internal/classification"
)

// An over-long email is rejected with 400 before Moesif or the
// classification API is called (threat model, 2026-10-20).
func TestRoutes_RejectOverlongEmail(t *testing.T) {
	longEmail := strings.Repeat("a", 300) + "@example.com"
	for _, product := range []string{"asgardeo", "apim"} {
		f := newRouteFixture(classification.CategoryCorporate, "example.com")
		rec, _ := f.validate(t, "product="+product+"&company_id=c1&email="+longEmail)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("validate/%s: expected 400, got %d", product, rec.Code)
		}
		rec, _ = f.generate(t, "product="+product+"&company_id=c1&email="+longEmail)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("generate-email/%s: expected 400, got %d", product, rec.Code)
		}
		if f.moesifCalls() != 0 || f.classifier.calls != 0 {
			t.Errorf("%s: no upstream call expected", product)
		}
	}
}
