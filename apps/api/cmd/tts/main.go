// Command tts generates audio for activity scripts and speaking lines. It reads
// the content YAML, synthesizes every "tts:" audio spec, and writes MP3 files
// to the output directory. Files are content-addressed, so re-running is a
// cache hit and safe to repeat.
package main

import (
	"context"
	"flag"
	"log/slog"
	"os"
	"strings"

	"github.com/arifinoid/eng-geek/apps/api/internal/content"
	"github.com/arifinoid/eng-geek/apps/api/internal/tts"
)

func main() {
	var contentDir, outDir string
	flag.StringVar(&contentDir, "content", "content/a1", "directory containing content YAML")
	flag.StringVar(&outDir, "out", "../web/public/audio", "directory to write audio files")
	flag.Parse()

	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	ctx := context.Background()

	apiKey := os.Getenv("OPENAI_API_KEY")
	if apiKey == "" {
		logger.Error("OPENAI_API_KEY is required")
		os.Exit(1)
	}

	provider := tts.NewOpenAI(apiKey, os.Getenv("OPENAI_TTS_MODEL"))
	generator := tts.NewGenerator(provider, outDir)

	units, err := content.LoadUnits(contentDir)
	if err != nil {
		logger.Error("load content", "err", err)
		os.Exit(1)
	}
	logger.Info("content loaded", "units", len(units), "dir", contentDir)

	var generated, cached, failed int
	for _, unit := range units {
		for _, activity := range unit.Activities {
			spec, text, ok := audioText(activity)
			if !ok {
				continue
			}
			_, fromCache, err := generator.Generate(ctx, spec, text)
			switch {
			case err != nil:
				failed++
				logger.Error("generate", "unit", unit.Title, "type", activity.Type, "err", err)
			case fromCache:
				cached++
			default:
				generated++
				logger.Info("generated", "unit", unit.Title, "type", activity.Type, "spec", spec)
			}
		}
	}

	logger.Info("tts complete", "generated", generated, "cached", cached, "failed", failed)
	if failed > 0 {
		os.Exit(1)
	}
}

// audioText returns the spec and the text to synthesize for an activity.
// Activities without a TTS spec, or without any text, are skipped.
func audioText(activity content.Activity) (string, string, bool) {
	if activity.Content.Audio == nil || !tts.IsSpec(*activity.Content.Audio) {
		return "", "", false
	}
	spec := *activity.Content.Audio

	if activity.Content.Script != nil && strings.TrimSpace(*activity.Content.Script) != "" {
		return spec, *activity.Content.Script, true
	}
	if len(activity.Content.Lines) > 0 {
		return spec, strings.Join(activity.Content.Lines, " "), true
	}
	return "", "", false
}
