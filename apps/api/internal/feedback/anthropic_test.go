package feedback

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestGradeWriting(t *testing.T) {
	var received anthropicRequest
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/messages" {
			t.Errorf("path = %q, want /messages", r.URL.Path)
		}
		if got := r.Header.Get("x-api-key"); got != "test-key" {
			t.Errorf("x-api-key = %q", got)
		}
		if got := r.Header.Get("anthropic-version"); got != anthropicVersion {
			t.Errorf("anthropic-version = %q", got)
		}
		if err := json.NewDecoder(r.Body).Decode(&received); err != nil {
			t.Errorf("decode request: %v", err)
		}
		w.Header().Set("content-type", "application/json")
		_, _ = w.Write([]byte(`{"content":[{"type":"text","text":"{\"score\":0.6,\"summary\":\"solid\"}"}]}`))
	}))
	defer server.Close()

	provider := &Anthropic{apiKey: "test-key", model: DefaultModel, baseURL: server.URL, client: server.Client()}
	result, err := provider.GradeWriting(context.Background(), Request{
		Level: "A1",
		Task:  "Introduce yourself",
		Text:  "My name is Tom.",
	})
	if err != nil {
		t.Fatalf("GradeWriting() error = %v", err)
	}
	if result.Score != 0.6 || result.Summary != "solid" {
		t.Fatalf("result = %+v", result)
	}
	if received.Model != DefaultModel {
		t.Fatalf("model = %q, want %q", received.Model, DefaultModel)
	}
	if len(received.Messages) != 1 {
		t.Fatalf("messages = %d, want 1", len(received.Messages))
	}
	if !strings.Contains(received.Messages[0].Content, "My name is Tom.") {
		t.Fatalf("user prompt = %q, want it to include the answer", received.Messages[0].Content)
	}
	if !strings.Contains(received.Messages[0].Content, "Introduce yourself") {
		t.Fatalf("user prompt = %q, want it to include the task", received.Messages[0].Content)
	}
}

func TestGradeWritingAPIError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":{"type":"authentication_error","message":"invalid key"}}`))
	}))
	defer server.Close()

	provider := &Anthropic{apiKey: "bad", model: DefaultModel, baseURL: server.URL, client: server.Client()}
	_, err := provider.GradeWriting(context.Background(), Request{Text: "hello"})
	if err == nil {
		t.Fatal("GradeWriting() returned no error")
	}
	if !strings.Contains(err.Error(), "invalid key") {
		t.Fatalf("error = %v, want the provider message", err)
	}
}

func TestGradeWritingRejectsBadJSON(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"content":[{"type":"text","text":"not json"}]}`))
	}))
	defer server.Close()

	provider := &Anthropic{apiKey: "k", model: DefaultModel, baseURL: server.URL, client: server.Client()}
	if _, err := provider.GradeWriting(context.Background(), Request{Text: "hello"}); err == nil {
		t.Fatal("GradeWriting() returned no error for a non-JSON reply")
	}
}
