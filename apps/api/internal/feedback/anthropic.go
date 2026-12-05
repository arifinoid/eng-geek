package feedback

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// DefaultModel is the Anthropic model used when none is configured. It is the
// current Haiku tier: cheap and fast enough for a daily writing check.
const DefaultModel = "claude-haiku-5-5"

const defaultBaseURL = "https://api.anthropic.com/v1"

// anthropicVersion is the pinned API version header required by Anthropic.
const anthropicVersion = "2023-06-01"

// Anthropic grades writing with the Anthropic Messages API.
type Anthropic struct {
	apiKey  string
	model   string
	baseURL string
	client  *http.Client
}

// NewAnthropic builds an Anthropic provider. An empty model falls back to
// DefaultModel; an empty key makes GradeWriting return ErrUnavailable.
func NewAnthropic(apiKey, model string) *Anthropic {
	if model == "" {
		model = DefaultModel
	}
	return &Anthropic{
		apiKey:  apiKey,
		model:   model,
		baseURL: defaultBaseURL,
		client:  &http.Client{Timeout: 90 * time.Second},
	}
}

type anthropicRequest struct {
	Model     string             `json:"model"`
	MaxTokens int                `json:"max_tokens"`
	System    string             `json:"system"`
	Messages  []anthropicMessage `json:"messages"`
}

type anthropicMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type anthropicResponse struct {
	Content []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	} `json:"content"`
	Error *struct {
		Type    string `json:"type"`
		Message string `json:"message"`
	} `json:"error"`
}

// GradeWriting sends the answer to Anthropic and parses the JSON verdict.
func (p *Anthropic) GradeWriting(ctx context.Context, req Request) (Result, error) {
	if p.apiKey == "" {
		return Result{}, ErrUnavailable
	}

	body, err := json.Marshal(anthropicRequest{
		Model:     p.model,
		MaxTokens: 1500,
		System:    systemPrompt(),
		Messages: []anthropicMessage{{
			Role:    "user",
			Content: userPrompt(req),
		}},
	})
	if err != nil {
		return Result{}, fmt.Errorf("encode request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, p.baseURL+"/messages", bytes.NewReader(body))
	if err != nil {
		return Result{}, fmt.Errorf("build request: %w", err)
	}
	httpReq.Header.Set("x-api-key", p.apiKey)
	httpReq.Header.Set("anthropic-version", anthropicVersion)
	httpReq.Header.Set("content-type", "application/json")

	resp, err := p.client.Do(httpReq)
	if err != nil {
		return Result{}, fmt.Errorf("anthropic feedback: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return Result{}, fmt.Errorf("anthropic feedback: status %d: %s", resp.StatusCode, readAnthropicError(resp.Body))
	}

	var payload anthropicResponse
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return Result{}, fmt.Errorf("decode response: %w", err)
	}
	if payload.Error != nil {
		return Result{}, fmt.Errorf("anthropic feedback: %s: %s", payload.Error.Type, payload.Error.Message)
	}
	for _, block := range payload.Content {
		if block.Type == "text" && strings.TrimSpace(block.Text) != "" {
			return ParseResult([]byte(block.Text))
		}
	}
	return Result{}, fmt.Errorf("anthropic feedback: response had no text")
}

func systemPrompt() string {
	return "You are an IELTS English writing assessor for an adult learner. " +
		"Assess the learner's answer against the task and the given rubric. " +
		"Be specific and encouraging. Reply with a single JSON object only, no markdown."
}

func userPrompt(req Request) string {
	rubric := req.Rubric
	if len(rubric) == 0 {
		rubric = DefaultRubric
	}

	var b strings.Builder
	if req.Level != "" {
		fmt.Fprintf(&b, "CEFR level: %s\n", req.Level)
	}
	if req.Task != "" {
		fmt.Fprintf(&b, "Task:\n%s\n\n", req.Task)
	}
	fmt.Fprintf(&b, "Rubric:\n")
	for _, item := range rubric {
		fmt.Fprintf(&b, "- %s\n", item)
	}
	if req.MinWords > 0 {
		fmt.Fprintf(&b, "\nMinimum length: %d words\n", req.MinWords)
	}
	if req.ModelAnswer != "" {
		fmt.Fprintf(&b, "\nModel answer (for reference only):\n%s\n", req.ModelAnswer)
	}
	b.WriteString("\nLearner answer:\n")
	b.WriteString(req.Text)
	b.WriteString("\n\n")
	b.WriteString(`Return JSON exactly like this:
{"score": <0..1>, "criteria": [{"name": "<rubric item>", "score": <0..1>, "comment": "<one sentence>"}], "summary": "<2-4 sentences with one concrete improvement>"}`)

	return b.String()
}

// readAnthropicError pulls the message out of an Anthropic error response.
func readAnthropicError(r io.Reader) string {
	var payload struct {
		Error struct {
			Type    string `json:"type"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.NewDecoder(r).Decode(&payload); err != nil {
		return "could not parse the error response"
	}
	if payload.Error.Message != "" {
		return payload.Error.Message
	}
	return "unknown error"
}
