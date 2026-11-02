package moesif

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/uvini-wso2/plg-activity-service/internal/redact"
)

// Config holds the settings needed to construct a Client.
type Config struct {
	APIKey  string
	BaseURL string
}

// Client talks to Moesif's Management/Search API.
type Client struct {
	cfg        Config
	httpClient *http.Client
}

// NewClient creates a Moesif client from the given Config.
func NewClient(cfg Config) *Client {
	return &Client{
		cfg: cfg,
		httpClient: &http.Client{
			Timeout: 10 * time.Second,
		},
	}
}

// do builds and executes an HTTP request against Moesif, returning the raw
// response body. It centralizes header-setting, request execution, and
// status-code checking so individual API methods stay thin.
func (c *Client) do(method, path string, body interface{}) ([]byte, error) {
	var reqBody io.Reader
	if body != nil {
		bodyBytes, err := json.Marshal(body)
		if err != nil {
			return nil, fmt.Errorf("marshal request body: %w", err)
		}
		reqBody = bytes.NewReader(bodyBytes)
	}

	url := c.cfg.BaseURL + path

	req, err := http.NewRequest(method, url, reqBody)
	if err != nil {
		return nil, fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.cfg.APIKey)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("call moesif: %w", err)
	}
	defer resp.Body.Close()

	respBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("moesif returned status %d: %s", resp.StatusCode, redact.Body(respBytes))
	}

	return respBytes, nil
}

// pageSize is the number of events requested per page. Matches the batch
// size used in Moesif's own pagination documentation example.
const pageSize = 100

// maxPages caps how many pages Search will fetch for a single lookup
// (pageSize * maxPages = 1000 events max). Moesif's own docs state the
// Search API is intended for interactive workflows, not bulk export —
// they recommend a separate bulk-export API for large data pulls. 1000
// events is already generous for a single company/user activity summary;
// this cap exists to avoid misusing the Search API for something it
// wasn't designed for, not because 1000 is a hard technical limit.
const maxPages = 10

// SearchEvents calls Moesif's Search API for a single page of events
// matching a post_filter query, over the given time range. sort defines
// the ordering (required for pagination); searchAfter is the sort key(s)
// from the last hit of the previous page, or nil for the first page.
func (c *Client) SearchEvents(from, to string, postFilter map[string]interface{}, sort []map[string]interface{}, searchAfter []interface{}) ([]byte, error) {
	path := fmt.Sprintf("/search/~/search/events?from=%s&to=%s", from, to)

	body := map[string]interface{}{
		"post_filter": postFilter,
		"size":        pageSize,
		"sort":        sort,
	}
	if searchAfter != nil {
		body["search_after"] = searchAfter
	}

	return c.do(http.MethodPost, path, body)
}

// Search combines BuildPostFilter and SearchEvents, then paginates through
// matching pages (up to maxPages) using Moesif's documented keyset/seek
// pagination, returning the hits combined into one SearchResponse.
//
// CHANGED (2026-11-02, mentor decision): events are fetched OLDEST FIRST,
// so the first hit is the company's real first event (its sign-up) and the
// onboarding window is never cut off by the 1000-event cap. When
// criteria.Window is set, paging stops as soon as events pass first event +
// Window, so only the onboarding window is read; Total is then the number
// of hits kept. With no Window (follow-up emails), every page up to the cap
// is read and Total is Moesif's own count.
func (c *Client) Search(criteria FilterCriteria) (SearchResponse, error) {
	postFilter := BuildPostFilter(criteria)

	sort := []map[string]interface{}{
		{
			"request.time": map[string]interface{}{
				"order":         "asc",
				"unmapped_type": "string",
			},
		},
	}

	var allHits []RawHit
	var total int
	var searchAfter []interface{}
	var windowEnd time.Time

pages:
	for page := 0; page < maxPages; page++ {
		raw, err := c.SearchEvents(criteria.From, criteria.To, postFilter, sort, searchAfter)
		if err != nil {
			return SearchResponse{}, err
		}

		var resp SearchResponse
		if err := json.Unmarshal(raw, &resp); err != nil {
			return SearchResponse{}, fmt.Errorf("parse moesif response: %w", err)
		}

		if page == 0 {
			total = resp.Result.Total
		}

		for _, hit := range resp.Result.Hits {
			if criteria.Window > 0 {
				if t, err := parseMoesifTime(hit.Source.Request.Time); err == nil {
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

		if len(resp.Result.Hits) < pageSize {
			// Fewer than a full page came back — no more pages exist.
			break
		}

		lastHit := resp.Result.Hits[len(resp.Result.Hits)-1]
		if len(lastHit.Sort) == 0 {
			// No sort key to continue with — stop rather than loop forever.
			break
		}
		searchAfter = lastHit.Sort
	}

	if criteria.Window > 0 {
		total = len(allHits)
	}
	return SearchResponse{
		Result: HitsResult{Hits: allHits, Total: total},
	}, nil
}
