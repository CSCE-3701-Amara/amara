package config

import (
	"fmt"
	"net/url"
	"strings"
	"time"
)

// AIAssistanceConfig controls the explicitly opt-in, local Gemini integration.
// Paid-service data terms must be explicitly confirmed before personal data can flow.
type AIAssistanceConfig struct {
	Enabled                     bool
	Mode                        string
	APIKey                      string
	Model                       string
	ModelsEndpoint              string
	Timeout                     time.Duration
	ConsentVersion              string
	PaidDataProcessingConfirmed bool
}

func newAIAssistanceConfig(lookup func(string) (string, bool), environment string) (AIAssistanceConfig, error) {
	value := func(name, fallback string) string {
		if raw, ok := lookup(name); ok {
			return strings.TrimSpace(raw)
		}
		return fallback
	}
	parseBool := func(name string, fallback bool) (bool, error) {
		raw := value(name, fmt.Sprintf("%t", fallback))
		switch strings.ToLower(raw) {
		case "true":
			return true, nil
		case "false":
			return false, nil
		default:
			return false, fmt.Errorf("%s must be true or false", name)
		}
	}

	cfg := AIAssistanceConfig{
		Mode:           value("AI_ASSISTANCE_MODE", "demo"),
		APIKey:         value("GEMINI_API_KEY", ""),
		Model:          value("GEMINI_MODEL", "gemini-3.5-flash-lite"),
		ModelsEndpoint: value("GEMINI_MODELS_ENDPOINT", "https://generativelanguage.googleapis.com/v1beta/models"),
		ConsentVersion: value("AI_ASSISTANCE_CONSENT_VERSION", "gemini-paid-demo-v1"),
		Timeout:        45 * time.Second,
	}
	var err error
	if cfg.Enabled, err = parseBool("AI_ASSISTANCE_ENABLED", false); err != nil {
		return AIAssistanceConfig{}, err
	}
	if cfg.PaidDataProcessingConfirmed, err = parseBool("GEMINI_PAID_DATA_PROCESSING_CONFIRMED", false); err != nil {
		return AIAssistanceConfig{}, err
	}
	if raw := value("GEMINI_TIMEOUT", ""); raw != "" {
		cfg.Timeout, err = time.ParseDuration(raw)
		if err != nil || cfg.Timeout < time.Second || cfg.Timeout > 60*time.Second {
			return AIAssistanceConfig{}, fmt.Errorf("GEMINI_TIMEOUT must be between 1s and 60s")
		}
	}
	if cfg.Mode != "demo" {
		return AIAssistanceConfig{}, fmt.Errorf("AI_ASSISTANCE_MODE must be demo")
	}
	if len(cfg.Model) == 0 || len(cfg.Model) > 100 || strings.ContainsAny(cfg.Model, "/?#") {
		return AIAssistanceConfig{}, fmt.Errorf("GEMINI_MODEL must be a model identifier")
	}
	if len(cfg.ConsentVersion) == 0 || len(cfg.ConsentVersion) > 80 {
		return AIAssistanceConfig{}, fmt.Errorf("AI_ASSISTANCE_CONSENT_VERSION must contain 1 to 80 characters")
	}
	endpoint, err := url.Parse(cfg.ModelsEndpoint)
	if err != nil || endpoint.Scheme != "https" || endpoint.Host == "" || endpoint.User != nil || endpoint.RawQuery != "" || endpoint.Fragment != "" {
		return AIAssistanceConfig{}, fmt.Errorf("GEMINI_MODELS_ENDPOINT must be an HTTPS API base URL")
	}
	cfg.ModelsEndpoint = strings.TrimRight(cfg.ModelsEndpoint, "/")
	if cfg.Enabled {
		if environment != "development" {
			return AIAssistanceConfig{}, fmt.Errorf("AI_ASSISTANCE_ENABLED can only be true when APP_ENV is development")
		}
		if cfg.APIKey == "" {
			return AIAssistanceConfig{}, fmt.Errorf("GEMINI_API_KEY is required when AI_ASSISTANCE_ENABLED is true")
		}
		if !cfg.PaidDataProcessingConfirmed {
			return AIAssistanceConfig{}, fmt.Errorf("GEMINI_PAID_DATA_PROCESSING_CONFIRMED must be true before enabling Gemini with candidate data")
		}
	}
	return cfg, nil
}
