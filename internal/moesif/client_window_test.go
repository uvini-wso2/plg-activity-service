package moesif

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// Oldest-first search that stops at the end of the onboarding window
// (2026-11-02): the first page holds 50 events in the first day and 50
// five days later, so only the first 50 are kept and no second page is
// requested.
func TestSearch_OldestFirstStopsAfterWindow(t *testing.T) {
	start := time.Date(2026, 10, 13, 5, 0, 0, 0, time.UTC)
	var hits []RawHit
	for i := 0; i < 100; i++ {
		at := start.Add(time.Duration(i) * time.Minute)
		if i >= 50 {
			at = start.Add(5 * 24 * time.Hour)
		}
		hits = append(hits, RawHit{Source: RawSource{Request: RawRequest{Time: at.Format("2006-01-02T15:04:05.000")}}, Sort: []interface{}{i}})
	}
	requests := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		var body map[string]interface{}
		json.NewDecoder(r.Body).Decode(&body)
		sort, _ := json.Marshal(body["sort"])
		if want := `"order":"asc"`; !strings.Contains(string(sort), want) {
			t.Errorf("expected oldest-first sort, got %s", sort)
		}
		json.NewEncoder(w).Encode(SearchResponse{Result: HitsResult{Hits: hits, Total: 100}})
	}))
	defer srv.Close()

	c := NewClient(Config{APIKey: "k", BaseURL: srv.URL})
	resp, err := c.Search(FilterCriteria{CompanyID: "c1", From: "-90d", To: "now", Window: 3 * 24 * time.Hour})
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.Result.Hits) != 50 || resp.Result.Total != 50 {
		t.Errorf("expected the 50 events in the window, got %d (total %d)", len(resp.Result.Hits), resp.Result.Total)
	}
	if requests != 1 {
		t.Errorf("expected paging to stop after the window, got %d requests", requests)
	}
}
