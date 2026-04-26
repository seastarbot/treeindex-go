// Package llm provides a unified interface for calling LLM APIs.
//
// Supported providers:
//   - OpenAI (GPT-4, GPT-3.5, etc.)
//   - Anthropic (Claude)
//
// API keys are configured via environment variables:
//   - OPENAI_API_KEY / OPENAI_BASE_URL / OPENAI_MODEL
//   - ANTHROPIC_AUTH_TOKEN / ANTHROPIC_BASE_URL / ANTHROPIC_MODEL
package llm

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

// Provider is the interface that all LLM providers must implement.
type Provider interface {
	// Chat sends a message and returns the LLM's response.
	Chat(ctx string, systemPrompt string, userPrompt string) (string, error)
	// Name returns the provider name for logging.
	Name() string
}

// Config holds LLM configuration.
type Config struct {
	Provider  string // "openai" or "anthropic"
	APIKey    string
	BaseURL   string
	Model     string
	MaxTokens int
}

// NewProvider creates an LLM provider from environment variables or config.
func NewProvider(cfg *Config) (Provider, error) {
	if cfg == nil {
		cfg = &Config{}
	}
	// Apply env defaults
	if cfg.Provider == "" {
		cfg.Provider = detectProvider()
	}
	if cfg.APIKey == "" {
		cfg.APIKey = detectAPIKey(cfg.Provider)
	}
	if cfg.BaseURL == "" {
		cfg.BaseURL = detectBaseURL(cfg.Provider)
	}
	if cfg.Model == "" {
		cfg.Model = detectModel(cfg.Provider)
	}
	if cfg.MaxTokens == 0 {
		cfg.MaxTokens = 2048
	}

	switch cfg.Provider {
	case "openai":
		return &openAIProvider{cfg: cfg}, nil
	case "anthropic":
		return &anthropicProvider{cfg: cfg}, nil
	default:
		return nil, fmt.Errorf("unsupported LLM provider: %q (supported: openai, anthropic)", cfg.Provider)
	}
}

func detectProvider() string {
	if os.Getenv("ANTHROPIC_AUTH_TOKEN") != "" || os.Getenv("ANTHROPIC_API_KEY") != "" {
		return "anthropic"
	}
	if os.Getenv("OPENAI_API_KEY") != "" {
		return "openai"
	}
	return "openai" // default
}

func detectAPIKey(provider string) string {
	switch provider {
	case "anthropic":
		if key := os.Getenv("ANTHROPIC_AUTH_TOKEN"); key != "" {
			return key
		}
		return os.Getenv("ANTHROPIC_API_KEY")
	default:
		return os.Getenv("OPENAI_API_KEY")
	}
}

func detectBaseURL(provider string) string {
	switch provider {
	case "anthropic":
		if url := os.Getenv("ANTHROPIC_BASE_URL"); url != "" {
			return strings.TrimRight(url, "/")
		}
		return "https://api.anthropic.com"
	default:
		if url := os.Getenv("OPENAI_BASE_URL"); url != "" {
			return strings.TrimRight(url, "/")
		}
		return "https://api.openai.com"
	}
}

func detectModel(provider string) string {
	if model := os.Getenv("ANTHROPIC_MODEL"); model != "" {
		return model
	}
	if model := os.Getenv("OPENAI_MODEL"); model != "" {
		return model
	}
	switch provider {
	case "anthropic":
		return "claude-3-5-sonnet-20241022"
	default:
		return "gpt-4o"
	}
}

// --- OpenAI Provider ---

type openAIProvider struct {
	cfg *Config
}

func (p *openAIProvider) Name() string { return "openai" }

type openAIRequest struct {
	Model    string          `json:"model"`
	Messages []openAIMessage `json:"messages"`
	MaxTokens int            `json:"max_tokens,omitempty"`
}

type openAIMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type openAIResponse struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

func (p *openAIProvider) Chat(ctx string, systemPrompt string, userPrompt string) (string, error) {
	messages := []openAIMessage{}
	if systemPrompt != "" {
		messages = append(messages, openAIMessage{Role: "system", Content: systemPrompt})
	}
	if ctx != "" {
		messages = append(messages, openAIMessage{Role: "user", Content: "Here is the context:\n\n" + ctx})
	}
	messages = append(messages, openAIMessage{Role: "user", Content: userPrompt})

	reqBody := openAIRequest{
		Model:     p.cfg.Model,
		Messages:  messages,
		MaxTokens: p.cfg.MaxTokens,
	}

	body, err := json.Marshal(reqBody)
	if err != nil {
		return "", fmt.Errorf("marshal request: %w", err)
	}

	url := p.cfg.BaseURL + "/v1/chat/completions"
	return doHTTPRequest(url, "application/json", p.cfg.APIKey, "Bearer", body, parseOpenAIResponse)
}

func parseOpenAIResponse(data []byte) (string, error) {
	var resp openAIResponse
	if err := json.Unmarshal(data, &resp); err != nil {
		return "", fmt.Errorf("parse response: %w", err)
	}
	if resp.Error != nil {
		return "", fmt.Errorf("API error: %s", resp.Error.Message)
	}
	if len(resp.Choices) == 0 {
		return "", fmt.Errorf("no choices in response")
	}
	return resp.Choices[0].Message.Content, nil
}

// --- Anthropic Provider ---

type anthropicProvider struct {
	cfg *Config
}

func (p *anthropicProvider) Name() string { return "anthropic" }

type anthropicRequest struct {
	Model     string            `json:"model"`
	MaxTokens int               `json:"max_tokens"`
	System    string            `json:"system,omitempty"`
	Messages  []anthropicMessage `json:"messages"`
}

type anthropicMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type anthropicResponse struct {
	Content []struct {
		Text string `json:"text"`
		Type string `json:"type"`
	} `json:"content"`
	Error *struct {
		Message string `json:"message"`
		Type    string `json:"type"`
	} `json:"error,omitempty"`
}

func (p *anthropicProvider) Chat(ctx string, systemPrompt string, userPrompt string) (string, error) {
	// Combine context into user message
	fullUser := userPrompt
	if ctx != "" {
		fullUser = "Here is the context:\n\n" + ctx + "\n\n---\n\n" + userPrompt
	}

	reqBody := anthropicRequest{
		Model:     p.cfg.Model,
		MaxTokens: p.cfg.MaxTokens,
		System:    systemPrompt,
		Messages: []anthropicMessage{
			{Role: "user", Content: fullUser},
		},
	}

	body, err := json.Marshal(reqBody)
	if err != nil {
		return "", fmt.Errorf("marshal request: %w", err)
	}

	url := p.cfg.BaseURL + "/v1/messages"
	return doHTTPRequest(url, "application/json", p.cfg.APIKey, "x-api-key", body, parseAnthropicResponse)
}

func parseAnthropicResponse(data []byte) (string, error) {
	var resp anthropicResponse
	if err := json.Unmarshal(data, &resp); err != nil {
		return "", fmt.Errorf("parse response: %w", err)
	}
	if resp.Error != nil {
		return "", fmt.Errorf("API error [%s]: %s", resp.Error.Type, resp.Error.Message)
	}
	if len(resp.Content) == 0 {
		return "", fmt.Errorf("no content in response")
	}
	return resp.Content[0].Text, nil
}

// --- HTTP Helper ---

func doHTTPRequest(url, contentType, apiKey, authHeader string, body []byte, parser func([]byte) (string, error)) (string, error) {
	client := &http.Client{Timeout: 120 * time.Second}

	req, err := http.NewRequest("POST", url, bytes.NewReader(body))
	if err != nil {
		return "", fmt.Errorf("create request: %w", err)
	}

	req.Header.Set("Content-Type", contentType)
	if authHeader == "x-api-key" {
		req.Header.Set("x-api-key", apiKey)
		req.Header.Set("anthropic-version", "2023-06-01")
	} else {
		req.Header.Set("Authorization", "Bearer "+apiKey)
	}

	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("HTTP request failed: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("read response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("HTTP %d: %s", resp.StatusCode, string(respBody))
	}

	return parser(respBody)
}
