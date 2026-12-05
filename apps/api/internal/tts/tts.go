// Package tts turns activity scripts into cached audio files. Content stores an
// audio spec such as "tts:en-US:slow"; the spec plus the text decides the file
// name, so the same input always maps to the same URL and the file is a pure
// cache of the text.
package tts

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Spec is a parsed audio spec: "tts:<locale>:<speed>".
type Spec struct {
	Locale string
	Speed  string
}

// ParseSpec parses "tts:en-US:slow". The prefix must be "tts" and the speed one
// of slow, normal, fast.
func ParseSpec(raw string) (Spec, error) {
	parts := strings.Split(raw, ":")
	if len(parts) != 3 || parts[0] != "tts" {
		return Spec{}, fmt.Errorf("invalid audio spec %q, want tts:<locale>:<speed>", raw)
	}
	if strings.TrimSpace(parts[1]) == "" {
		return Spec{}, fmt.Errorf("invalid audio spec %q: locale is required", raw)
	}
	switch parts[2] {
	case "slow", "normal", "fast":
	default:
		return Spec{}, fmt.Errorf("invalid audio spec %q: speed must be slow, normal or fast", raw)
	}
	return Spec{Locale: parts[1], Speed: parts[2]}, nil
}

// IsSpec reports whether raw is still an unresolved TTS spec.
func IsSpec(raw string) bool {
	return strings.HasPrefix(raw, "tts:")
}

// Path returns the public URL for a spec and text. The name is the SHA-256 of
// both, so the file is content-addressed: identical text and spec always map to
// the same file, and a re-run never overwrites a different recording.
func Path(spec, text string) string {
	return "/audio/" + hash(spec, text) + ".mp3"
}

// FileName returns the on-disk file name for a spec and text.
func FileName(spec, text string) string {
	return hash(spec, text) + ".mp3"
}

func hash(spec, text string) string {
	sum := sha256.Sum256([]byte(spec + "\x00" + text))
	return hex.EncodeToString(sum[:])
}

// ResolveAudio rewrites a "tts:" audio spec in stored activity content into the
// public audio URL, using the activity's script (or speaking lines) as the
// synthesized text. Content without a spec is returned unchanged, so old rows
// and non-audio activities resolve to themselves.
func ResolveAudio(content []byte) ([]byte, error) {
	if len(content) == 0 {
		return content, nil
	}
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(content, &doc); err != nil {
		return nil, fmt.Errorf("parse activity content: %w", err)
	}

	raw, ok := doc["audio"]
	if !ok {
		return content, nil
	}
	var spec string
	if err := json.Unmarshal(raw, &spec); err != nil || !IsSpec(spec) {
		return content, nil
	}
	text, ok := textFor(doc)
	if !ok {
		return content, nil
	}

	resolved, err := json.Marshal(Path(spec, text))
	if err != nil {
		return nil, fmt.Errorf("encode resolved audio: %w", err)
	}
	doc["audio"] = resolved
	out, err := json.Marshal(doc)
	if err != nil {
		return nil, fmt.Errorf("encode activity content: %w", err)
	}
	return out, nil
}

// textFor picks the text to synthesize: a listening script, or speaking lines
// joined into one utterance.
func textFor(doc map[string]json.RawMessage) (string, bool) {
	if raw, ok := doc["script"]; ok {
		var script string
		if json.Unmarshal(raw, &script) == nil && strings.TrimSpace(script) != "" {
			return script, true
		}
	}
	if raw, ok := doc["lines"]; ok {
		var lines []string
		if json.Unmarshal(raw, &lines) == nil && len(lines) > 0 {
			return strings.Join(lines, " "), true
		}
	}
	return "", false
}

// Request is one synthesis job.
type Request struct {
	Text   string
	Locale string
	Speed  string
}

// Provider synthesizes speech for one request.
type Provider interface {
	Synthesize(ctx context.Context, req Request) ([]byte, error)
}

// Generator writes synthesized audio into a directory, skipping files that
// already exist.
type Generator struct {
	provider Provider
	outDir   string
}

// NewGenerator builds a generator over a provider and an output directory.
func NewGenerator(provider Provider, outDir string) *Generator {
	return &Generator{provider: provider, outDir: outDir}
}

// Generate synthesizes text and writes it to the output directory unless the
// cached file already exists. It returns the public URL and whether the file
// was already cached.
func (g *Generator) Generate(ctx context.Context, spec, text string) (string, bool, error) {
	parsed, err := ParseSpec(spec)
	if err != nil {
		return "", false, err
	}
	url := Path(spec, text)
	file := filepath.Join(g.outDir, filepath.Base(url))
	if _, err := os.Stat(file); err == nil {
		return url, true, nil
	}

	audio, err := g.provider.Synthesize(ctx, Request{
		Text:   text,
		Locale: parsed.Locale,
		Speed:  parsed.Speed,
	})
	if err != nil {
		return "", false, err
	}
	if len(audio) == 0 {
		return "", false, fmt.Errorf("provider returned empty audio")
	}
	if err := os.MkdirAll(g.outDir, 0o755); err != nil {
		return "", false, fmt.Errorf("create audio dir: %w", err)
	}
	if err := os.WriteFile(file, audio, 0o644); err != nil {
		return "", false, fmt.Errorf("write audio: %w", err)
	}
	return url, false, nil
}
