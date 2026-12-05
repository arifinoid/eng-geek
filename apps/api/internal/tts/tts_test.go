package tts

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseSpec(t *testing.T) {
	tests := []struct {
		name    string
		raw     string
		locale  string
		speed   string
		wantErr bool
	}{
		{name: "us slow", raw: "tts:en-US:slow", locale: "en-US", speed: "slow"},
		{name: "gb normal", raw: "tts:en-GB:normal", locale: "en-GB", speed: "normal"},
		{name: "fast", raw: "tts:en-US:fast", locale: "en-US", speed: "fast"},
		{name: "wrong prefix", raw: "audio:en-US:slow", wantErr: true},
		{name: "too few parts", raw: "tts:en-US", wantErr: true},
		{name: "empty locale", raw: "tts::slow", wantErr: true},
		{name: "unknown speed", raw: "tts:en-US:quick", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseSpec(tt.raw)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("ParseSpec(%q) = %+v, want an error", tt.raw, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("ParseSpec(%q) error = %v", tt.raw, err)
			}
			if got.Locale != tt.locale || got.Speed != tt.speed {
				t.Fatalf("ParseSpec(%q) = %+v, want locale %q speed %q", tt.raw, got, tt.locale, tt.speed)
			}
		})
	}
}

func TestPathIsContentAddressed(t *testing.T) {
	first := Path("tts:en-US:slow", "Hello.")
	second := Path("tts:en-US:slow", "Hello.")
	if first != second {
		t.Fatalf("Path is not deterministic: %q vs %q", first, second)
	}
	if first == Path("tts:en-US:slow", "Hello!") {
		t.Fatal("Path must change when the text changes")
	}
	if !strings.HasPrefix(first, "/audio/") || !strings.HasSuffix(first, ".mp3") {
		t.Fatalf("Path = %q, want /audio/<hash>.mp3", first)
	}
	if got := FileName("tts:en-US:slow", "Hello."); got != strings.TrimPrefix(first, "/audio/") {
		t.Fatalf("FileName = %q, want %q", got, strings.TrimPrefix(first, "/audio/"))
	}
}

func TestResolveAudioUsesScript(t *testing.T) {
	content := []byte(`{"script":"Hello. My name is Tom.","audio":"tts:en-US:slow","questions":[{"prompt":"Hi","options":["a","b"],"answer":0}]}`)

	got, err := ResolveAudio(content)
	if err != nil {
		t.Fatalf("ResolveAudio() error = %v", err)
	}

	var doc map[string]any
	if err := json.Unmarshal(got, &doc); err != nil {
		t.Fatalf("unmarshal resolved content: %v", err)
	}
	if doc["audio"] != Path("tts:en-US:slow", "Hello. My name is Tom.") {
		t.Fatalf("audio = %v, want the resolved URL", doc["audio"])
	}
	if doc["script"] != "Hello. My name is Tom." {
		t.Fatalf("script = %v, want it preserved", doc["script"])
	}
	if _, ok := doc["questions"]; !ok {
		t.Fatal("questions must be preserved")
	}
}

func TestResolveAudioUsesLines(t *testing.T) {
	content := []byte(`{"lines":["Hello.","I am from Canada."],"audio":"tts:en-GB:normal"}`)

	got, err := ResolveAudio(content)
	if err != nil {
		t.Fatalf("ResolveAudio() error = %v", err)
	}

	var doc map[string]any
	if err := json.Unmarshal(got, &doc); err != nil {
		t.Fatalf("unmarshal resolved content: %v", err)
	}
	if doc["audio"] != Path("tts:en-GB:normal", "Hello. I am from Canada.") {
		t.Fatalf("audio = %v, want the resolved URL from the joined lines", doc["audio"])
	}
}

func TestResolveAudioLeavesOtherContentUnchanged(t *testing.T) {
	tests := []string{
		`{"audio":"/audio/abc.mp3","script":"Hi"}`,
		`{"script":"Hi"}`,
		`{"audio":"tts:en-US:slow"}`,
	}
	for _, content := range tests {
		got, err := ResolveAudio([]byte(content))
		if err != nil {
			t.Fatalf("ResolveAudio(%s) error = %v", content, err)
		}
		if string(got) != content {
			t.Fatalf("ResolveAudio(%s) = %s, want it unchanged", content, got)
		}
	}
}

func TestResolveAudioInvalidJSON(t *testing.T) {
	if _, err := ResolveAudio([]byte("not json")); err == nil {
		t.Fatal("ResolveAudio() on invalid JSON returned no error")
	}
}

func TestGeneratorWritesAndCaches(t *testing.T) {
	dir := t.TempDir()
	provider := &fakeProvider{audio: []byte("mp3-bytes")}
	generator := NewGenerator(provider, dir)

	url, cached, err := generator.Generate(context.Background(), "tts:en-US:slow", "Hello.")
	if err != nil {
		t.Fatalf("Generate() error = %v", err)
	}
	if cached {
		t.Fatal("first Generate() reported a cache hit")
	}
	if provider.calls != 1 {
		t.Fatalf("provider calls = %d, want 1", provider.calls)
	}
	file := filepath.Join(dir, FileName("tts:en-US:slow", "Hello."))
	if _, err := os.Stat(file); err != nil {
		t.Fatalf("audio file not written: %v", err)
	}

	_, cached, err = generator.Generate(context.Background(), "tts:en-US:slow", "Hello.")
	if err != nil {
		t.Fatalf("second Generate() error = %v", err)
	}
	if !cached {
		t.Fatal("second Generate() did not report a cache hit")
	}
	if provider.calls != 1 {
		t.Fatalf("provider calls = %d, want still 1", provider.calls)
	}
	if url == "" {
		t.Fatal("Generate() returned an empty URL")
	}
}

func TestGeneratorPropagatesProviderError(t *testing.T) {
	provider := &fakeProvider{err: errors.New("boom")}
	if _, _, err := NewGenerator(provider, t.TempDir()).Generate(
		context.Background(), "tts:en-US:slow", "Hello.",
	); err == nil {
		t.Fatal("Generate() returned no error for a failing provider")
	}
}

type fakeProvider struct {
	audio []byte
	err   error
	calls int
}

func (p *fakeProvider) Synthesize(_ context.Context, _ Request) ([]byte, error) {
	p.calls++
	return p.audio, p.err
}
