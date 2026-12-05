package tts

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

// DefaultModel is the OpenAI text-to-speech model used when none is configured.
const DefaultModel = "tts-1-hd"

const defaultBaseURL = "https://api.openai.com/v1"

// OpenAI synthesizes speech with the OpenAI text-to-speech API.
type OpenAI struct {
	apiKey  string
	model   string
	baseURL string
	client  *http.Client
}

// NewOpenAI builds an OpenAI provider. An empty model falls back to DefaultModel.
func NewOpenAI(apiKey, model string) *OpenAI {
	if model == "" {
		model = DefaultModel
	}
	return &OpenAI{
		apiKey:  apiKey,
		model:   model,
		baseURL: defaultBaseURL,
		client:  &http.Client{Timeout: 60 * time.Second},
	}
}

type openAIRequest struct {
	Model string  `json:"model"`
	Voice string  `json:"voice"`
	Speed float64 `json:"speed"`
	Input string  `json:"input"`
}

// Synthesize calls the OpenAI speech endpoint and returns the audio bytes.
func (p *OpenAI) Synthesize(ctx context.Context, req Request) ([]byte, error) {
	body, err := json.Marshal(openAIRequest{
		Model: p.model,
		Voice: voiceFor(req.Locale),
		Speed: speedFor(req.Speed),
		Input: req.Text,
	})
	if err != nil {
		return nil, fmt.Errorf("encode request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, p.baseURL+"/audio/speech", bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("build request: %w", err)
	}
	httpReq.Header.Set("Authorization", "Bearer "+p.apiKey)
	httpReq.Header.Set("Content-Type", "application/json")

	resp, err := p.client.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("openai tts: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("openai tts: status %d: %s", resp.StatusCode, readError(resp.Body))
	}
	audio, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read audio: %w", err)
	}
	return audio, nil
}

// readError pulls the message out of an OpenAI error response.
func readError(r io.Reader) string {
	var payload struct {
		Error struct {
			Message string `json:"message"`
			Type    string `json:"type"`
			Code    string `json:"code"`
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

// voiceFor maps a locale onto an OpenAI voice. The API exposes a fixed voice
// set, so the locale picks the closest accent.
func voiceFor(locale string) string {
	switch strings.ToLower(locale) {
	case "en-gb", "en-uk", "en-au":
		return "fable"
	case "en-us", "en":
		return "alloy"
	default:
		return "alloy"
	}
}

// speedFor maps the content speed keyword onto the API's 0.25-4.0 range.
func speedFor(speed string) float64 {
	switch speed {
	case "slow":
		return 0.75
	case "fast":
		return 1.25
	default:
		return 1.0
	}
}
