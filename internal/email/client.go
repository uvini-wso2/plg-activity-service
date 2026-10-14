package email

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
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

// systemPrompt: REWRITTEN (2026-10-14). Claude only writes ONE general tip
// for the prospect's stage; the rest of the email is fixed, reviewed text.
// It is never given the prospect's activity, so it cannot reveal it.
const systemPrompt = `You write one short tip that goes into a Customer Success outreach email to someone who recently signed up for a product.

Rules:
- Write exactly one sentence, under 30 words, plain text. No greeting, no sign-off, no quotation marks.
- Make it a general, practical suggestion that suits the stage described, about the product named.
- Only suggest things from the help topics or next steps provided. Do not invent features.
- Never mention or hint at anything the reader did, viewed, skipped or set up. Do not write "I saw", "I noticed", "I can see", "you already", "your API" or similar, and do not mention specific steps, names or times.
- Keep the tone friendly, helpful and low-pressure, not salesy.
- Output only the sentence.`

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
		return "", fmt.Errorf("anthropic returned status %d: %s", resp.StatusCode, string(respBytes))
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
	sb.WriteString("\nHelp topics: " + p.HelpTopics)
	sb.WriteString("\nCommon next steps: " + p.NextSteps)
	sb.WriteString("\n\nWrite the tip.")
	return sb.String()
}
