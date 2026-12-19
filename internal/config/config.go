// Package config loads and validates environment configuration. It fails fast when required
// variables are missing.
package config

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/omareloui/AlsunYearbook/internal/duration"
)

// SessionCookie holds the signed-in user's JWT.
const SessionCookie = "session"

type Config struct {
	Env          string // "production" or "development"
	Addr         string
	DBPath       string
	ImagesDir    string
	JWTSecret    []byte
	JWTExpiresIn time.Duration
	// GAID is the Google Analytics measurement id, only rendered in production.
	GAID string
	// TrustedOrigins may send state-changing requests from another origin (TRUSTED_ORIGINS,
	// comma separated). Only needed when a proxy in front rewrites the Host header.
	TrustedOrigins []string
}

func (c Config) IsProd() bool { return c.Env == "production" }

func Load() (Config, error) {
	var errs []error

	env := getenv("APP_ENV", "development")
	if env != "production" && env != "development" {
		errs = append(errs, fmt.Errorf("APP_ENV must be production or development, got %q", env))
	}

	secret := os.Getenv("JWT_SECRET")
	if secret == "" {
		errs = append(errs, errors.New("JWT_SECRET is required"))
	} else if len(secret) < 16 {
		errs = append(errs, errors.New("JWT_SECRET must be at least 16 characters"))
	}

	expires, err := duration.Parse(getenv("TOKEN_EXPIRES_IN", "30d"))
	if err != nil {
		errs = append(errs, fmt.Errorf("TOKEN_EXPIRES_IN: %w", err))
	} else if expires <= 0 {
		errs = append(errs, errors.New("TOKEN_EXPIRES_IN must be positive"))
	}

	addr := os.Getenv("ADDR")
	if addr == "" {
		addr = ":" + getenv("PORT", "3100")
	}

	var trusted []string
	for _, o := range strings.Split(os.Getenv("TRUSTED_ORIGINS"), ",") {
		if o = strings.TrimSpace(o); o != "" {
			trusted = append(trusted, o)
		}
	}

	cfg := Config{
		Env:            env,
		Addr:           addr,
		DBPath:         getenv("DB_PATH", "./data/alsun.db"),
		ImagesDir:      getenv("IMAGES_DIR", "./data/images"),
		JWTSecret:      []byte(secret),
		JWTExpiresIn:   expires,
		GAID:           strings.TrimSpace(os.Getenv("GA_ID")),
		TrustedOrigins: trusted,
	}
	return cfg, errors.Join(errs...)
}

func getenv(name, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(name)); v != "" {
		return v
	}
	return fallback
}
