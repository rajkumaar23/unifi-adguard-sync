package config

import (
	"fmt"
	"os"
	"strings"
)

type Config struct {
	UnifiHost       string
	UnifiUsername   string
	UnifiPassword   string
	UnifiTOTPSecret string // optional
	UnifiSite       string // defaults to "default"

	AdguardHost     string
	AdguardUsername string
	AdguardPassword string
}

func Load() (*Config, error) {
	cfg := &Config{
		UnifiHost:       os.Getenv("UNIFI_HOST"),
		UnifiUsername:   os.Getenv("UNIFI_USERNAME"),
		UnifiPassword:   os.Getenv("UNIFI_PASSWORD"),
		UnifiTOTPSecret: os.Getenv("UNIFI_TOTP_SECRET"),
		UnifiSite:       os.Getenv("UNIFI_SITE"),

		AdguardHost:     os.Getenv("ADGUARD_HOST"),
		AdguardUsername: os.Getenv("ADGUARD_USERNAME"),
		AdguardPassword: os.Getenv("ADGUARD_PASSWORD"),
	}

	if cfg.UnifiSite == "" {
		cfg.UnifiSite = "default"
	}

	// Normalise hosts — strip trailing slashes
	cfg.UnifiHost = strings.TrimRight(cfg.UnifiHost, "/")
	cfg.AdguardHost = strings.TrimRight(cfg.AdguardHost, "/")

	required := [][2]string{
		{"UNIFI_HOST", cfg.UnifiHost},
		{"UNIFI_USERNAME", cfg.UnifiUsername},
		{"UNIFI_PASSWORD", cfg.UnifiPassword},
		{"ADGUARD_HOST", cfg.AdguardHost},
		{"ADGUARD_USERNAME", cfg.AdguardUsername},
		{"ADGUARD_PASSWORD", cfg.AdguardPassword},
	}

	var missing []string
	for _, pair := range required {
		if pair[1] == "" {
			missing = append(missing, pair[0])
		}
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("missing required environment variables: %s", strings.Join(missing, ", "))
	}

	return cfg, nil
}
