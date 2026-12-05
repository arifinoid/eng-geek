// Package feedback defines the writing assessment returned by an AI provider.
// The scoring rule (IELTS rubric, score 0..1, feedback stored with the attempt)
// is fixed here so the API and the web client share one shape.
package feedback

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// ErrUnavailable means no AI provider is configured, so the request cannot be
// graded. The API maps it to 503 instead of recording a fake attempt.
var ErrUnavailable = errors.New("feedback provider is not configured")

// DefaultRubric is used when an activity does not list its own criteria.
var DefaultRubric = []string{
	"task response",
	"coherence and cohesion",
	"lexical range",
	"grammar accuracy",
}

// Criterion is one scored row of the IELTS rubric.
type Criterion struct {
	Name    string  `json:"name"`
	Score   float64 `json:"score"`
	Comment string  `json:"comment"`
}

// Result is the graded writing result. Score is 0..1 and is the value recorded
// on the attempt; Criteria and Summary are stored alongside it for audit.
type Result struct {
	Score    float64     `json:"score"`
	Criteria []Criterion `json:"criteria,omitempty"`
	Summary  string      `json:"summary"`
}

// Request is one writing assessment job.
type Request struct {
	Level       string
	Task        string
	Rubric      []string
	ModelAnswer string
	Text        string
	MinWords    int
}

// Provider grades a piece of writing and returns a score with feedback.
type Provider interface {
	GradeWriting(ctx context.Context, req Request) (Result, error)
}

// ParseResult decodes a provider response into a Result. The provider is asked
// for JSON, but a fenced code block is accepted too, and every score is checked
// so a bad provider reply can never produce an out-of-range attempt.
func ParseResult(raw []byte) (Result, error) {
	text := strings.TrimSpace(string(raw))
	text = strings.TrimPrefix(text, "```json")
	text = strings.TrimPrefix(text, "```")
	text = strings.TrimSuffix(text, "```")
	text = strings.TrimSpace(text)

	var result Result
	if err := json.Unmarshal([]byte(text), &result); err != nil {
		return Result{}, fmt.Errorf("decode feedback: %w", err)
	}
	if result.Score < 0 || result.Score > 1 {
		return Result{}, fmt.Errorf("feedback score %.3f is outside 0..1", result.Score)
	}
	for _, criterion := range result.Criteria {
		if criterion.Score < 0 || criterion.Score > 1 {
			return Result{}, fmt.Errorf("criterion %q score %.3f is outside 0..1", criterion.Name, criterion.Score)
		}
	}
	return result, nil
}

// Marshal encodes a result for attempts.feedback.
func (r Result) Marshal() ([]byte, error) {
	return json.Marshal(r)
}
