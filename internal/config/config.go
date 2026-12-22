// Package config loads runtime configuration from environment variables.
package config

import (
	"fmt"
	"os"
	"strings"
)

// Config holds all runtime settings for the service.
type Config struct {
	APIKey        string
	OpenRouterKey string
	BaseURL       string
	Model         string
	SiteURL       string
	AppName       string
	DataDir       string
	TemplatePath  string
	Port          string
	Timeout       string
	Debug         bool
}

// Load reads configuration from the environment and validates required values.
func Load() (Config, error) {
	c := Config{
		APIKey:        os.Getenv("API_KEY"),
		OpenRouterKey: os.Getenv("OPENROUTER_API_KEY"),
		BaseURL:       envDefault("OPENROUTER_BASE_URL", "https://openrouter.ai/api/v1"),
		Model:         envDefault("OPENROUTER_MODEL", "openai/gpt-4o-mini"),
		SiteURL:       os.Getenv("OPENROUTER_SITE_URL"),
		AppName:       os.Getenv("OPENROUTER_APP_NAME"),
		DataDir:       envDefault("DATA_DIR", "./data"),
		TemplatePath:  envDefault("TEMPLATE_PATH", "./sacrament_meeting_agenda_template.md"),
		Port:          envDefault("PORT", "8080"),
		Timeout:       envDefault("OPENROUTER_TIMEOUT", "60s"),
		Debug:         envBool("DEBUG") || strings.EqualFold(strings.TrimSpace(os.Getenv("LOG_LEVEL")), "debug"),
	}

	if c.APIKey == "" {
		return Config{}, fmt.Errorf("API_KEY is required")
	}
	if c.OpenRouterKey == "" {
		return Config{}, fmt.Errorf("OPENROUTER_API_KEY is required")
	}
	return c, nil
}

func envDefault(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func envBool(key string) bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(key))) {
	case "1", "true", "yes", "on":
		return true
	default:
		return false
	}
}
