package feedback

import (
	"errors"
	"testing"
)

func TestParseResult(t *testing.T) {
	result, err := ParseResult([]byte(
		`{"score":0.75,"criteria":[{"name":"task response","score":0.8,"comment":"Answers the prompt."}],"summary":"Good effort."}`,
	))
	if err != nil {
		t.Fatalf("ParseResult() error = %v", err)
	}
	if result.Score != 0.75 {
		t.Fatalf("score = %v, want 0.75", result.Score)
	}
	if len(result.Criteria) != 1 || result.Criteria[0].Name != "task response" {
		t.Fatalf("criteria = %+v, want one task response row", result.Criteria)
	}
	if result.Summary != "Good effort." {
		t.Fatalf("summary = %q", result.Summary)
	}
}

func TestParseResultAcceptsFencedJSON(t *testing.T) {
	result, err := ParseResult([]byte("```json\n{\"score\":0.5,\"summary\":\"ok\"}\n```"))
	if err != nil {
		t.Fatalf("ParseResult() error = %v", err)
	}
	if result.Score != 0.5 {
		t.Fatalf("score = %v, want 0.5", result.Score)
	}
}

func TestParseResultRejectsBadPayloads(t *testing.T) {
	tests := []struct {
		name string
		raw  string
	}{
		{name: "not json", raw: "not json"},
		{name: "empty", raw: ""},
		{name: "score above range", raw: `{"score":1.5,"summary":"no"}`},
		{name: "score below range", raw: `{"score":-0.1,"summary":"no"}`},
		{name: "criterion above range", raw: `{"score":0.5,"criteria":[{"name":"x","score":2}]}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := ParseResult([]byte(tt.raw)); err == nil {
				t.Fatalf("ParseResult(%q) returned no error", tt.raw)
			}
		})
	}
}

func TestUnavailableProviderError(t *testing.T) {
	provider := NewAnthropic("", "")
	_, err := provider.GradeWriting(t.Context(), Request{Text: "hello"})
	if !errors.Is(err, ErrUnavailable) {
		t.Fatalf("GradeWriting() error = %v, want ErrUnavailable", err)
	}
}
