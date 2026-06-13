// Package config loads runtime configuration from the environment.
package config

import (
	"fmt"
	"os"
	"strings"
)

// Config holds all runtime settings. Values come from environment variables;
// see .env.example for the full list.
type Config struct {
	Env  string // "dev" | "prod"
	Port string

	GCPProjectID      string
	FirestoreDatabase string
	StorageBucket     string

	MetaAppID        string
	MetaAppSecret    string
	MetaAPIVersion   string
	MetaGraphBaseURL string

	WebhookVerifyToken string
	ESConfigID         string
	TokenEncryptionKey string
}

// Load reads configuration from the process environment, applying defaults.
func Load() *Config {
	return &Config{
		Env:                getEnv("ENV", "dev"),
		Port:               getEnv("PORT", "8080"),
		GCPProjectID:       os.Getenv("GCP_PROJECT_ID"),
		FirestoreDatabase:  getEnv("FIRESTORE_DATABASE", "(default)"),
		StorageBucket:      os.Getenv("STORAGE_BUCKET"),
		MetaAppID:          os.Getenv("META_APP_ID"),
		MetaAppSecret:      os.Getenv("META_APP_SECRET"),
		MetaAPIVersion:     getEnv("META_API_VERSION", "v21.0"),
		MetaGraphBaseURL:   getEnv("META_GRAPH_BASE_URL", "https://graph.facebook.com"),
		WebhookVerifyToken: os.Getenv("META_WEBHOOK_VERIFY_TOKEN"),
		ESConfigID:         os.Getenv("META_ES_CONFIG_ID"),
		TokenEncryptionKey: os.Getenv("TOKEN_ENCRYPTION_KEY"),
	}
}

// IsProd reports whether the service is running in the production environment.
func (c *Config) IsProd() bool { return strings.EqualFold(c.Env, "prod") }

// MissingProdKeys returns the names of required settings that are empty.
// In dev these are warnings; in prod they should be treated as fatal.
func (c *Config) MissingProdKeys() []string {
	required := map[string]string{
		"GCP_PROJECT_ID":            c.GCPProjectID,
		"META_APP_SECRET":           c.MetaAppSecret,
		"META_WEBHOOK_VERIFY_TOKEN": c.WebhookVerifyToken,
		"TOKEN_ENCRYPTION_KEY":      c.TokenEncryptionKey,
	}
	var missing []string
	for name, val := range required {
		if val == "" {
			missing = append(missing, name)
		}
	}
	return missing
}

func getEnv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

// String renders the config with secrets redacted, for safe logging.
func (c *Config) String() string {
	return fmt.Sprintf("Config{env=%s port=%s project=%s metaApiVersion=%s}",
		c.Env, c.Port, c.GCPProjectID, c.MetaAPIVersion)
}
