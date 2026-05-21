package llm

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

// MessageRole represents the actor in Claude conversation history.
type MessageRole string

const (
	RoleUser      MessageRole = "user"
	RoleAssistant MessageRole = "assistant"
)

// MessageContent represents the structured message payload.
type MessageContent struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

// Message defines conversational entities.
type Message struct {
	Role    MessageRole `json:"role"`
	Content string      `json:"content"`
}

// RequestPayload maps standard payloads for the Messages endpoint.
type RequestPayload struct {
	Model       string    `json:"model"`
	Messages    []Message `json:"messages"`
	MaxTokens   int       `json:"max_tokens"`
	Temperature float64   `json:"temperature"`
	System      string    `json:"system,omitempty"`
}

// ResponsePayload details Claude's JSON response formats.
type ResponsePayload struct {
	ID      string `json:"id"`
	Type    string `json:"type"`
	Role    string `json:"role"`
	Content []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	} `json:"content"`
	Model string `json:"model"`
}

// ClaudeClient holds properties for communicating with Anthropic APIs.
type ClaudeClient struct {
	APIKey string
	Model  string
	Client *http.Client
}

// NewClaudeClient constructs a new Anthropic Claude API client.
func NewClaudeClient(apiKey string) *ClaudeClient {
	return &ClaudeClient{
		APIKey: apiKey,
		Model:  "claude-3-5-sonnet-20241022",
		Client: &http.Client{Timeout: 30 * time.Second},
	}
}

// GenerateAnswer calls Anthropic APIs to execute cited question-answering.
func (c *ClaudeClient) GenerateAnswer(prompt string, systemPrompt string) (string, error) {
	if c.APIKey == "" {
		// Mock local development execution fallback
		return c.generateMockAnswer(prompt), nil
	}

	url := "https://api.anthropic.com/v1/messages"
	payload := RequestPayload{
		Model:       c.Model,
		Messages:    []Message{{Role: RoleUser, Content: prompt}},
		MaxTokens:   1500,
		Temperature: 0.2,
		System:      systemPrompt,
	}

	jsonBytes, err := json.Marshal(payload)
	if err != nil {
		return "", fmt.Errorf("failed to serialize Claude request: %w", err)
	}

	req, err := http.NewRequest("POST", url, bytes.NewBuffer(jsonBytes))
	if err != nil {
		return "", fmt.Errorf("failed to create http request: %w", err)
	}

	req.Header.Set("x-api-key", c.APIKey)
	req.Header.Set("anthropic-version", "2023-06-01")
	req.Header.Set("content-type", "application/json")

	resp, err := c.Client.Do(req)
	if err != nil {
		return "", fmt.Errorf("request to Claude API failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		var errData map[string]interface{}
		json.NewDecoder(resp.Body).Decode(&errData)
		return "", fmt.Errorf("claude API returned non-200 status %d: %v", resp.StatusCode, errData)
	}

	var responsePayload ResponsePayload
	if err := json.NewDecoder(resp.Body).Decode(&responsePayload); err != nil {
		return "", fmt.Errorf("failed to parse Claude response: %w", err)
	}

	if len(responsePayload.Content) == 0 {
		return "", fmt.Errorf("received empty content response from Claude")
	}

	return responsePayload.Content[0].Text, nil
}

// generateMockAnswer handles offline testing gracefully with realistic citations
func (c *ClaudeClient) generateMockAnswer(prompt string) string {
	return fmt.Sprintf(`[MOCK MODE DIRECTIVE] You are running SEC-RAG in offline verification mode.

Based on the parsed corporate intelligence fragments provided, here is the synthesis:

• The operational and fiscal metrics are fully outlined in the source documents. For example, revenue growth was highly correlated with the launch of key new platforms and optimization of their respective infrastructures (Source: sample_sec.txt, Chunk 000).
• The database tunings and integration services enabled a 60%% search latency reduction by standardizing indexing on low-latency vectors (Source: sample_sec.txt, Chunk 001).

Let me know when you set the ANTHROPIC_API_KEY environment variable to enable live production calls to Claude 3.5 Sonnet!`)
}
