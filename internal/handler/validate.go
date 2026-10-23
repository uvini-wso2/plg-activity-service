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
	userID      string
	email       string
}

// parseLookup reads product, company_id and user_id. On a bad value it
// writes a 400 response and returns false.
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
	userID, errMsg := validateParam("user_id", q.Get("user_id"))
	if errMsg != "" {
		http.Error(w, `{"error":"invalid user_id"}`, http.StatusBadRequest)
		return prospectRequest{}, false
	}
	if companyID == "" && userID == "" {
		http.Error(w, `{"error":"at least one of company_id or user_id query parameters is required"}`, http.StatusBadRequest)
		return prospectRequest{}, false
	}
	return prospectRequest{productName: name, source: source, companyID: companyID, userID: userID}, true
}

// parseProspectRequest is parseLookup plus the optional email.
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
	req.email = emailAddr
	return req, true
}

// assessment is the result of milestones 01 (classify) and 02 (validate).
type assessment struct {
	email  string
	domain string
	result validation.Result
	// act is nil when the prospect was excluded before Moesif was called.
	act *activity
}

// assessProspect runs milestones 01 and 02 (team flow, 2026-10-22):
//
//  1. If the caller gave an email, classify it FIRST. Disposable, WSO2 and
//     provider_testing emails are excluded here, without a Moesif lookup.
//  2. Otherwise read activity from Moesif, then decide the outcome. When no
//     email was given, it is discovered from the activity data and
//     classified after the lookup (the classification API is called once).
//
// On failure it writes the error response and returns false.
func assessProspect(w http.ResponseWriter, req prospectRequest, classifier classificationClient) (assessment, bool) {
	a := assessment{email: req.email}
	var ec validation.EmailClassification

	classify := func() bool {
		classified, err := classifier.Classify(a.email)
		if err != nil {
			slog.Error("email classification failed", "error", err)
			http.Error(w, `{"error":"failed to classify email"}`, http.StatusBadGateway)
			return false
		}
		a.domain = classified.Domain
		ec = validation.EmailClassification{Email: a.email, Domain: classified.Domain, Category: classified.Category}
		return true
	}

	if a.email != "" {
		if !classify() {
			return a, false
		}
		if r, excluded := validation.ExcludeEarly(ec); excluded {
			a.result = r
			return a, true
		}
	}

	act, err := req.source.load(req.companyID, req.userID)
	if err != nil {
		slog.Error("moesif search failed", "product", req.productName, "error", err)
		http.Error(w, `{"error":"failed to fetch activity data"}`, http.StatusBadGateway)
		return a, false
	}
	a.act = act

	if a.email == "" {
		a.email = act.discoveredEmail
		if a.email == "" {
			http.Error(w, `{"error":"email query parameter is required (no email was found for this account)"}`, http.StatusBadRequest)
			return a, false
		}
		if !classify() {
			return a, false
		}
	}

	a.result = act.classify(ec)
	return a, true
}

// validateResponse is the /validate response, kept short (mentor decision,
// 2026-10-23): the outcome, who and when, and the portal fields, whose
// initialActivityLevel summarises the activity. The full activity list is
// available from /activity. Everything after "domain" is absent when the
// prospect was excluded by email alone, because Moesif is then never called.
type validateResponse struct {
	Product          string             `json:"product"`
	Outcome          validation.Outcome `json:"outcome"`
	Tags             []string           `json:"tags"`
	Email            string             `json:"email"`
	Domain           string             `json:"domain"`
	OrganizationName string             `json:"organizationName,omitempty"`
	FirstSeen        string             `json:"firstSeen,omitempty"`
	LastActivity     string             `json:"lastActivity,omitempty"`
	PortalFields     *portal.Fields     `json:"portalFields,omitempty"`
}

// Validate handles GET /validate?product=asgardeo|apim&company_id=...&user_id=...&email=...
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
			Outcome: a.result.Outcome,
			Tags:    a.result.Tags,
			Email:   a.email,
			Domain:  a.domain,
		}
		if a.act != nil {
			resp.OrganizationName = a.act.organizationName
			resp.FirstSeen = a.act.firstSeen
			resp.LastActivity = a.act.lastActivity
			resp.PortalFields = &a.act.portalFields
		}

		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(resp); err != nil {
			slog.Warn("writing response failed", "error", err)
		}
	}
}

// Activity handles GET /activity?product=asgardeo|apim&company_id=...&user_id=...
//
// ADDED (2026-10-23): the full activity list, split out of /validate so
// that response stays short. Reads Moesif only: no email classification
// and no outcome.
func Activity(products Products) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		req, ok := parseLookup(w, r, products)
		if !ok {
			return
		}
		act, err := req.source.load(req.companyID, req.userID)
		if err != nil {
			slog.Error("moesif search failed", "product", req.productName, "error", err)
			http.Error(w, `{"error":"failed to fetch activity data"}`, http.StatusBadGateway)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(struct {
			Product  string `json:"product"`
			Activity any    `json:"activity"`
		}{req.productName, act.summary}); err != nil {
			slog.Warn("writing response failed", "error", err)
		}
	}
}
