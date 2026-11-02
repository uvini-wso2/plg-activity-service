package apim

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/uvini-wso2/plg-activity-service/internal/redact"
)

// Config holds the settings needed to construct a Client — same
// Config/Client/NewClient pattern as internal/moesif, using APIM's own
// separate Moesif credentials.
type Config struct {
	APIKey  string
	BaseURL string
}

type Client struct {
	cfg        Config
	httpClient *http.Client
}

func NewClient(cfg Config) *Client {
	return &Client{
		cfg:        cfg,
		httpClient: &http.Client{Timeout: 30 * time.Second},
	}
}

const (
	pageSize = 100
	maxPages = 10
)

// Search fetches events matching criteria, automatically paginating up to
// maxPages (a safety cap of 1000 events) — same keyset/seek pagination
// approach as internal/moesif's Search().
//
// CHANGED (2026-11-02, mentor decision): events are fetched OLDEST FIRST,
// so the first hit is the company's real first event (its sign-up) and the
// onboarding window is never cut off by the 1000-event cap. When
// criteria.Window is set, paging stops as soon as events pass first event +
// Window, so only the onboarding window is read; Total is then the number
// of hits kept. With no Window (follow-up emails), every page up to the cap
// is read and Total is Moesif's own count.
func (c *Client) Search(criteria FilterCriteria) (SearchResponse, error) {
	var allHits []RawHit
	var lastSort []interface{}
	var total int
	var windowEnd time.Time

pages:
	for page := 0; page < maxPages; page++ {
		reqBody := map[string]interface{}{
			"post_filter": BuildPostFilter(criteria),
			"size":        pageSize,
			"sort": []map[string]interface{}{
				{"request.time": map[string]string{"order": "asc"}},
			},
		}
		if lastSort != nil {
			reqBody["search_after"] = lastSort
		}

		bodyBytes, err := json.Marshal(reqBody)
		if err != nil {
			return SearchResponse{}, fmt.Errorf("marshal request: %w", err)
		}

		url := fmt.Sprintf("%s/search/~/search/events?from=%s&to=%s", c.cfg.BaseURL, criteria.From, criteria.To)
		req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(bodyBytes))
		if err != nil {
			return SearchResponse{}, fmt.Errorf("build request: %w", err)
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+c.cfg.APIKey)

		resp, err := c.httpClient.Do(req)
		if err != nil {
			return SearchResponse{}, fmt.Errorf("call moesif: %w", err)
		}

		respBytes, err := io.ReadAll(resp.Body)
		_ = resp.Body.Close() // nothing useful to do if closing fails
		if err != nil {
			return SearchResponse{}, fmt.Errorf("read response: %w", err)
		}

		if resp.StatusCode != http.StatusOK {
			return SearchResponse{}, fmt.Errorf("moesif returned status %d: %s", resp.StatusCode, redact.Body(respBytes))
		}

		var pageResp SearchResponse
		if err := json.Unmarshal(respBytes, &pageResp); err != nil {
			return SearchResponse{}, fmt.Errorf("parse response: %w", err)
		}

		total = pageResp.Result.Total
		for _, hit := range pageResp.Result.Hits {
			if criteria.Window > 0 {
				if t, err := parseAPIMTime(hit.Source.Request.Time); err == nil {
					if windowEnd.IsZero() {
						windowEnd = t.Add(criteria.Window)
					}
					if t.After(windowEnd) {
						// Oldest first: every later hit is outside the window too.
						break pages
					}
				}
			}
			allHits = append(allHits, hit)
		}

		if len(pageResp.Result.Hits) < pageSize {
			break // reached the last page
		}
		lastSort = pageResp.Result.Hits[len(pageResp.Result.Hits)-1].Sort
	}

	if criteria.Window > 0 {
		total = len(allHits)
	}
	return SearchResponse{Result: HitsResult{Hits: allHits, Total: total}}, nil
}
