package handler

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strings"

	"github.com/uvini-wso2/plg-activity-service/internal/portal"
	"github.com/uvini-wso2/plg-activity-service/internal/validation"
)

// prospectRequest holds the parameters shared by /validate,
// /generate-email and /activity.
type prospectRequest struct {
	productName string
	source      ProductSource
	companyID   string
	email       string
	// fullHistory: read sign-up to today instead of only the onboarding
	// window (follow-up emails, 2026-10-28).
	fullHistory bool
}

// parseLookup reads the required product and company_id. On a missing or
// bad value it writes a 400 response and returns false.
func parseLookup(w http.ResponseWriter, r *http.Request, products Products) (prospectRequest, bool) {
	q := r.URL.Query()
	name := strings.ToLower(strings.TrimSpace(q.Get("product")))
	source, ok := products[name]
	if !ok {
		http.Error(w, fmt.Sprintf(`{"error":"product must be one of: %s"}`, products.names()), http.StatusBadRequest)
		return prospectRequest{}, false
	}
	companyID, errMsg := validateParam("company_id", q.Get("company_id"))
	if errMsg != "" {
		http.Error(w, `{"error":"invalid company_id"}`, http.StatusBadRequest)
		return prospectRequest{}, false
	}
	if companyID == "" {
		http.Error(w, `{"error":"company_id is required"}`, http.StatusBadRequest)
		return prospectRequest{}, false
	}
	return prospectRequest{productName: name, source: source, companyID: companyID}, true
}

// parseProspectRequest is parseLookup plus the required email.
//
// CHANGED (2026-10-26, mentor decision): product, company_id and email are
// all required. Cloud products do not store the user's email, so the
// portal always sends it with the organisation's company ID; the old
// fallback that looked the email up in Moesif is removed.
func parseProspectRequest(w http.ResponseWriter, r *http.Request, products Products) (prospectRequest, bool) {
	req, ok := parseLookup(w, r, products)
	if !ok {
		return req, false
	}
	emailAddr, errMsg := validateEmailParam(r.URL.Query().Get("email"))
	if errMsg != "" {
		http.Error(w, `{"error":"invalid email"}`, http.StatusBadRequest)
		return prospectRequest{}, false
	}
	if emailAddr == "" {
		http.Error(w, `{"error":"email is required"}`, http.StatusBadRequest)
		return prospectRequest{}, false
	}
	req.email = emailAddr
	return req, true
}

// assessment is the result of milestones 01 (classify) and 02 (validate).
type assessment struct {
	domain string
	// category is corporate, personal, disposable or unknown (see
	// validation.NormalizeCategory); returned as emailClassification.
	category string
	result   validation.Result
	// act is nil when the prospect was excluded before Moesif was called.
	act *activity
}

// assessProspect runs milestones 01 and 02 (team flow, 2026-10-22):
//
//  1. Classify the email first. Disposable (including test and invalid
//     addresses) and WSO2 emails are excluded here, without a Moesif lookup.
//  2. Otherwise get the activity from the separate activity step and decide
//     the outcome with the product's rules.
//
// On failure it writes the error response and returns false.
func assessProspect(w http.ResponseWriter, req prospectRequest, classifier classificationClient) (assessment, bool) {
	var a assessment

	classified, err := classifier.Classify(req.email)
	if err != nil {
		slog.Error("email classification failed", "error", err)
		http.Error(w, `{"error":"failed to classify email"}`, http.StatusBadGateway)
		return a, false
	}
	a.domain = classified.Domain
	a.category = validation.NormalizeCategory(classified.Category)
	ec := validation.EmailClassification{Email: req.email, Domain: classified.Domain, Category: a.category}

	if r, excluded := validation.ExcludeEarly(ec); excluded {
		a.result = r
		return a, true
	}

	act, err := lookUpActivity(req)
	if err != nil {
		slog.Error("moesif search failed", "product", req.productName, "error", err)
		http.Error(w, `{"error":"failed to fetch activity data"}`, http.StatusBadGateway)
		return a, false
	}
	a.act = act
	a.result = act.classify(ec)
	return a, true
}

// validateResponse is the /validate response (mentor decisions,
// 2026-10-23 and 2026-11-02): who and when, and everything the CSM PLG
// portal stores, together in portalFields under the portal's own field
// names. organizationName and firstSeen are absent when the prospect was
// excluded by email alone, because Moesif is then never called.
//
// REMOVED (2026-11-02): email and domain (the portal already has them) and
// lastActivity (it changes after every new event, so a stored value becomes
// misleading). Outcome, tags and the email classification moved into
// portalFields.
type validateResponse struct {
	Product          string               `json:"product"`
	OrganizationName string               `json:"organizationName,omitempty"`
	FirstSeen        string               `json:"firstSeen,omitempty"`
	PortalFields     validatePortalFields `json:"portalFields"`
}

// validatePortalFields holds every value the CSM PLG portal stores for a
// prospect. The JSON names are the portal's field names.
//
// ASSUMED (2026-11-02): "Email Classification", "Outcome" and "Tags" are
// the portal's names for these three fields; confirm and change here. The
// onboarding fields (portal.Fields) are left out when the prospect was
// excluded by email alone, since Moesif is not called.
type validatePortalFields struct {
	EmailClassification string             `json:"Email Classification"`
	Outcome             validation.Outcome `json:"Outcome"`
	Tags                []string           `json:"Tags"`
	*portal.Fields
}

// Validate handles GET /validate?product=asgardeo|apim&company_id=...&email=...
//
// MERGED (2026-10-23): replaces /asgardeo/validate and /apim/validate; the
// `product` parameter selects the Moesif key and activity rules.
func Validate(products Products, classifier classificationClient) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		req, ok := parseProspectRequest(w, r, products)
		if !ok {
			return
		}
		a, ok := assessProspect(w, req, classifier)
		if !ok {
			return
		}

		resp := validateResponse{
			Product: req.productName,
			PortalFields: validatePortalFields{
				EmailClassification: validation.PortalCategoryLabel(a.category),
				Outcome:             a.result.Outcome,
				Tags:                a.result.Tags,
			},
		}
		if a.act != nil {
			resp.OrganizationName = a.act.organizationName
			resp.FirstSeen = a.act.firstSeen
			resp.PortalFields.Fields = &a.act.portalFields
		}

		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(resp); err != nil {
			slog.Warn("writing response failed", "error", err)
		}
	}
}
