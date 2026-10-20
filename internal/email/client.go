package email

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/uvini-wso2/plg-activity-service/internal/redact"
)

// Config holds settings for the real Anthropic API client.
type Config struct {
	// APIKey comes from the ANTHROPIC_API_KEY environment variable (a
	// Choreo secret). Never hard-code it.
	APIKey string
	// Model — CONFIRM the exact current model string against Anthropic's
	// docs before going live; not yet verified since API access is still
	// pending (2026-09-15). Using "claude-sonnet-4-5" as a placeholder.
	Model string
}

// Client is a real Generator implementation calling Anthropic's Messages API.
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

// systemPrompt: REWRITTEN (2026-10-16), mentor feedback. Claude writes the
// stage tip: the last step the reader completed, the next step, and an offer
// of help. The steps are given as fixed facts from the events; Claude only
// words them. The rest of the email is fixed, reviewed text.
const systemPrompt = `You write the "stage tip" paragraph of a short technical-help email from a WSO2 Customer Success engineer to someone who recently signed up for a product. The engineer writes in first person ("I").

Write exactly two sentences, plain text, under 60 words in total:
1. Mention the last step the reader completed, using the "Last step completed" given below.
2. Suggest the "Next step" given below and offer to help with it.

Rules:
- Use only the steps and topics provided. Do not add other actions, features, names, dates or numbers.
- Do not say how you know what they did. Never write "I saw", "I noticed", "I can see", "tracked" or similar; prefer wording like "It appears you have already...".
- Friendly, professional and low-pressure, not salesy. No greeting, no sign-off, no quotation marks.
- Output only the two sentences.`

func (c *Client) Generate(p Prompt) (string, error) {
	if strings.TrimSpace(c.cfg.APIKey) == "" {
		return "", ErrNoAPIKey
	}

	reqBody := map[string]interface{}{
		"model":      c.cfg.Model,
		"max_tokens": 200,
		"system":     systemPrompt,
		"messages": []map[string]string{
			{"role": "user", "content": buildUserMessage(p)},
		},
	}

	bodyBytes, err := json.Marshal(reqBody)
	if err != nil {
		return "", fmt.Errorf("marshal request: %w", err)
	}

	req, err := http.NewRequest(http.MethodPost, "https://api.anthropic.com/v1/messages", bytes.NewReader(bodyBytes))
	if err != nil {
		return "", fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-api-key", c.cfg.APIKey)
	req.Header.Set("anthropic-version", "2023-06-01")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("call anthropic: %w", err)
	}
	defer resp.Body.Close()

	respBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("read response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("anthropic returned status %d: %s", resp.StatusCode, redact.Body(respBytes))
	}

	var result struct {
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
	}
	if err := json.Unmarshal(respBytes, &result); err != nil {
		return "", fmt.Errorf("parse response: %w", err)
	}

	var sb strings.Builder
	for _, block := range result.Content {
		if block.Type == "text" {
			sb.WriteString(block.Text)
		}
	}
	return sb.String(), nil
}

func buildUserMessage(p Prompt) string {
	var sb strings.Builder
	sb.WriteString("Product: " + p.Product)
	sb.WriteString("\nReader's stage: " + p.Stage)
	sb.WriteString("\nLast step completed: " + p.LastStep)
	sb.WriteString("\nNext step: " + p.NextStep)
	sb.WriteString("\nTopics I can help with: " + p.HelpTopics)
	sb.WriteString("\n\nWrite the stage tip.")
	return sb.String()
}
