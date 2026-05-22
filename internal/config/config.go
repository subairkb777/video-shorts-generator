package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

// Config holds all runtime configuration for the tool.
type Config struct {
	InputVideo   string
	OutputDir    string
	Provider     string
	Model        string
	MaxClips     int
	WhisperModel string
	Language     string
	ChunkSize    int
}

// Load parses .env at envPath into the process environment. Missing file is silently ignored.
func Load(envPath string) error {
	return LoadDotEnv(envPath)
}

// EnvOrDefault returns the trimmed env value for key, or fallback if unset.
func EnvOrDefault(key, fallback string) string {
	return getEnvOrDefault(key, fallback)
}

// EnvOrDefaultInt returns the int env value for key, or fallback on missing/error.
func EnvOrDefaultInt(key string, fallback int) int {
	return getEnvOrDefaultInt(key, fallback)
}

// Defaults returns a Config pre-filled from env values.
func Defaults() *Config {
	return &Config{
		OutputDir:    "output",
		Provider:     getEnvOrDefault("DEFAULT_LLM_PROVIDER", "openai"),
		WhisperModel: getEnvOrDefault("WHISPER_MODEL", "small"),
		ChunkSize:    getEnvOrDefaultInt("TRANSCRIPT_CHUNK_SIZE", 12000),
		MaxClips:     5,
	}
}

// ResolveModel returns the model name from the environment for the given provider,
// or the built-in default if neither the override nor the env var is set.
func ResolveModel(provider, explicitModel string) string {
	if strings.TrimSpace(explicitModel) != "" {
		return explicitModel
	}
	switch strings.ToLower(strings.TrimSpace(provider)) {
	case "groq":
		return getEnvOrDefault("GROQ_MODEL", "llama-3.1-70b-versatile")
	case "anthropic":
		return getEnvOrDefault("ANTHROPIC_MODEL", "claude-3-5-sonnet-20241022")
	default:
		return getEnvOrDefault("OPENAI_MODEL", "gpt-4o-mini")
	}
}

// LoadDotEnv parses a .env file and pushes values into the environment.
// Silently skips missing files.
func LoadDotEnv(path string) error {
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read .env: %w", err)
	}
	for _, rawLine := range strings.Split(string(data), "\n") {
		line := strings.TrimSpace(rawLine)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		parts := strings.SplitN(line, "=", 2)
		if len(parts) != 2 {
			continue
		}
		key := strings.TrimSpace(parts[0])
		value := strings.Trim(strings.TrimSpace(parts[1]), `"'`)
		if key != "" {
			_ = os.Setenv(key, value)
		}
	}
	return nil
}

func getEnvOrDefault(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func getEnvOrDefaultInt(key string, fallback int) int {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return fallback
}
