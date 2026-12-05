// Command tts generates audio for activity scripts and speaking lines. It reads
// the content YAML, synthesizes every "tts:" audio spec, and writes MP3 files
// to the output directory. Files are content-addressed, so re-running is a
// cache hit and safe to repeat. The MP3s are committed, so `-check` verifies a
// checkout has every file the content asks for before it is built or deployed.
package main

import (
	"context"
	"flag"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/arifinoid/eng-geek/apps/api/internal/content"
	"github.com/arifinoid/eng-geek/apps/api/internal/tts"
)

func main() {
	var contentDir, outDir string
	var checkOnly bool
	flag.StringVar(&contentDir, "content", "content/a1", "directory containing content YAML")
	flag.StringVar(&outDir, "out", "../web/public/audio", "directory to write audio files")
	flag.BoolVar(&checkOnly, "check", false, "verify every audio file exists and exit non-zero if any is missing")
	flag.Parse()

	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	ctx := context.Background()

	units, err := content.LoadUnits(contentDir)
	if err != nil {
		logger.Error("load content", "err", err)
		os.Exit(1)
	}
	logger.Info("content loaded", "units", len(units), "dir", contentDir)

	jobs := audioJobs(units)
	if checkOnly {
		missing := missingFiles(outDir, jobs)
		logger.Info("audio check", "expected", len(jobs), "missing", len(missing))
		for _, file := range missing {
			logger.Error("missing audio", "file", file)
		}
		if len(missing) > 0 {
			os.Exit(1)
		}
		return
	}

	apiKey := os.Getenv("OPENAI_API_KEY")
	if apiKey == "" {
		logger.Error("OPENAI_API_KEY is required")
		os.Exit(1)
	}

	provider := tts.NewOpenAI(apiKey, os.Getenv("OPENAI_TTS_MODEL"))
	generator := tts.NewGenerator(provider, outDir)

	var generated, cached, failed int
	for job := range jobs {
		spec, text := job[0], job[1]
		_, fromCache, err := generator.Generate(ctx, spec, text)
		switch {
		case err != nil:
			failed++
			logger.Error("generate", "spec", spec, "err", err)
		case fromCache:
			cached++
		default:
			generated++
			logger.Info("generated", "spec", spec)
		}
	}

	logger.Info("tts complete", "generated", generated, "cached", cached, "failed", failed)
	if failed > 0 {
		os.Exit(1)
	}
}

// audioJobs pairs every audio spec in the content with the text to synthesize.
// A spec repeated with the same text collapses to one job, so the map is also
// the set of files the release needs.
func audioJobs(units []content.Unit) map[[2]string]struct{} {
	jobs := make(map[[2]string]struct{})
	for _, unit := range units {
		for _, activity := range unit.Activities {
			spec, text, ok := audioText(activity)
			if !ok {
				continue
			}
			jobs[[2]string{spec, text}] = struct{}{}
		}
	}
	return jobs
}

// missingFiles returns the output paths that have no file on disk.
func missingFiles(outDir string, jobs map[[2]string]struct{}) []string {
	missing := make([]string, 0)
	for job := range jobs {
		spec, text := job[0], job[1]
		file := filepath.Join(outDir, tts.FileName(spec, text))
		if _, err := os.Stat(file); err != nil {
			missing = append(missing, file)
		}
	}
	sort.Strings(missing)
	return missing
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
