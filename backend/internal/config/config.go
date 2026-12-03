package config

import (
	"os"
	"path/filepath"
	"strings"
)

// Config holds runtime settings for the STRATA Go/Gin API server.
type Config struct {
	Port        string
	DatabaseURL string
	SeedFile    string
	ModelsDir   string
	CORSOrigins []string
}

// Load reads configuration from environment variables with sensible local defaults.
func Load() Config {
	port := getEnv("PORT", "8080")
	dbURL := strings.TrimSpace(os.Getenv("DATABASE_URL"))
	seedFile := strings.TrimSpace(os.Getenv("SEED_FILE"))
	if seedFile == "" {
		seedFile = resolveDefaultSeedFile()
	}
	modelsDir := strings.TrimSpace(os.Getenv("MODELS_DIR"))
	if modelsDir == "" {
		modelsDir = resolveDefaultModelsDir()
	}
	originsRaw := getEnv("CORS_ORIGINS", "http://localhost:3000,http://127.0.0.1:3000")
	var origins []string
	for _, o := range strings.Split(originsRaw, ",") {
		trimmed := strings.TrimSpace(o)
		if trimmed != "" {
			origins = append(origins, trimmed)
		}
	}
	return Config{
		Port:        port,
		DatabaseURL: dbURL,
		SeedFile:    seedFile,
		ModelsDir:   modelsDir,
		CORSOrigins: origins,
	}
}

func getEnv(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func resolveDefaultSeedFile() string {
	candidates := []string{
		filepath.Join("data", "seed", "corridors_h3.json"),
		filepath.Join("..", "data", "seed", "corridors_h3.json"),
		"/data/seed/corridors_h3.json",
	}
	for _, c := range candidates {
		if _, err := os.Stat(c); err == nil {
			return c
		}
	}
	return candidates[0]
}

func resolveDefaultModelsDir() string {
	candidates := []string{
		filepath.Join("data", "models"),
		filepath.Join("..", "data", "models"),
		"/data/models",
	}
	for _, c := range candidates {
		if _, err := os.Stat(c); err == nil {
			return c
		}
	}
	return candidates[0]
}
