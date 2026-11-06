package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	openRouterURL  = "https://openrouter.ai/api/v1/chat/completions"
	defaultModel   = "deepseek/deepseek-v4.1-flash-1017"
	requestTimeout = 120 * time.Second
)

// ProviderConfig specifies provider preferences for OpenRouter.
type ProviderConfig struct {
	Order         []string `json:"order,omitempty"`
	Quantizations []string `json:"quantizations,omitempty"`
}

// Client talks to OpenRouter for LLM inference.
type Client struct {
	apiKey   string
	model    string
	provider *ProviderConfig
	http     *http.Client
}

// SetModel configures the model to use.
func (c *Client) SetModel(model string) {
	if model != "" {
		c.model = model
	}
}

// SetProvider configures preferred providers and quantizations.
func (c *Client) SetProvider(order []string, quantizations []string) {
	if c.provider == nil {
		c.provider = &ProviderConfig{}
	}
	if len(order) > 0 {
		c.provider.Order = order
	}
	if len(quantizations) > 0 {
		c.provider.Quantizations = quantizations
	}
}

// NewClient creates an LLM client, reading the API key from .orkey in the project root.
func NewClient(projectRoot string) (*Client, error) {
	keyPath := filepath.Join(projectRoot, ".orkey")
	data, err := os.ReadFile(keyPath)
	if err != nil {
		return nil, fmt.Errorf("failed to read API key from %s: %w", keyPath, err)
	}

	key := strings.TrimSpace(string(data))
	if key == "" {
		return nil, fmt.Errorf("API key in %s is empty", keyPath)
	}

	return &Client{
		apiKey: key,
		model:  defaultModel,
		provider: &ProviderConfig{
			Order:         []string{"Morph"},
			Quantizations: []string{"fp8"},
		},
		http: &http.Client{Timeout: requestTimeout},
	}, nil
}

type chatRequest struct {
	Model    string          `json:"model"`
	Provider *ProviderConfig `json:"provider,omitempty"`
	Messages []chatMessage   `json:"messages"`
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatResponse struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

// Complete sends a prompt to the LLM and returns the response text.
func (c *Client) Complete(ctx context.Context, systemPrompt, userPrompt string) (string, error) {
	reqBody := chatRequest{
		Model:    c.model,
		Provider: c.provider,
		Messages: []chatMessage{
			{Role: "system", Content: systemPrompt},
			{Role: "user", Content: userPrompt},
		},
	}

	jsonBody, err := json.Marshal(reqBody)
	if err != nil {
		return "", fmt.Errorf("failed to marshal request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, "POST", openRouterURL, bytes.NewReader(jsonBody))
	if err != nil {
		return "", fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.apiKey)
	req.Header.Set("HTTP-Referer", "https://github.com/manu/blindspot")
	req.Header.Set("X-Title", "Blindspot")

	resp, err := c.http.Do(req)
	if err != nil {
		return "", fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("failed to read response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("OpenRouter API error (status %d): %s", resp.StatusCode, string(body))
	}

	var chatResp chatResponse
	if err := json.Unmarshal(body, &chatResp); err != nil {
		return "", fmt.Errorf("failed to parse response: %w", err)
	}

	if chatResp.Error != nil {
		return "", fmt.Errorf("LLM error: %s", chatResp.Error.Message)
	}

	if len(chatResp.Choices) == 0 {
		return "", fmt.Errorf("no response choices returned")
	}

	return chatResp.Choices[0].Message.Content, nil
}
