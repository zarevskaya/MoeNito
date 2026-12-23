package config

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	Bind            string
	Port            int
	DataDir         string
	DBPath          string
	CookieSecure    bool
	TrustProxy      bool
	AllowedOrigin   string
	SessionTTL      time.Duration
	RetentionRaw    time.Duration
	Retention5m     time.Duration
	Retention1h     time.Duration
	SecretKey       string
	PushIntervalSec int
	HubPublicURL    string
}

func envStr(key, def string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return def
}

func envInt(key string, def int) int {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			return n
		}
	}
	return def
}

func envBool(key string, def bool) bool {
	v := strings.TrimSpace(strings.ToLower(os.Getenv(key)))
	if v == "" {
		return def
	}
	return v == "1" || v == "true" || v == "yes" || v == "oui"
}

func Load() *Config {
	dataDir := envStr("MOENITO_DATA_DIR", "./data")
	return &Config{
		Bind:            envStr("MOENITO_BIND", "0.0.0.0"),
		Port:            envInt("MOENITO_PORT", 8090),
		DataDir:         dataDir,
		DBPath:          filepath.Join(dataDir, "moenito.db"),
		CookieSecure:    envBool("MOENITO_COOKIE_SECURE", false),
		TrustProxy:      envBool("MOENITO_TRUST_PROXY", false),
		AllowedOrigin:   envStr("MOENITO_ALLOWED_ORIGIN", ""),
		SessionTTL:      time.Duration(envInt("MOENITO_SESSION_TTL_HOURS", 168)) * time.Hour,
		RetentionRaw:    time.Duration(envInt("MOENITO_RETENTION_RAW_HOURS", 24)) * time.Hour,
		Retention5m:     time.Duration(envInt("MOENITO_RETENTION_5M_DAYS", 7)) * 24 * time.Hour,
		Retention1h:     time.Duration(envInt("MOENITO_RETENTION_1H_DAYS", 30)) * 24 * time.Hour,
		SecretKey:       envStr("MOENITO_SECRET_KEY", ""),
		PushIntervalSec: envInt("MOENITO_INTERVAL_SEC", 10),
		HubPublicURL:    envStr("MOENITO_PUBLIC_URL", ""),
	}
}
