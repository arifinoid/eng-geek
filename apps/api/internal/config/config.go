package config

import "os"

// Config holds process-wide settings loaded from the environment.
type Config struct {
	Port        string
	DatabaseURL string
	StaticDir   string
	// Anthropic grades writing (and later speaking). An empty key leaves
	// feedback unavailable, which the API reports as 503.
	AnthropicAPIKey string
	AnthropicModel  string
}

// Load reads configuration from the environment, applying defaults.
func Load() Config {
	return Config{
		Port:        env("PORT", "8080"),
		DatabaseURL: os.Getenv("DATABASE_URL"),
		// The server runs from apps/api, so the web build is one level up.
		StaticDir:       env("STATIC_DIR", "../web/out"),
		AnthropicAPIKey: os.Getenv("ANTHROPIC_API_KEY"),
		AnthropicModel:  os.Getenv("ANTHROPIC_MODEL"),
	}
}

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
