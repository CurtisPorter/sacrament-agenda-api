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
	UIAPIKey      string
	OpenRouterKey string
	BaseURL       string
	Model         string
	SiteURL       string
	AppName       string
	DataDir       string
	TemplatePath  string
	SofficePath   string
	Port          string
	Timeout       string
	Debug         bool

	GoogleClientID     string
	GoogleClientSecret string
	GoogleRefreshToken string
	GoogleDriveFolder  string
}

// GoogleDriveEnabled reports whether Google Drive sync is fully configured.
func (c Config) GoogleDriveEnabled() bool {
	return c.GoogleClientID != "" && c.GoogleClientSecret != "" && c.GoogleRefreshToken != "" && c.GoogleDriveFolder != ""
}

// Load reads configuration from the environment and validates required values.
func Load() (Config, error) {
	c := Config{
		APIKey:        os.Getenv("API_KEY"),
		UIAPIKey:      os.Getenv("UI_API_KEY"),
		OpenRouterKey: os.Getenv("OPENROUTER_API_KEY"),
		BaseURL:       envDefault("OPENROUTER_BASE_URL", "https://openrouter.ai/api/v1"),
		Model:         envDefault("OPENROUTER_MODEL", "openai/gpt-4o-mini"),
		SiteURL:       os.Getenv("OPENROUTER_SITE_URL"),
		AppName:       os.Getenv("OPENROUTER_APP_NAME"),
		DataDir:       envDefault("DATA_DIR", "./data"),
		TemplatePath:  envDefault("TEMPLATE_PATH", "./Sacrament_Meeting_Agenda_hybrid.docx"),
		SofficePath:   os.Getenv("SOFFICE_PATH"),
		Port:          envDefault("PORT", "8080"),
		Timeout:       envDefault("OPENROUTER_TIMEOUT", "60s"),
		Debug:         envBool("DEBUG") || strings.EqualFold(strings.TrimSpace(os.Getenv("LOG_LEVEL")), "debug"),

		GoogleClientID:     os.Getenv("GOOGLE_CLIENT_ID"),
		GoogleClientSecret: os.Getenv("GOOGLE_CLIENT_SECRET"),
		GoogleRefreshToken: os.Getenv("GOOGLE_REFRESH_TOKEN"),
		GoogleDriveFolder:  os.Getenv("GOOGLE_DRIVE_FOLDER_ID"),
	}

	if c.APIKey == "" {
		return Config{}, fmt.Errorf("API_KEY is required")
	}
	if c.UIAPIKey == "" {
		return Config{}, fmt.Errorf("UI_API_KEY is required")
	}
	if c.OpenRouterKey == "" {
		return Config{}, fmt.Errorf("OPENROUTER_API_KEY is required")
	}
	driveVars := []string{"GOOGLE_CLIENT_ID", "GOOGLE_CLIENT_SECRET", "GOOGLE_REFRESH_TOKEN", "GOOGLE_DRIVE_FOLDER_ID"}
	set := 0
	for _, name := range driveVars {
		if os.Getenv(name) != "" {
			set++
		}
	}
	if set > 0 && set < len(driveVars) {
		return Config{}, fmt.Errorf("Google Drive sync requires all of GOOGLE_CLIENT_ID, GOOGLE_CLIENT_SECRET, GOOGLE_REFRESH_TOKEN and GOOGLE_DRIVE_FOLDER_ID")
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
