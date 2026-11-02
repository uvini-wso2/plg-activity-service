package handler

import (
	"encoding/json"
	"log/slog"
	"net/http"
)

// lookUpActivity is the separate activity step (mentor decision,
// 2026-10-26): /validate, /generate-email and /activity all get a
// company's activity through this one function, so the activity logic lives
// in one place and is not mixed into validation. It reads Moesif with the
// selected product's key and applies that product's rules.
func lookUpActivity(req prospectRequest) (*activity, error) {
	return req.source.load(req.companyID, req.fullHistory)
}

// Activity handles GET /activity?product=asgardeo|apim&company_id=...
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
		act, err := lookUpActivity(req)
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
